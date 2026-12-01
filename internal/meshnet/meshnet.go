// Package meshnet — UDP-транспорт для пакета mesh.
//
// «Зона радиовидимости» узла задаётся списком адресов соседей (PEERS):
// HELLO уходит на все эти адреса. Соответствие «идентификатор узла →
// адрес» узнаётся из пришедших пакетов, поэтому соседу не нужно заранее
// знать идентификаторы.
package meshnet

import (
	"errors"
	"fmt"
	"net"
	"sync"

	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/mesh"
)

// MaxPacket — наибольший размер датаграммы; наблюдение занимает ~100 байт.
const MaxPacket = 64 * 1024

// Encode переводит пакет в байты для отправки.
func Encode(p mesh.Packet) ([]byte, error) {
	m := &pb.MeshPacket{
		From:    p.From,
		Gateway: p.Gateway,
		Origin:  p.Origin,
		Seq:     p.Seq,
		Ttl:     uint32(max(p.TTL, 0)),
		Payload: p.Payload,
	}
	switch p.Kind {
	case mesh.KindHello:
		m.Kind = pb.MeshPacket_KIND_HELLO
	case mesh.KindData:
		m.Kind = pb.MeshPacket_KIND_DATA
	default:
		return nil, fmt.Errorf("неизвестный тип пакета %d", p.Kind)
	}
	return proto.Marshal(m)
}

// Decode разбирает принятые байты.
func Decode(data []byte) (mesh.Packet, error) {
	var m pb.MeshPacket
	if err := proto.Unmarshal(data, &m); err != nil {
		return mesh.Packet{}, err
	}
	p := mesh.Packet{
		From:    m.GetFrom(),
		Gateway: m.GetGateway(),
		Origin:  m.GetOrigin(),
		Seq:     m.GetSeq(),
		TTL:     int(m.GetTtl()),
		Payload: m.GetPayload(),
	}
	switch m.GetKind() {
	case pb.MeshPacket_KIND_HELLO:
		p.Kind = mesh.KindHello
	case pb.MeshPacket_KIND_DATA:
		p.Kind = mesh.KindData
	default:
		return mesh.Packet{}, fmt.Errorf("неизвестный тип пакета %v", m.GetKind())
	}
	if p.From == "" {
		return mesh.Packet{}, errors.New("пакет без отправителя")
	}
	return p, nil
}

// Transport — UDP-сокет узла.
type Transport struct {
	conn  *net.UDPConn
	peers []*net.UDPAddr

	mu    sync.RWMutex
	addrs map[string]*net.UDPAddr // id соседа → адрес, откуда он писал
}

// Listen открывает сокет на addr; peers — адреса соседей host:port.
// Имена соседей разрешаются при каждой рассылке HELLO, поэтому сосед,
// поднявшийся позже, всё равно будет найден.
func Listen(addr string) (*Transport, error) {
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, err
	}
	return &Transport{conn: conn, addrs: map[string]*net.UDPAddr{}}, nil
}

// Addr — локальный адрес сокета.
func (t *Transport) Addr() *net.UDPAddr { return t.conn.LocalAddr().(*net.UDPAddr) }

// SetPeers задаёт адреса соседей, разрешая имена.
func (t *Transport) SetPeers(peers []string) error {
	var out []*net.UDPAddr
	var errs []error
	for _, p := range peers {
		a, err := net.ResolveUDPAddr("udp", p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, a)
	}
	t.mu.Lock()
	t.peers = out
	t.mu.Unlock()
	return errors.Join(errs...)
}

// Send отправляет пакет соседу по его идентификатору.
func (t *Transport) Send(to string, p mesh.Packet) error {
	t.mu.RLock()
	addr, ok := t.addrs[to]
	t.mu.RUnlock()
	if !ok {
		return fmt.Errorf("адрес узла %s неизвестен", to)
	}
	return t.write(addr, p)
}

// Broadcast отправляет пакет на адреса всех соседей.
func (t *Transport) Broadcast(p mesh.Packet) error {
	t.mu.RLock()
	peers := t.peers
	t.mu.RUnlock()
	var errs []error
	for _, a := range peers {
		errs = append(errs, t.write(a, p))
	}
	return errors.Join(errs...)
}

func (t *Transport) write(addr *net.UDPAddr, p mesh.Packet) error {
	data, err := Encode(p)
	if err != nil {
		return err
	}
	_, err = t.conn.WriteToUDP(data, addr)
	return err
}

// Serve читает пакеты и передаёт их handle, пока сокет не закрыт.
// Испорченные датаграммы пропускаются.
func (t *Transport) Serve(handle func(mesh.Packet)) error {
	buf := make([]byte, MaxPacket)
	for {
		n, from, err := t.conn.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		p, err := Decode(buf[:n])
		if err != nil {
			continue
		}
		t.mu.Lock()
		t.addrs[p.From] = from
		t.mu.Unlock()
		handle(p)
	}
}

// Close закрывает сокет; Serve завершается.
func (t *Transport) Close() error { return t.conn.Close() }
