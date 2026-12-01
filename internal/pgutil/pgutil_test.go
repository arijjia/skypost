package pgutil

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestMigrate(t *testing.T) {
	pool := TestPool(t)
	ctx := context.Background()
	dir := fstest.MapFS{
		"002_b.sql": {Data: []byte("INSERT INTO a VALUES (2);")},
		"001_a.sql": {Data: []byte("CREATE TABLE a (x int); INSERT INTO a VALUES (1);")},
	}
	for range 2 { // второй раз миграции не повторяются
		if err := Migrate(ctx, pool, dir); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM a").Scan(&n); err != nil || n != 2 {
		t.Fatalf("строк %d, err %v", n, err)
	}
	bad := fstest.MapFS{"003_bad.sql": {Data: []byte("SELEC 1")}}
	if err := Migrate(ctx, pool, bad); err == nil || !strings.Contains(err.Error(), "003_bad.sql") {
		t.Fatalf("err = %v", err)
	}
	pool.Close()
	if err := Migrate(ctx, pool, dir); err == nil {
		t.Fatal("ждали ошибку на закрытом пуле")
	}
}

func TestConnectErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := Connect(ctx, "not a url ::", time.Second); err == nil {
		t.Fatal("ждали ошибку разбора адреса")
	}
	start := time.Now()
	if _, err := Connect(ctx, "postgres://u:p@127.0.0.1:1/db?connect_timeout=1", 1500*time.Millisecond); err == nil {
		t.Fatal("ждали ошибку соединения")
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("ожидание дольше таймаута")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Connect(cancelled, "postgres://u:p@127.0.0.1:1/db", time.Minute); err == nil {
		t.Fatal("ждали отмену")
	}
}
