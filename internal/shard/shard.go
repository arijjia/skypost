// Package shard — маршрутизация данных по нескольким базам на уровне
// приложения, без привязки к драйверу.
//
// Шард выбирается по ключу: FNV-1a(ключ) mod N. Хэш стабилен между
// запусками и процессами, поэтому один и тот же post_id или track_id всегда
// попадает в одну базу. Запросы «по всем шардам» выполняются параллельно, а
// результаты сливаются.
package shard

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"sync"
)

// Index возвращает номер шарда для ключа при n шардах.
func Index(key string, n int) int {
	if n <= 0 {
		panic("shard: число шардов должно быть положительным")
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(key)) // запись в хэш не возвращает ошибок
	return int(h.Sum32() % uint32(n))
}

// Router хранит соединения (или любые другие ресурсы) шардов.
type Router[T any] struct {
	shards []T
}

// New создаёт маршрутизатор; порядок шардов задаёт их номера.
func New[T any](shards ...T) (*Router[T], error) {
	if len(shards) == 0 {
		return nil, errors.New("shard: нужен хотя бы один шард")
	}
	return &Router[T]{shards: shards}, nil
}

// Len — число шардов.
func (r *Router[T]) Len() int { return len(r.shards) }

// For возвращает шард для ключа и его номер.
func (r *Router[T]) For(key string) (T, int) {
	i := Index(key, len(r.shards))
	return r.shards[i], i
}

// At возвращает шард по номеру.
func (r *Router[T]) At(i int) T { return r.shards[i] }

// All возвращает все шарды по порядку.
func (r *Router[T]) All() []T { return append([]T(nil), r.shards...) }

// Each выполняет fn на всех шардах параллельно и ждёт завершения. Ошибки
// всех шардов объединяются; номер шарда добавляется к тексту ошибки.
func (r *Router[T]) Each(ctx context.Context, fn func(ctx context.Context, i int, s T) error) error {
	errs := make([]error, len(r.shards))
	var wg sync.WaitGroup
	for i, s := range r.shards {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(ctx, i, s); err != nil {
				errs[i] = fmt.Errorf("шард %d: %w", i, err)
			}
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

// Gather выполняет запрос на всех шардах параллельно и сливает результаты в
// порядке номеров шардов. При ошибке хотя бы одного шарда результат пуст.
func Gather[T, R any](ctx context.Context, r *Router[T], query func(ctx context.Context, s T) ([]R, error)) ([]R, error) {
	parts := make([][]R, r.Len())
	err := r.Each(ctx, func(ctx context.Context, i int, s T) error {
		rows, err := query(ctx, s)
		parts[i] = rows
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []R
	for _, p := range parts {
		out = append(out, p...)
	}
	return out, nil
}
