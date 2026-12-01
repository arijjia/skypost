---
schema: 1.0.0
id: go-coverage-ci
title: "Покрытие Go от 85% и CI в GitHub Actions"
status: open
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
