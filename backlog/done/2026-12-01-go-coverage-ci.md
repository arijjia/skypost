---
schema: 1.0.0
id: go-coverage-ci
title: "Покрытие Go от 85% и CI в GitHub Actions"
status: done
priority: P1
size: M
area: infra
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["go", "tests", "ci"]
depends: ["go-api", "go-node-agent"]
---
## Описание

Оценка 4: покрытие от 85%. CI на GitHub Actions: go test -cover, pytest, проверка порога.

## Критерии готовности

- go test ./... -cover суммарно от 85%
- .github/workflows/ci.yml зелёный

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
- 2026-12-01: Покрытие 94% (make cover: PostgreSQL и Kafka в Docker, scripts/cover.sh с порогом 85%). .github/workflows/ci.yml: gofmt, vet, покрытие с сервисами postgres и kafka, pytest, сборка образов. Осталось: запушить и увидеть зелёный прогон.
- 2026-12-01: Запушено в origin/main (cfe97ea), CI-прогон 46578745649.
- 2026-12-01: done — CI зелёный: go (gofmt, vet, покрытие: 93.2% с PostgreSQL и Kafka), vision, docker — прогон 46578745649.
