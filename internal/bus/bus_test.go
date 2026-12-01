package bus

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMemory(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	if err := m.Publish(ctx, TopicAlerts, "t1", []byte("a")); err != nil {
		t.Fatal(err)
	}
	_ = m.Publish(ctx, TopicObservations, "p1", []byte("o"))
	if got := m.Wait(TopicAlerts, 1, time.Second); len(got) != 1 || got[0].Key != "t1" {
		t.Fatal(got)
	}
	if got := m.Wait(TopicNodeStatus, 1, 50*time.Millisecond); len(got) != 0 {
		t.Fatal(got)
	}
	if len(m.Messages("")) != 2 {
		t.Fatal("все сообщения")
	}
	m.Err = errors.New("down")
	if err := m.Publish(ctx, TopicAlerts, "x", nil); err == nil {
		t.Fatal("ждали ошибку")
	}
}

// Интеграционный тест на настоящем брокере: SKYPOST_TEST_KAFKA=localhost:9092.
func TestKafkaRoundTrip(t *testing.T) {
	broker := os.Getenv("SKYPOST_TEST_KAFKA")
	if broker == "" {
		t.Skip("SKYPOST_TEST_KAFKA не задан")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	topic := "test-" + strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	if err := EnsureTopics(ctx, []string{broker}, 1, topic); err != nil {
		t.Fatal(err)
	}
	if err := EnsureTopics(ctx, []string{broker}, 1, topic); err != nil {
		t.Fatalf("повторное создание: %v", err)
	}
	k := NewKafka([]string{broker})
	defer k.Close()
	got := make(chan Message, 10)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	go func() {
		_ = Consume(ctx, []string{broker}, topic, "g-"+topic, log, func(_ context.Context, m Message) error {
			got <- m
			if string(m.Value) == "bad" {
				return errors.New("испорчено")
			}
			return nil
		})
	}()
	// Читатель группы стартует с конца топика: публикуем, пока не прочтёт.
	deadline := time.After(50 * time.Second)
	for {
		if err := k.Publish(ctx, topic, "k", []byte("bad")); err != nil {
			t.Fatal(err)
		}
		if err := k.Publish(ctx, topic, "k", []byte("v")); err != nil {
			t.Fatal(err)
		}
		select {
		case m := <-got:
			if m.Key != "k" || m.Topic != topic {
				t.Fatalf("%+v", m)
			}
			return
		case <-time.After(2 * time.Second):
		case <-deadline:
			t.Fatal("сообщение не прочитано")
		}
	}
}

func TestEnsureTopicsUnreachable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	if err := EnsureTopics(ctx, []string{"127.0.0.1:1"}, 1, "x"); err == nil {
		t.Fatal("ждали ошибку")
	}
}

func TestConsumeStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	go func() {
		done <- Consume(ctx, []string{"127.0.0.1:1"}, "x", "g", log, func(context.Context, Message) error { return nil })
	}()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Consume не остановился")
	}
}
