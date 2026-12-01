---
schema: 1.0.0
id: deploy-compose
title: "docker compose: вся система, посты с видео, имитация радиоканала"
status: open
priority: P1
size: L
area: infra
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["docker"]
depends: ["go-api", "go-node-agent", "vision-grpc-sink"]
---
## Описание

Одна команда docker compose up поднимает Kafka, 3 PostgreSQL, Redis, registry, fusion, api, шлюз и 5–6 постов, проигрывающих ролики датасета. Радиоканал имитируется tc netem.

## Критерии готовности

- deploy/docker-compose.yml и Dockerfile всех компонентов
- сценарий: выключение одного поста не прерывает доставку
- инструкция в README

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
