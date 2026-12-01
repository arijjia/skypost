package mesh

import (
	"errors"
	"slices"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// memNet — сеть узлов в памяти: связи задаются явно, пакеты идут через
// очередь, время — общие часы.
type memNet struct {
	now     time.Time
	links   map[string]map[string]bool
	runners map[string]*Runner
	down    map[string]bool
	queue   []queued
	got     map[string][]Packet // что доставлено приложению каждого узла
	sent    int                 // всего передач по радио
	failTo  string              // отправка этому узлу возвращает ошибку
}

type queued struct {
	to string
	p  Packet
}

type memTransport struct {
	net *memNet
	id  string
}

var errLink = errors.New("канал недоступен")

func (t memTransport) Send(to string, p Packet) error {
	if to == t.net.failTo {
		return errLink
	}
	if !t.net.links[t.id][to] {
		return nil // нет прямой видимости — пакет теряется
	}
	t.net.sent++
	t.net.queue = append(t.net.queue, queued{to, p})
	return nil
}

func (t memTransport) Broadcast(p Packet) error {
	for to := range t.net.links[t.id] {
		if err := t.Send(to, p); err != nil {
			return err
		}
	}
	return nil
}

func newMemNet(gateway string, edges [][2]string) *memNet {
	n := &memNet{
		now:     t0,
		links:   map[string]map[string]bool{},
		runners: map[string]*Runner{},
		down:    map[string]bool{},
		got:     map[string][]Packet{},
	}
	add := func(id string) {
		if _, ok := n.runners[id]; ok {
			return
		}
		n.links[id] = map[string]bool{}
		node := NewNode(DefaultConfig(id, id == gateway))
		n.runners[id] = NewRunner(node, memTransport{n, id}, func(p Packet) {
			n.got[id] = append(n.got[id], p)
		}, func() time.Time { return n.now })
	}
	for _, e := range edges {
		add(e[0])
		add(e[1])
		n.links[e[0]][e[1]] = true
		n.links[e[1]][e[0]] = true
	}
	return n
}

// drain доставляет пакеты, пока очередь не опустеет.
func (n *memNet) drain(t *testing.T) {
	t.Helper()
	for steps := 0; len(n.queue) > 0; steps++ {
		if steps > 10000 {
			t.Fatal("пакеты ходят по кругу")
		}
		q := n.queue[0]
		n.queue = n.queue[1:]
		if n.down[q.to] {
			continue
		}
		if err := n.runners[q.to].Handle(q.p); err != nil {
			t.Fatal(err)
		}
	}
}

// hello — один раунд HELLO от всех живых узлов.
func (n *memNet) hello(t *testing.T) {
	t.Helper()
	ids := make([]string, 0, len(n.runners))
	for id := range n.runners {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if n.down[id] {
			continue
		}
		if _, err := n.runners[id].Hello(); err != nil {
			t.Fatal(err)
		}
	}
	n.drain(t)
}

func (n *memNet) advance(d time.Duration) { n.now = n.now.Add(d) }

func (n *memNet) publish(t *testing.T, from string, payload string) Packet {
	t.Helper()
	p, err := n.runners[from].Publish([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	n.drain(t)
	return p
}

// Сеть из 6 узлов: два пути от p1 до шлюза и тупиковый p6.
//
//	p1 — p2 — p3 — gw
//	 \               /
//	  p4 ———— p5 ———
//	p6 — p3
var sixNodes = [][2]string{
	{"p1", "p2"}, {"p2", "p3"}, {"p3", "gw"},
	{"p1", "p4"}, {"p4", "p5"}, {"p5", "gw"},
	{"p6", "p3"},
}

func countFrom(ps []Packet, origin string) int {
	c := 0
	for _, p := range ps {
		if p.Origin == origin {
			c++
		}
	}
	return c
}

func TestDeliveryToGatewayAndAroundLostNode(t *testing.T) {
	net := newMemNet("gw", sixNodes)
	net.hello(t)
	if got := len(net.runners["p1"].Neighbors()); got != 2 {
		t.Fatalf("у p1 соседей %d, ждали 2", got)
	}
	if nb := net.runners["p3"].Neighbors(); !slices.ContainsFunc(nb, func(n Neighbor) bool { return n.ID == "gw" && n.Gateway }) {
		t.Fatalf("p3 не знает, что gw — шлюз: %+v", nb)
	}

	net.publish(t, "p1", "наблюдение 1")
	if got := countFrom(net.got["gw"], "p1"); got != 1 {
		t.Fatalf("шлюз получил %d копий, ждали ровно 1", got)
	}
	for id := range net.runners {
		if countFrom(net.got[id], "p1") != 1 {
			t.Fatalf("узел %s получил %d копий", id, countFrom(net.got[id], "p1"))
		}
	}

	// Пост p2 выключается; через 3 секунды соседи его забывают, а
	// сообщение идёт к шлюзу в обход через p4 и p5.
	net.down["p2"] = true
	for range 4 {
		net.advance(time.Second)
		net.hello(t)
	}
	if slices.ContainsFunc(net.runners["p1"].Neighbors(), func(n Neighbor) bool { return n.ID == "p2" }) {
		t.Fatal("p1 всё ещё считает p2 соседом")
	}
	net.publish(t, "p1", "наблюдение 2")
	if got := countFrom(net.got["gw"], "p1"); got != 2 {
		t.Fatalf("после потери p2 шлюз получил %d сообщений, ждали 2", got)
	}

	// Без p4 сеть разорвана: от p1 до шлюза не дойти.
	net.down["p4"] = true
	for range 4 {
		net.advance(time.Second)
		net.hello(t)
	}
	net.publish(t, "p1", "наблюдение 3")
	if got := countFrom(net.got["gw"], "p1"); got != 2 {
		t.Fatalf("при разрыве сети шлюз получил %d сообщений", got)
	}

	// Из-за тупика p6 сообщения до шлюза тоже доходят.
	net.publish(t, "p6", "с тупика")
	if countFrom(net.got["gw"], "p6") != 1 {
		t.Fatal("сообщение p6 не дошло")
	}
}

func TestDuplicatesNotForwardedTwice(t *testing.T) {
	// Полный граф из 4 узлов: каждое сообщение приходит к узлу по
	// нескольким путям, но каждый узел пересылает его не больше одного раза.
	net := newMemNet("d", [][2]string{{"a", "b"}, {"a", "c"}, {"a", "d"}, {"b", "c"}, {"b", "d"}, {"c", "d"}})
	net.hello(t)
	before := net.sent
	net.publish(t, "a", "x")
	var forwarded, dups uint64
	for id, r := range net.runners {
		s := r.Stats()
		if s.Forwarded > 1 {
			t.Fatalf("%s переслал %d раз", id, s.Forwarded)
		}
		forwarded += s.Forwarded
		dups += s.Duplicates
	}
	if dups == 0 {
		t.Fatal("ждали отброшенные повторы")
	}
	// a отправил 3 копии, каждый из b, c, d переслал двум остальным (не a).
	if got := net.sent - before; got != 3+3*2 {
		t.Fatalf("передач %d", got)
	}
	if forwarded != 3 {
		t.Fatalf("переслано %d", forwarded)
	}
}

func TestTTLLimitsHops(t *testing.T) {
	// Цепочка длиннее TTL: сообщение гаснет, не дойдя до конца.
	chain := [][2]string{}
	ids := []string{"n0", "n1", "n2", "n3", "n4", "n5", "n6", "n7", "n8", "n9"}
	for i := 1; i < len(ids); i++ {
		chain = append(chain, [2]string{ids[i-1], ids[i]})
	}
	net := newMemNet("n9", chain)
	net.hello(t)
	net.publish(t, "n0", "далеко")
	// TTL 8: от n0 сообщение проходит 8 прыжков — до n8 включительно.
	if countFrom(net.got["n8"], "n0") != 1 {
		t.Fatal("n8 не получил сообщение")
	}
	if countFrom(net.got["n9"], "n0") != 0 {
		t.Fatal("сообщение прошло дальше TTL")
	}
	if net.runners["n8"].Stats().Expired != 1 {
		t.Fatal("n8 должен был отметить исчерпанный TTL")
	}
}

func TestReceiveIgnoresOwnAndUnknownPackets(t *testing.T) {
	n := NewNode(DefaultConfig("a", false))
	if d := n.Receive(Packet{Kind: KindData, From: "a", Origin: "a", Seq: 1, TTL: 3}, t0); d.Deliver || d.Forward != nil {
		t.Fatal("свой пакет обработан")
	}
	if d := n.Receive(Packet{Kind: 99, From: "b"}, t0); d.Deliver {
		t.Fatal("неизвестный тип доставлен")
	}
	// Единственный сосед — отправитель: пересылать некому.
	if d := n.Receive(Packet{Kind: KindData, From: "b", Origin: "b", Seq: 1, TTL: 3}, t0); !d.Deliver || d.Forward != nil {
		t.Fatalf("решение %+v", d)
	}
	if n.ID() != "a" || n.Config().TTL != 8 {
		t.Fatal("конфигурация")
	}
}

func TestOriginNotSentBackToSource(t *testing.T) {
	n := NewNode(DefaultConfig("b", false))
	n.Receive(Packet{Kind: KindHello, From: "a"}, t0)
	n.Receive(Packet{Kind: KindHello, From: "c"}, t0)
	n.Receive(Packet{Kind: KindHello, From: "src"}, t0)
	d := n.Receive(Packet{Kind: KindData, From: "a", Origin: "src", Seq: 5, TTL: 4, Payload: []byte("p")}, t0)
	if d.Forward == nil || !slices.Equal(d.To, []string{"c"}) {
		t.Fatalf("переслать надо только c: %+v", d)
	}
	if d.Forward.TTL != 3 || d.Forward.From != "b" || d.Forward.Origin != "src" {
		t.Fatalf("пересылаемый пакет %+v", d.Forward)
	}
}

func TestSeenKeysExpire(t *testing.T) {
	cfg := DefaultConfig("a", false)
	n := NewNode(cfg)
	n.Receive(Packet{Kind: KindData, From: "b", Origin: "b", Seq: 1, TTL: 2}, t0)
	if n.Seen() != 1 {
		t.Fatal("ключ не запомнен")
	}
	later := t0.Add(cfg.SeenWindow + time.Second)
	// Новый ключ через окно запускает чистку старых.
	n.Receive(Packet{Kind: KindData, From: "b", Origin: "b", Seq: 2, TTL: 2}, later)
	if n.Seen() != 1 {
		t.Fatalf("старый ключ не забыт: %d", n.Seen())
	}
	// Забытое сообщение снова считается новым.
	if d := n.Receive(Packet{Kind: KindData, From: "b", Origin: "b", Seq: 1, TTL: 2}, later); !d.Deliver {
		t.Fatal("ключ после окна должен быть новым")
	}
	lost := n.Expire(later.Add(2 * cfg.SeenWindow))
	if !slices.Equal(lost, []string{"b"}) || n.Seen() != 0 {
		t.Fatalf("lost %v, seen %d", lost, n.Seen())
	}
}

func TestNeighborsSortedAndStale(t *testing.T) {
	n := NewNode(DefaultConfig("x", false))
	for _, id := range []string{"c", "a", "b"} {
		n.Receive(Packet{Kind: KindHello, From: id}, t0)
	}
	n.Receive(Packet{Kind: KindHello, From: "a"}, t0.Add(2*time.Second))
	got := n.Neighbors(t0.Add(4 * time.Second))
	if len(got) != 1 || got[0].ID != "a" || got[0].Received != 2 {
		t.Fatalf("соседи %+v", got)
	}
	all := n.Neighbors(t0)
	if len(all) != 3 || all[0].ID != "a" || all[1].ID != "b" || all[2].ID != "c" {
		t.Fatalf("порядок %+v", all)
	}
}

func TestRunnerReportsTransportErrors(t *testing.T) {
	net := newMemNet("b", [][2]string{{"a", "b"}, {"a", "c"}})
	net.hello(t)
	net.failTo = "b"
	if _, err := net.runners["a"].Publish([]byte("x")); !errors.Is(err, errLink) {
		t.Fatalf("err = %v", err)
	}
	if _, err := net.runners["a"].Hello(); !errors.Is(err, errLink) {
		t.Fatalf("hello err = %v", err)
	}
	// c пересылает b — ошибка транспорта возвращается из Handle.
	err := net.runners["c"].Handle(Packet{Kind: KindData, From: "a", Origin: "z", Seq: 1, TTL: 5})
	if err != nil {
		t.Fatalf("у c нет соседа b, пересылать некуда: %v", err)
	}
	err = net.runners["a"].Handle(Packet{Kind: KindData, From: "c", Origin: "z", Seq: 2, TTL: 5})
	if !errors.Is(err, errLink) {
		t.Fatalf("err = %v", err)
	}
	if net.runners["a"].Node().ID() != "a" {
		t.Fatal("Node")
	}
}

func TestRunnerDefaults(t *testing.T) {
	r := NewRunner(NewNode(DefaultConfig("solo", true)), memTransport{newMemNet("", nil), "solo"}, nil, nil)
	if _, err := r.Publish([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if r.Stats().Originated != 1 || len(r.Neighbors()) != 0 {
		t.Fatal("счётчики")
	}
	if p := (Packet{Origin: "o", Seq: 3}); p.Key() != (Key{"o", 3}) {
		t.Fatal("Key")
	}
}
