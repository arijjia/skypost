---
schema: 1.0.0
id: go-registry
title: "Go: сервис registry — посты и калибровка, PostgreSQL, Redis, gRPC"
status: open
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
