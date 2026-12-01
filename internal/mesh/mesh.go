// Package mesh — логика узла mesh-сети без ввода-вывода.
//
// Узел знает только своих соседей — тех, от кого недавно слышал HELLO.
// Сообщения доставляются управляемым затоплением: каждый узел пересылает
// новое для себя сообщение всем живым соседям, кроме того, от кого его
// получил, и уменьшает счётчик прыжков (TTL). Повторно пришедшее сообщение
// (тот же ключ «источник, номер») не пересылается.
//
// Затопление не строит маршрутов: если узел пропал, сообщение просто
// приходит к шлюзу по другим путям. Цена — лишний трафик, но для десятка
// постов и редких наблюдений это неважно, а надёжность выше.
//
// Время передаётся в методы явно, а сеть — через Transport: так сеть из
// нескольких узлов проверяется в памяти, без сокетов и ожиданий.
package mesh

import (
	"slices"
	"time"
)

// Kind — тип пакета.
type Kind uint8

const (
	// KindHello — «я жив», рассылается соседям раз в HelloInterval.
	KindHello Kind = iota + 1
	// KindData — сообщение с полезной нагрузкой, идёт затоплением.
	KindData
)

// Packet — то, что узлы передают друг другу.
type Packet struct {
	Kind    Kind
	From    string // кто отправил этот экземпляр пакета (последний прыжок)
	Gateway bool   // для HELLO: отправитель — шлюз
	Origin  string // для Data: узел-источник
	Seq     uint64 // для Data: номер сообщения у источника
	TTL     int    // для Data: сколько ещё прыжков разрешено
	Payload []byte
}

// Key — уникальный ключ сообщения в сети.
type Key struct {
	Origin string
	Seq    uint64
}

// Key возвращает ключ сообщения.
func (p Packet) Key() Key { return Key{p.Origin, p.Seq} }

// Config — параметры узла.
type Config struct {
	ID            string
	Gateway       bool
	HelloInterval time.Duration // как часто рассылать HELLO
	NeighborLoss  time.Duration // сосед, молчащий дольше, считается потерянным
	TTL           int           // начальный счётчик прыжков
	SeenWindow    time.Duration // сколько помнить ключи пересланных сообщений
}

// DefaultConfig — значения из архитектуры: HELLO раз в секунду, потеря
// через 3 секунды молчания.
func DefaultConfig(id string, gateway bool) Config {
	return Config{
		ID:            id,
		Gateway:       gateway,
		HelloInterval: time.Second,
		NeighborLoss:  3 * time.Second,
		TTL:           8,
		SeenWindow:    time.Minute,
	}
}

// Neighbor — сведения о соседе.
type Neighbor struct {
	ID       string
	Gateway  bool
	LastSeen time.Time
	Received uint64 // пакетов получено от соседа
}

// Stats — счётчики узла.
type Stats struct {
	Originated uint64 // создано своих сообщений
	Delivered  uint64 // новых чужих сообщений получено
	Forwarded  uint64 // сообщений переслано дальше
	Duplicates uint64 // отброшено повторов
	Expired    uint64 // отброшено с исчерпанным TTL
}

// Node — состояние узла.
type Node struct {
	cfg       Config
	neighbors map[string]*Neighbor
	seen      map[Key]time.Time
	lastPrune time.Time
	seq       uint64
	stats     Stats
}

// NewNode создаёт узел.
func NewNode(cfg Config) *Node {
	return &Node{cfg: cfg, neighbors: map[string]*Neighbor{}, seen: map[Key]time.Time{}}
}

// ID — идентификатор узла.
func (n *Node) ID() string { return n.cfg.ID }

// Config — параметры узла.
func (n *Node) Config() Config { return n.cfg }

// Stats — текущие счётчики.
func (n *Node) Stats() Stats { return n.stats }

// Hello — пакет HELLO для рассылки соседям.
func (n *Node) Hello() Packet {
	return Packet{Kind: KindHello, From: n.cfg.ID, Gateway: n.cfg.Gateway}
}

// Originate создаёт новое сообщение и возвращает его вместе со списком
// соседей, которым его надо отправить. Своё сообщение сразу считается
// виденным, чтобы эхо от соседей не пересылалось.
func (n *Node) Originate(payload []byte, now time.Time) (Packet, []string) {
	n.seq++
	n.stats.Originated++
	p := Packet{Kind: KindData, From: n.cfg.ID, Origin: n.cfg.ID, Seq: n.seq, TTL: n.cfg.TTL, Payload: payload}
	n.remember(p.Key(), now)
	return p, n.alive(now, "")
}

// Decision — что делать с принятым пакетом.
type Decision struct {
	Deliver bool     // сообщение новое: передать приложению (шлюз — в Kafka)
	Forward *Packet  // что переслать (nil — ничего)
	To      []string // кому переслать
}

// Receive обрабатывает пакет, пришедший от соседа.
func (n *Node) Receive(p Packet, now time.Time) Decision {
	if p.From == n.cfg.ID {
		return Decision{} // собственный пакет, вернувшийся по широковещанию
	}
	nb := n.touch(p.From, now)
	if p.Kind == KindHello {
		nb.Gateway = p.Gateway
		return Decision{}
	}
	if p.Kind != KindData {
		return Decision{}
	}
	if _, ok := n.seen[p.Key()]; ok {
		n.stats.Duplicates++
		return Decision{}
	}
	n.remember(p.Key(), now)
	n.stats.Delivered++
	d := Decision{Deliver: true}
	if p.TTL <= 1 {
		n.stats.Expired++
		return d
	}
	to := n.alive(now, p.From)
	to = slices.DeleteFunc(to, func(id string) bool { return id == p.Origin })
	if len(to) == 0 {
		return d
	}
	fwd := p
	fwd.From = n.cfg.ID
	fwd.TTL--
	n.stats.Forwarded++
	d.Forward, d.To = &fwd, to
	return d
}

// Expire удаляет соседей, молчащих дольше NeighborLoss, и старые ключи
// сообщений; возвращает идентификаторы потерянных соседей.
func (n *Node) Expire(now time.Time) []string {
	var lost []string
	for id, nb := range n.neighbors {
		if now.Sub(nb.LastSeen) > n.cfg.NeighborLoss {
			lost = append(lost, id)
			delete(n.neighbors, id)
		}
	}
	slices.Sort(lost)
	n.prune(now)
	return lost
}

// Neighbors — живые соседи, по возрастанию идентификатора.
func (n *Node) Neighbors(now time.Time) []Neighbor {
	out := make([]Neighbor, 0, len(n.neighbors))
	for _, nb := range n.neighbors {
		if now.Sub(nb.LastSeen) <= n.cfg.NeighborLoss {
			out = append(out, *nb)
		}
	}
	slices.SortFunc(out, func(a, b Neighbor) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return out
}

// Seen — сколько ключей сообщений узел сейчас помнит.
func (n *Node) Seen() int { return len(n.seen) }

func (n *Node) touch(id string, now time.Time) *Neighbor {
	nb, ok := n.neighbors[id]
	if !ok {
		nb = &Neighbor{ID: id}
		n.neighbors[id] = nb
	}
	nb.LastSeen = now
	nb.Received++
	return nb
}

// alive — живые соседи, кроме except.
func (n *Node) alive(now time.Time, except string) []string {
	var out []string
	for _, nb := range n.Neighbors(now) {
		if nb.ID != except {
			out = append(out, nb.ID)
		}
	}
	return out
}

func (n *Node) remember(k Key, now time.Time) {
	n.seen[k] = now
	if now.Sub(n.lastPrune) > n.cfg.SeenWindow {
		n.prune(now)
	}
}

// prune забывает ключи старше SeenWindow: к этому времени копии сообщения
// давно разошлись по сети.
func (n *Node) prune(now time.Time) {
	n.lastPrune = now
	for k, t := range n.seen {
		if now.Sub(t) > n.cfg.SeenWindow {
			delete(n.seen, k)
		}
	}
}
