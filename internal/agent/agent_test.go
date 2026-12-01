package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/bus"
	"github.com/arijjia/skypost/internal/mesh"
	"github.com/arijjia/skypost/internal/meshnet"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type node struct {
	agent *Agent
	tr    *meshnet.Transport
}

func fastConfig(id string, gateway bool) Config {
	m := mesh.DefaultConfig(id, gateway)
	m.HelloInterval = 30 * time.Millisecond
	m.NeighborLoss = 200 * time.Millisecond
	return Config{Mesh: m, StatusInterval: 100 * time.Millisecond}
}

func start(t *testing.T, ctx context.Context, id string, pub bus.Publisher) node {
	t.Helper()
	tr, err := meshnet.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := New(fastConfig(id, pub != nil), tr, pub, quiet, nil)
	go func() { _ = tr.Serve(func(p mesh.Packet) { _ = a.Runner().Handle(p) }) }()
	go a.Run(ctx)
	t.Cleanup(func() { _ = tr.Close() })
	return node{a, tr}
}

func peers(t *testing.T, n node, others ...node) {
	t.Helper()
	var addrs []string
	for _, o := range others {
		addrs = append(addrs, o.tr.Addr().String())
	}
	if err := n.tr.SetPeers(addrs); err != nil {
		t.Fatal(err)
	}
}

func decodeObs(t *testing.T, m bus.Message) *pb.Observation {
	t.Helper()
	var o pb.Observation
	if err := proto.Unmarshal(m.Value, &o); err != nil {
		t.Fatal(err)
	}
	return &o
}

// Три агента на loopback: post-a — post-b — gw. Модуль зрения отдаёт
// наблюдение агенту post-a по gRPC, шлюз публикует его в «Kafka».
func TestThreeAgentsDeliverToGateway(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	kafka := bus.NewMemory()
	a := start(t, ctx, "post-a", nil)
	b := start(t, ctx, "post-b", nil)
	gw := start(t, ctx, "gw", kafka)
	peers(t, a, b)
	peers(t, b, a, gw)
	peers(t, gw, b)

	// Ждём, пока соседи найдут друг друга.
	deadline := time.Now().Add(3 * time.Second)
	for len(a.agent.Runner().Neighbors()) == 0 || len(gw.agent.Runner().Neighbors()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("соседи не нашлись")
		}
		time.Sleep(20 * time.Millisecond)
	}

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	pb.RegisterObservationSinkServer(srv, a.agent)
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	stream, err := pb.NewObservationSinkClient(conn).Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if err := stream.Send(&pb.Observation{AzimuthDeg: float64(10 * i), ElevationDeg: 20, TargetClass: pb.TargetClass_TARGET_CLASS_DRONE, LocalTrackId: 4}); err != nil {
			t.Fatal(err)
		}
	}
	summary, err := stream.CloseAndRecv()
	if err != nil || summary.Accepted != 3 {
		t.Fatal(summary, err)
	}

	got := kafka.Wait(bus.TopicObservations, 3, 3*time.Second)
	if len(got) != 3 {
		t.Fatalf("до шлюза дошло %d наблюдений из 3", len(got))
	}
	for i, m := range got {
		o := decodeObs(t, m)
		if m.Key != "post-a" || o.PostId != "post-a" || o.Seq != uint64(i+1) || o.TimeUnixMs == 0 {
			t.Fatalf("наблюдение %d: key %s, %v", i, m.Key, o)
		}
	}

	// Состояния всех трёх узлов доходят до node-status.
	seen := map[string]bool{}
	deadline = time.Now().Add(3 * time.Second)
	for len(seen) < 3 && time.Now().Before(deadline) {
		for _, m := range kafka.Messages(bus.TopicNodeStatus) {
			seen[m.Key] = true
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(seen) != 3 {
		t.Fatalf("состояния узлов: %v", seen)
	}

	// post-b выключается: шлюз через NeighborLoss его забывает.
	_ = b.tr.Close()
	deadline = time.Now().Add(2 * time.Second)
	for len(gw.agent.Runner().Neighbors()) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("шлюз не заметил потерю соседа")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type badTransport struct{}

func (badTransport) Send(string, mesh.Packet) error { return errors.New("нет связи") }
func (badTransport) Broadcast(mesh.Packet) error    { return errors.New("нет связи") }

func TestDeliverEdgeCases(t *testing.T) {
	kafka := bus.NewMemory()
	a := New(fastConfig("gw", true), badTransport{}, kafka, nil, nil)
	if a.log == nil || a.now == nil {
		t.Fatal("значения по умолчанию")
	}
	a.log = quiet
	a.deliver(mesh.Packet{Payload: []byte{0xff}}) // мусор
	empty, _ := proto.Marshal(&pb.MeshPayload{})  // пустое тело
	a.deliver(mesh.Packet{Payload: empty})
	if len(kafka.Messages("")) != 0 {
		t.Fatal("мусор опубликован")
	}
	kafka.Err = errors.New("kafka down")
	// Ошибка Kafka и транспорта не роняет агента.
	if err := a.Observe(context.Background(), &pb.Observation{PostId: "x", TimeUnixMs: 5}); err != nil {
		t.Fatal(err)
	}
	if err := a.BroadcastStatus(); err != nil {
		t.Fatalf("нет соседей — некому отправлять: %v", err)
	}
	a.tickHello()

	// Узел без шлюза ничего не публикует.
	plain := New(fastConfig("p", false), badTransport{}, nil, quiet, nil)
	if err := plain.Observe(context.Background(), &pb.Observation{}); err != nil {
		t.Fatal(err)
	}
	// Run завершается по отмене контекста.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { plain.Run(ctx); close(done) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	cfg := fastConfig("q", false)
	cfg.StatusInterval = 0
	zero := New(cfg, badTransport{}, nil, quiet, nil)
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	zero.Run(ctx2)
}

type brokenStream struct {
	pb.ObservationSink_PushServer
}

func (brokenStream) Recv() (*pb.Observation, error) { return nil, errors.New("обрыв") }
func (brokenStream) Context() context.Context       { return context.Background() }

func TestPushStreamError(t *testing.T) {
	a := New(fastConfig("p", false), badTransport{}, nil, quiet, nil)
	if err := a.Push(brokenStream{}); err == nil {
		t.Fatal("ждали ошибку потока")
	}
}
