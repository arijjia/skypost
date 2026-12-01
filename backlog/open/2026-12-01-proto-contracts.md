---
schema: 1.0.0
id: proto-contracts
title: "Контракты gRPC: Observation, ObservationSink, PostRegistry, TrackQuery"
status: open
priority: P1
size: M
area: backend
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["go", "grpc"]
depends: ["baseline-commit"]
---
## Описание

Каталог proto/ с контрактами из docs/coursework.md и генерация кода для Go и Python.

## Критерии готовности

- proto/skypost/v1/*.proto: Observation, ObservationSink.Push (клиентский поток), PostRegistry, TrackQuery
- make proto генерирует Go и Python код
- сгенерированный Go компилируется

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
