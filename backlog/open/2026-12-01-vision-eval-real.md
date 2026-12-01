---
schema: 1.0.0
id: vision-eval-real
title: "Модуль зрения: метрики на реальных видео по разметке"
status: open
priority: P1
size: M
area: vision
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["cv", "metrics"]
depends: ["vision-dataset-labels", "vision-sky-mask"]
---
## Описание

Качество конвейера на видимых роликах по разметке: доля кадров, где цель сопровождается, ложные треки на ролик, разрывы трека, качество меток drone/bird.

## Критерии готовности

- скрипт печатает метрики по классам роликов
- результаты в docs/ (таблица) и README (кратко)

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
