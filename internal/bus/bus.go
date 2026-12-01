// Package bus — публикация и чтение сообщений Kafka.
//
// Сервисы зависят от интерфейса Publisher, а не от клиента Kafka, поэтому
// в unit-тестах вместо брокера подставляется Memory.
package bus

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
)

// Топики системы.
const (
	TopicObservations = "observations"
	TopicAlerts       = "alerts"
	TopicNodeStatus   = "node-status"
)

// Publisher отправляет сообщение в топик; ключ задаёт партицию.
type Publisher interface {
	Publish(ctx context.Context, topic, key string, value []byte) error
}

// Message — принятое сообщение.
type Message struct {
	Topic string
	Key   string
	Value []byte
}

// Kafka — публикация в Kafka. Ключ хэшируется в партицию, поэтому
// сообщения одного поста (или трека) читаются по порядку.
type Kafka struct{ w *kafka.Writer }

// NewKafka создаёт публикатора; топики создаются автоматически.
func NewKafka(brokers []string) *Kafka {
	return &Kafka{w: &kafka.Writer{
		Addr:                   kafka.TCP(brokers...),
		Balancer:               &kafka.Hash{},
		AllowAutoTopicCreation: true,
		BatchTimeout:           10 * time.Millisecond,
		RequiredAcks:           kafka.RequireOne,
	}}
}

// Publish отправляет сообщение; при ошибке «топик ещё не создан» повторяет.
func (k *Kafka) Publish(ctx context.Context, topic, key string, value []byte) error {
	msg := kafka.Message{Topic: topic, Key: []byte(key), Value: value}
	var err error
	for attempt := range 5 {
		if err = k.w.WriteMessages(ctx, msg); err == nil {
			return nil
		}
		if !errors.Is(err, kafka.LeaderNotAvailable) && !errors.Is(err, kafka.UnknownTopicOrPartition) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 200 * time.Millisecond):
		}
	}
	return err
}

// Close сбрасывает буферы.
func (k *Kafka) Close() error { return k.w.Close() }

// EnsureTopics создаёт топики, если их ещё нет. Читатель группы kafka-go,
// запущенный до появления топика, ждёт молча, поэтому сервисы создают
// топики сами при старте; повторное создание ничего не меняет.
func EnsureTopics(ctx context.Context, brokers []string, partitions int, topics ...string) error {
	var err error
	for attempt := range 30 {
		if err = createTopics(ctx, brokers[0], partitions, topics); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(min(attempt+1, 5)) * time.Second):
		}
	}
	return err
}

func createTopics(ctx context.Context, broker string, partitions int, topics []string) error {
	conn, err := kafka.DialContext(ctx, "tcp", broker)
	if err != nil {
		return err
	}
	defer conn.Close()
	controller, err := conn.Controller()
	if err != nil {
		return err
	}
	cc, err := kafka.DialContext(ctx, "tcp", net.JoinHostPort(controller.Host, strconv.Itoa(controller.Port)))
	if err != nil {
		return err
	}
	defer cc.Close()
	configs := make([]kafka.TopicConfig, 0, len(topics))
	for _, t := range topics {
		configs = append(configs, kafka.TopicConfig{Topic: t, NumPartitions: partitions, ReplicationFactor: 1})
	}
	err = cc.CreateTopics(configs...)
	if errors.Is(err, kafka.TopicAlreadyExists) {
		return nil
	}
	return err
}

// Consume читает топик в составе группы (у каждого топика должна быть
// своя группа: два читателя kafka-go одной группы на разных топиках
// бесконечно перебалансируют её) и передаёт сообщения handle, пока
// не отменён ctx. Ошибка обработчика логируется, сообщение пропускается:
// одно испорченное сообщение не должно останавливать сервис.
func Consume(ctx context.Context, brokers []string, topic, group string, log *slog.Logger, handle func(context.Context, Message) error) error {
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		Topic:          topic,
		GroupID:        group,
		MinBytes:       1,
		MaxBytes:       10 << 20,
		MaxWait:        200 * time.Millisecond,
		CommitInterval: time.Second,
		StartOffset:    kafka.LastOffset,
	})
	defer r.Close()
	for {
		m, err := r.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Warn("чтение Kafka", "topic", topic, "err", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Second):
			}
			continue
		}
		if err := handle(ctx, Message{Topic: m.Topic, Key: string(m.Key), Value: m.Value}); err != nil {
			log.Warn("сообщение пропущено", "topic", topic, "key", string(m.Key), "err", err)
		}
	}
}

// Memory — публикатор в памяти для тестов.
type Memory struct {
	mu       sync.Mutex
	messages []Message
	notify   chan struct{}
	Err      error // если задана, Publish возвращает её
}

// NewMemory создаёт пустую шину.
func NewMemory() *Memory { return &Memory{notify: make(chan struct{}, 1)} }

// Publish запоминает сообщение.
func (m *Memory) Publish(_ context.Context, topic, key string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	m.messages = append(m.messages, Message{topic, key, append([]byte(nil), value...)})
	select {
	case m.notify <- struct{}{}:
	default:
	}
	return nil
}

// Messages — сообщения топика (все, если topic пуст).
func (m *Memory) Messages(topic string) []Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Message
	for _, msg := range m.messages {
		if topic == "" || msg.Topic == topic {
			out = append(out, msg)
		}
	}
	return out
}

// Wait ждёт, пока в топике наберётся n сообщений, или истечёт timeout.
func (m *Memory) Wait(topic string, n int, timeout time.Duration) []Message {
	deadline := time.After(timeout)
	for {
		if got := m.Messages(topic); len(got) >= n {
			return got
		}
		select {
		case <-m.notify:
		case <-deadline:
			return m.Messages(topic)
		case <-time.After(20 * time.Millisecond):
		}
	}
}
