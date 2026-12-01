package api

import (
	"slices"
	"sync"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

// Alerts — последние тревоги в памяти (кольцевой буфер).
type Alerts struct {
	mu    sync.Mutex
	limit int
	items []*pb.Alert
}

// NewAlerts создаёт буфер на limit тревог.
func NewAlerts(limit int) *Alerts { return &Alerts{limit: limit} }

// Add добавляет тревогу; повтор с тем же id заменяет прежнюю.
func (a *Alerts) Add(alert *pb.Alert) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.items = slices.DeleteFunc(a.items, func(x *pb.Alert) bool { return x.GetId() == alert.GetId() })
	a.items = append(a.items, alert)
	if len(a.items) > a.limit {
		a.items = a.items[len(a.items)-a.limit:]
	}
}

// List — тревоги, новые первыми.
func (a *Alerts) List() []*pb.Alert {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := slices.Clone(a.items)
	slices.Reverse(out)
	return out
}

// Mesh — последнее состояние каждого узла сети.
type Mesh struct {
	mu    sync.Mutex
	nodes map[string]*pb.NodeStatus
}

// NewMesh создаёт пустое состояние.
func NewMesh() *Mesh { return &Mesh{nodes: map[string]*pb.NodeStatus{}} }

// Update запоминает состояние узла, если оно новее известного.
func (m *Mesh) Update(s *pb.NodeStatus) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.nodes[s.GetPostId()]; ok && old.GetTimeUnixMs() > s.GetTimeUnixMs() {
		return
	}
	m.nodes[s.GetPostId()] = s
}

// List — состояния узлов по возрастанию id.
func (m *Mesh) List() []*pb.NodeStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*pb.NodeStatus, 0, len(m.nodes))
	for _, s := range m.nodes {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b *pb.NodeStatus) int {
		switch {
		case a.GetPostId() < b.GetPostId():
			return -1
		case a.GetPostId() > b.GetPostId():
			return 1
		}
		return 0
	})
	return out
}
