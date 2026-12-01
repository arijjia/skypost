---
schema: 1.0.0
id: go-shard-router
title: "Go: пакет shard — маршрутизация по двум шардам PostgreSQL"
status: done
priority: P1
size: M
area: backend
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["go", "postgres", "sharding"]
depends: []
---
## Описание

Маршрутизация по двум PostgreSQL: выбор шарда по ключу (FNV-хэш mod N), выполнение запроса на всех шардах параллельно со слиянием.

## Критерии готовности

- пакет internal/shard, не зависящий от драйвера
- тесты на распределение ключей и слияние
- покрытие от 90%

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
- 2026-12-01: done — internal/shard: FNV-1a mod N, Router[T] без привязки к драйверу, Each/Gather параллельно со слиянием по порядку шардов; распределение 10…
