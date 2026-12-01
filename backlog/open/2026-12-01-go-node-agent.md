---
schema: 1.0.0
id: go-node-agent
title: "Go: node-agent — UDP-mesh, приём наблюдений по gRPC, шлюз в Kafka"
status: open
priority: P1
size: L
area: backend
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["go", "mesh", "kafka"]
depends: ["proto-contracts", "go-mesh-core"]
---
## Описание

Бинарник узла: UDP-транспорт для internal/mesh, gRPC-сервер ObservationSink для модуля зрения, режим шлюза с публикацией в Kafka observations и node-status.

## Критерии готовности

- cmd/node-agent
- интеграционный тест: 3 агента на loopback доставляют наблюдение до шлюза
- работает в docker compose

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
