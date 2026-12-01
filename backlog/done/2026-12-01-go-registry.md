---
schema: 1.0.0
id: go-registry
title: "Go: сервис registry — посты и калибровка, PostgreSQL, Redis, gRPC"
status: done
priority: P1
size: L
area: backend
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["go", "service"]
depends: ["proto-contracts"]
---
## Описание

Сервис постов: посты и калибровка камер в PostgreSQL, кэш в Redis с инвалидацией при Upsert, gRPC PostRegistry.

## Критерии готовности

- cmd/registry, миграции
- бизнес-логика покрыта unit-тестами с заглушками хранилища и кэша
- работает в docker compose

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
- 2026-12-01: cmd/registry + internal/registry (логика, 100%), pgstore (миграции embed, интеграционный тест на PostgreSQL через SKYPOST_TEST_PG, 94.6%), postcache (Redis post:{id}, TTL 5 мин, miniredis в тестах). Осталось: проверить в docker compose.
- 2026-12-01: Работает в docker compose: посты из deploy/posts.json, кэш Redis; смоук-тест бинарника на настоящем PostgreSQL.
- 2026-12-01: done — готово
