package pgutil

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var schemaSeq atomic.Int64

// TestPool — пул для интеграционных тестов: адрес базы берётся из
// SKYPOST_TEST_PG (например, postgres://postgres:postgres@localhost:55432/postgres).
// Без переменной тест пропускается. Каждый тест получает свою схему,
// чтобы тесты не мешали друг другу.
func TestPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("SKYPOST_TEST_PG")
	if url == "" {
		t.Skip("SKYPOST_TEST_PG не задан: интеграционный тест пропущен")
	}
	ctx := context.Background()
	admin, err := Connect(ctx, url, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("t_%d_%d", time.Now().UnixNano(), schemaSeq.Add(1))
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	admin.Close()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		pool.Close()
	})
	return pool
}

// TestURL создаёт отдельную схему в тестовой базе и возвращает адрес, в
// котором она выбрана схемой по умолчанию: для тестов бинарников, которые
// сами открывают соединение по DATABASE_URL.
func TestURL(t testing.TB) string {
	t.Helper()
	url := os.Getenv("SKYPOST_TEST_PG")
	if url == "" {
		t.Skip("SKYPOST_TEST_PG не задан: интеграционный тест пропущен")
	}
	ctx := context.Background()
	admin, err := Connect(ctx, url, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("t_%d_%d", time.Now().UnixNano(), schemaSeq.Add(1))
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c, err := Connect(context.Background(), url, 10*time.Second); err == nil {
			_, _ = c.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
			c.Close()
		}
	})
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	return url + sep + "search_path=" + schema
}
