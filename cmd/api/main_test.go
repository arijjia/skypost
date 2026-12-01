package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	"github.com/arijjia/skypost/internal/testenv"
)

// Смоук-тест: HTTP-сервер поднимается, отдаёт здоровье, тревоги и Swagger.
func TestRun(t *testing.T) {
	addr := testenv.FreeAddr(t)
	t.Setenv("HTTP_ADDR", addr)
	t.Setenv("KAFKA_BROKERS", testenv.Kafka(t))
	t.Setenv("REDIS_ADDR", miniredis.RunT(t).Addr())
	t.Setenv("REGISTRY_ADDR", testenv.FreeAddr(t))
	t.Setenv("FUSION_ADDR", testenv.FreeAddr(t))
	stop := testenv.Run(t, run)
	defer stop()

	get := func(path string) (int, string) {
		deadline := time.Now().Add(10 * time.Second)
		for {
			resp, err := http.Get("http://" + addr + path)
			if err == nil {
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				return resp.StatusCode, string(body)
			}
			if time.Now().After(deadline) {
				t.Fatal(err)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if code, body := get("/healthz"); code != 200 || body != "ok" {
		t.Fatal(code, body)
	}
	if code, body := get("/alerts"); code != 200 || !strings.Contains(body, "items") {
		t.Fatal(code, body)
	}
	if code, _ := get("/openapi.yaml"); code != 200 {
		t.Fatal(code)
	}
	// registry недоступен — 503, а не падение.
	if code, _ := get("/posts"); code != http.StatusServiceUnavailable {
		t.Fatal(code)
	}
}

func TestRunBadAddr(t *testing.T) {
	t.Setenv("HTTP_ADDR", "bad address")
	t.Setenv("KAFKA_BROKERS", "127.0.0.1:1")
	if err := run(t.Context()); err == nil {
		t.Fatal("ждали ошибку адреса")
	}
}
