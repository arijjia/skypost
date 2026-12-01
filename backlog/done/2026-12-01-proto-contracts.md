---
schema: 1.0.0
id: proto-contracts
title: "Контракты gRPC: Observation, ObservationSink, PostRegistry, TrackQuery"
status: done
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
- 2026-12-01: proto/skypost/v1: observation (Observation, ObservationSink.Push — клиентский поток), mesh (MeshPacket, MeshPayload, NodeStatus), registry (Post, Camera, PostRegistry), tracks (Track, TrackQuery, Alert). make proto: protoc из grpcio-tools, плагины Go в bin/ — системный protoc не нужен. Код в gen/ (Go) и vision/src/skypost (Python) коммитится.
- 2026-12-01: done — контракты и make proto готовы
