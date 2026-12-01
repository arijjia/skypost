// Package agent — агент узла mesh-сети.
//
// Агент принимает наблюдения от модуля зрения своего поста по gRPC
// (ObservationSink.Push), отправляет их в mesh-сеть и периодически
// рассылает своё состояние (соседи, счётчики). Агент-шлюз дополнительно
// публикует всё, что дошло до него по сети, в Kafka: наблюдения — в
// observations, состояния узлов — в node-status.
package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/bus"
	"github.com/arijjia/skypost/internal/mesh"
)

// Config — параметры агента.
type Config struct {
	Mesh           mesh.Config
	StatusInterval time.Duration // как часто рассылать своё состояние
}

// Agent — узел сети с приёмом наблюдений.
type Agent struct {
	pb.UnimplementedObservationSinkServer

	cfg    Config
	runner *mesh.Runner
	pub    bus.Publisher // nil, если узел не шлюз
	log    *slog.Logger
	now    func() time.Time
	seq    atomic.Uint64
}

// New создаёт агента поверх транспорта. pub нужен только шлюзу.
func New(cfg Config, t mesh.Transport, pub bus.Publisher, log *slog.Logger, now func() time.Time) *Agent {
	if log == nil {
		log = slog.Default()
	}
	if now == nil {
		now = time.Now
	}
	a := &Agent{cfg: cfg, pub: pub, log: log, now: now}
	a.runner = mesh.NewRunner(mesh.NewNode(cfg.Mesh), t, a.deliver, now)
	return a
}

// Runner — узел сети агента (для транспорта и тестов).
func (a *Agent) Runner() *mesh.Runner { return a.runner }

// Push принимает поток наблюдений от модуля зрения.
func (a *Agent) Push(stream pb.ObservationSink_PushServer) error {
	var accepted uint64
	for {
		obs, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return stream.SendAndClose(&pb.PushSummary{Accepted: accepted})
		}
		if err != nil {
			return err
		}
		if err := a.Observe(stream.Context(), obs); err != nil {
			return status.Error(codes.Internal, err.Error())
		}
		accepted++
	}
}

// Observe отправляет одно наблюдение в сеть. Пустые post_id и время
// заполняются агентом: модуль зрения может их не знать.
func (a *Agent) Observe(_ context.Context, obs *pb.Observation) error {
	obs = proto.Clone(obs).(*pb.Observation)
	if obs.GetPostId() == "" {
		obs.PostId = a.cfg.Mesh.ID
	}
	if obs.GetTimeUnixMs() == 0 {
		obs.TimeUnixMs = a.now().UnixMilli()
	}
	obs.Seq = a.seq.Add(1)
	data, err := proto.Marshal(&pb.MeshPayload{Body: &pb.MeshPayload_Observation{Observation: obs}})
	if err != nil {
		return err
	}
	_, err = a.runner.Publish(data)
	if err != nil {
		// Отказ одного соседа не мешает доставке через других.
		a.log.Debug("отправка соседу", "err", err)
	}
	return nil
}

// Status — текущее состояние узла.
func (a *Agent) Status() *pb.NodeStatus {
	st := a.runner.Stats()
	out := &pb.NodeStatus{
		PostId:     a.cfg.Mesh.ID,
		TimeUnixMs: a.now().UnixMilli(),
		Gateway:    a.cfg.Mesh.Gateway,
		Originated: st.Originated,
		Forwarded:  st.Forwarded,
		Duplicates: st.Duplicates,
	}
	for _, n := range a.runner.Neighbors() {
		out.Neighbors = append(out.Neighbors, &pb.Neighbor{
			NodeId: n.ID, Gateway: n.Gateway, LastSeenUnixMs: n.LastSeen.UnixMilli(), Received: n.Received,
		})
	}
	return out
}

// BroadcastStatus отправляет своё состояние в сеть (шлюз публикует его в
// Kafka вместе с состояниями остальных узлов).
func (a *Agent) BroadcastStatus() error {
	data, err := proto.Marshal(&pb.MeshPayload{Body: &pb.MeshPayload_Status{Status: a.Status()}})
	if err != nil {
		return err
	}
	_, err = a.runner.Publish(data)
	return err
}

// Run рассылает HELLO и состояние по таймерам, пока не отменён ctx.
func (a *Agent) Run(ctx context.Context) {
	hello := time.NewTicker(a.cfg.Mesh.HelloInterval)
	defer hello.Stop()
	statusEvery := a.cfg.StatusInterval
	if statusEvery <= 0 {
		statusEvery = 5 * time.Second
	}
	st := time.NewTicker(statusEvery)
	defer st.Stop()
	a.tickHello()
	for {
		select {
		case <-ctx.Done():
			return
		case <-hello.C:
			a.tickHello()
		case <-st.C:
			if err := a.BroadcastStatus(); err != nil {
				a.log.Debug("рассылка состояния", "err", err)
			}
		}
	}
}

func (a *Agent) tickHello() {
	lost, err := a.runner.Hello()
	for _, id := range lost {
		a.log.Info("сосед потерян", "neighbor", id)
	}
	if err != nil {
		a.log.Debug("HELLO", "err", err)
	}
}

// deliver вызывается для каждого нового сообщения сети. Шлюз публикует
// его в Kafka, остальные узлы только пересылают.
func (a *Agent) deliver(p mesh.Packet) {
	if a.pub == nil {
		return
	}
	var payload pb.MeshPayload
	if err := proto.Unmarshal(p.Payload, &payload); err != nil {
		a.log.Warn("испорченное сообщение", "origin", p.Origin, "err", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var (
		topic, key string
		msg        proto.Message
	)
	switch body := payload.GetBody().(type) {
	case *pb.MeshPayload_Observation:
		topic, key, msg = bus.TopicObservations, body.Observation.GetPostId(), body.Observation
	case *pb.MeshPayload_Status:
		topic, key, msg = bus.TopicNodeStatus, body.Status.GetPostId(), body.Status
	default:
		return
	}
	data, err := proto.Marshal(msg)
	if err == nil {
		err = a.pub.Publish(ctx, topic, key, data)
	}
	if err != nil {
		a.log.Warn("публикация в Kafka", "topic", topic, "err", err)
	}
}
