package meshnet

import (
	"testing"
	"time"

	"github.com/arijjia/skypost/internal/mesh"
)

func TestEncodeDecode(t *testing.T) {
	cases := []mesh.Packet{
		{Kind: mesh.KindHello, From: "a", Gateway: true},
		{Kind: mesh.KindData, From: "a", Origin: "b", Seq: 7, TTL: 3, Payload: []byte("x")},
	}
	for _, p := range cases {
		data, err := Encode(p)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if got.Kind != p.Kind || got.From != p.From || got.Gateway != p.Gateway || got.Origin != p.Origin ||
			got.Seq != p.Seq || got.TTL != p.TTL || string(got.Payload) != string(p.Payload) {
			t.Fatalf("got %+v, want %+v", got, p)
		}
	}
	if _, err := Encode(mesh.Packet{Kind: 9}); err == nil {
		t.Fatal("ждали ошибку типа")
	}
	if _, err := Decode([]byte{0xff, 0xff}); err == nil {
		t.Fatal("ждали ошибку разбора")
	}
	unknown, _ := Encode(mesh.Packet{Kind: mesh.KindHello, From: "a"})
	unknown[1] = 0 // поле kind = 0
	if _, err := Decode(unknown); err == nil {
		t.Fatal("ждали ошибку неизвестного типа")
	}
	noFrom, _ := Encode(mesh.Packet{Kind: mesh.KindHello})
	if _, err := Decode(noFrom); err == nil {
		t.Fatal("ждали ошибку без отправителя")
	}
}

func TestUDPTransport(t *testing.T) {
	a, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan mesh.Packet, 10)
	go func() { _ = b.Serve(func(p mesh.Packet) { got <- p }) }()
	aGot := make(chan mesh.Packet, 10)
	go func() { _ = a.Serve(func(p mesh.Packet) { aGot <- p }) }()

	if err := a.SetPeers([]string{b.Addr().String(), "bad:addr:x"}); err == nil {
		t.Fatal("ждали ошибку разбора адреса")
	}
	if err := a.Send("b", mesh.Packet{Kind: mesh.KindData, From: "a"}); err == nil {
		t.Fatal("адрес b ещё неизвестен")
	}
	if err := a.Broadcast(mesh.Packet{Kind: mesh.KindHello, From: "a"}); err != nil {
		t.Fatal(err)
	}
	wait := func(ch chan mesh.Packet) mesh.Packet {
		select {
		case p := <-ch:
			return p
		case <-time.After(2 * time.Second):
			t.Fatal("пакет не пришёл")
		}
		return mesh.Packet{}
	}
	if p := wait(got); p.From != "a" || p.Kind != mesh.KindHello {
		t.Fatalf("%+v", p)
	}
	// b узнал адрес a из HELLO и отвечает по идентификатору.
	if err := b.Send("a", mesh.Packet{Kind: mesh.KindData, From: "b", Origin: "b", Seq: 1, TTL: 2}); err != nil {
		t.Fatal(err)
	}
	if p := wait(aGot); p.Origin != "b" {
		t.Fatalf("%+v", p)
	}
	// Мусор не ломает приём.
	if _, err := a.conn.WriteToUDP([]byte{0xff}, b.Addr()); err != nil {
		t.Fatal(err)
	}
	if err := a.write(b.Addr(), mesh.Packet{Kind: 9}); err == nil {
		t.Fatal("ждали ошибку кодирования")
	}
	_ = a.Close()
	_ = b.Close()
	if _, err := Listen("bad addr"); err == nil {
		t.Fatal("ждали ошибку адреса")
	}
	if _, err := Listen("127.0.0.1:1"); err == nil {
		t.Skip("порт 1 открылся — пропускаем проверку")
	}
}
