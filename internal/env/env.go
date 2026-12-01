// Package env — чтение настроек сервисов из переменных окружения.
package env

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// String — значение переменной или def, если она не задана.
func String(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// List — значения через запятую без пустых.
func List(key, def string) []string {
	var out []string
	for _, part := range strings.Split(String(key, def), ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Bool — true для 1, true, yes.
func Bool(key string, def bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// Duration — длительность в формате time.ParseDuration; при ошибке — def.
func Duration(key string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(String(key, "")); err == nil {
		return d
	}
	return def
}

// Float — число с плавающей точкой; при ошибке — def.
func Float(key string, def float64) float64 {
	if f, err := strconv.ParseFloat(String(key, ""), 64); err == nil {
		return f
	}
	return def
}
