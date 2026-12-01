---
schema: 1.0.0
id: go-node-agent
title: "Go: node-agent — UDP-mesh, приём наблюдений по gRPC, шлюз в Kafka"
status: done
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
- 2026-12-01: cmd/node-agent: meshnet (UDP, адреса соседей по PEERS, id→адрес из пакетов, 98.6%), agent (ObservationSink.Push, рассылка NodeStatus по сети, шлюз публикует observations/node-status, 95.1%), bus (Kafka через kafka-go + Memory для тестов). Интеграционный тест: 3 агента на loopback доставляют наблюдения до шлюза, шлюз замечает потерю соседа. Осталось: docker compose.
- 2026-12-01: Работает в docker compose: 4 поста + шлюз, радиоканал tc netem (30±10 мс, 5% потерь); при остановке post-1 наблюдения post-4 идут в обход через post-3 → post-2 → шлюз. Смоук-тест: шлюз публикует наблюдение в настоящий Kafka.
- 2026-12-01: done — готово
