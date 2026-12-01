package mesh

import (
	"sync"
	"time"
)

// Transport — канал до соседей: UDP в агенте, память в тестах.
type Transport interface {
	// Send отправляет пакет одному соседу.
	Send(to string, p Packet) error
	// Broadcast отправляет пакет всем, кто может услышать узел (для HELLO:
	// соседи ещё неизвестны).
	Broadcast(p Packet) error
}

// Runner связывает узел с транспортом и делает его потокобезопасным:
// пакеты приходят из сетевой горутины, наблюдения — из gRPC, таймеры — из
// третьей.
type Runner struct {
	mu        sync.Mutex
	node      *Node
	transport Transport
	deliver   func(Packet)
	now       func() time.Time
}

// NewRunner создаёт обёртку. deliver вызывается для каждого нового
// сообщения (в том числе своего), now — источник времени (nil — time.Now).
func NewRunner(node *Node, t Transport, deliver func(Packet), now func() time.Time) *Runner {
	if now == nil {
		now = time.Now
	}
	if deliver == nil {
		deliver = func(Packet) {}
	}
	return &Runner{node: node, transport: t, deliver: deliver, now: now}
}

// Hello рассылает HELLO и забывает молчащих соседей; вызывается раз в
// HelloInterval. Возвращает потерянных соседей.
func (r *Runner) Hello() ([]string, error) {
	r.mu.Lock()
	hello := r.node.Hello()
	lost := r.node.Expire(r.now())
	r.mu.Unlock()
	return lost, r.transport.Broadcast(hello)
}

// Publish отправляет своё сообщение в сеть.
func (r *Runner) Publish(payload []byte) (Packet, error) {
	r.mu.Lock()
	p, to := r.node.Originate(payload, r.now())
	r.mu.Unlock()
	r.deliver(p)
	return p, r.sendAll(p, to)
}

// Handle обрабатывает пакет, принятый транспортом.
func (r *Runner) Handle(p Packet) error {
	r.mu.Lock()
	d := r.node.Receive(p, r.now())
	r.mu.Unlock()
	if d.Deliver {
		r.deliver(p)
	}
	if d.Forward == nil {
		return nil
	}
	return r.sendAll(*d.Forward, d.To)
}

// Neighbors — живые соседи.
func (r *Runner) Neighbors() []Neighbor {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.node.Neighbors(r.now())
}

// Stats — счётчики узла.
func (r *Runner) Stats() Stats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.node.Stats()
}

// Node — узел (для чтения конфигурации).
func (r *Runner) Node() *Node { return r.node }

// sendAll отправляет пакет всем адресатам; ошибка одного не мешает другим,
// возвращается первая.
func (r *Runner) sendAll(p Packet, to []string) error {
	var first error
	for _, id := range to {
		if err := r.transport.Send(id, p); err != nil && first == nil {
			first = err
		}
	}
	return first
}
