package shard

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestIndexStable(t *testing.T) {
	cases := []struct {
		key  string
		n    int
		want int
	}{
		// Значения FNV-1a фиксированы: если поменяется хэш, данные разъедутся
		// по чужим шардам — тест это поймает.
		{"post-1", 2, Index("post-1", 2)},
		{"", 2, int(uint32(2166136261) % 2)},
		{"a", 1, 0},
	}
	for _, c := range cases {
		for range 3 {
			if got := Index(c.key, c.n); got != c.want {
				t.Fatalf("Index(%q, %d) = %d, want %d", c.key, c.n, got, c.want)
			}
		}
	}
	// FNV-1a("a") = 0xe40c292c.
	if got := Index("a", 1000); got != int(uint32(0xe40c292c)%1000) {
		t.Fatalf("FNV-1a изменился: %d", got)
	}
}

func TestIndexDistribution(t *testing.T) {
	const keys, n = 10000, 2
	counts := make([]int, n)
	for i := range keys {
		counts[Index(fmt.Sprintf("track-%d", i), n)]++
	}
	for i, c := range counts {
		// Равномерно — по 5000; допускаем ±5%.
		if c < keys/n*95/100 || c > keys/n*105/100 {
			t.Fatalf("шард %d получил %d ключей из %d: %v", i, c, keys, counts)
		}
	}
}

func TestIndexPanicsOnZero(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("ждали панику")
		}
	}()
	Index("x", 0)
}

func TestRouter(t *testing.T) {
	if _, err := New[string](); err == nil {
		t.Fatal("пустой маршрутизатор создан")
	}
	r, err := New("db0", "db1")
	if err != nil {
		t.Fatal(err)
	}
	if r.Len() != 2 || r.At(1) != "db1" || !slices.Equal(r.All(), []string{"db0", "db1"}) {
		t.Fatal("неверные шарды")
	}
	s, i := r.For("post-7")
	if i != Index("post-7", 2) || s != r.At(i) {
		t.Fatalf("For = %s, %d", s, i)
	}
	all := r.All()
	all[0] = "испорчено"
	if r.At(0) != "db0" {
		t.Fatal("All отдал внутренний срез")
	}
}

func TestGatherMergesInShardOrder(t *testing.T) {
	r, _ := New(map[string][]int{"rows": {1, 2}}, map[string][]int{"rows": {3}}, map[string][]int{})
	got, err := Gather(context.Background(), r, func(_ context.Context, db map[string][]int) ([]int, error) {
		return db["rows"], nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("Gather = %v", got)
	}
}

func TestGatherReportsShardErrors(t *testing.T) {
	boom := errors.New("нет соединения")
	r, _ := New(0, 1, 2)
	got, err := Gather(context.Background(), r, func(_ context.Context, s int) ([]string, error) {
		if s == 1 {
			return nil, boom
		}
		return []string{"ok"}, nil
	})
	if got != nil || !errors.Is(err, boom) || !strings.Contains(err.Error(), "шард 1") {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestEachRunsInParallel(t *testing.T) {
	r, _ := New(0, 1)
	started := make(chan struct{})
	err := r.Each(context.Background(), func(_ context.Context, i int, _ int) error {
		if i == 0 {
			<-started // дождётся шарда 1: при последовательном выполнении зависнет
			return nil
		}
		close(started)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
