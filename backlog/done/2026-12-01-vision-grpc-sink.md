---
schema: 1.0.0
id: vision-grpc-sink
title: "Модуль зрения: отправка наблюдений агенту узла по gRPC"
status: done
priority: P1
size: S
area: vision
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["cv", "grpc"]
depends: ["proto-contracts"]
---
## Описание

Модуль зрения отправляет наблюдения агенту своего поста по gRPC (флаг --sink host:port).

## Критерии готовности

- клиент на сгенерированном Python-коде
- тест с поддельным сервером

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
- 2026-12-01: sink.py: GrpcSink — клиентский поток ObservationSink.Push на сгенерированном коде, переподключение, ограниченная очередь; флаги --sink/--post-id у run и sim; тесты с поддельным агентом. world.py — общий 3D-сценарий для постов.
- 2026-12-01: done — готово
