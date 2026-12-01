---
schema: 1.0.0
id: baseline-commit
title: "Зафиксировать текущее состояние: модуль зрения, README, docs"
status: done
priority: P1
size: S
area: meta
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["git"]
depends: []
---
## Описание

Первый коммит с модулем зрения (классический конвейер, тесты, синтетика), README со схемой, docs/coursework.md и бэклогом. Видео датасета в git не попадают.

## Критерии готовности

- в origin/main есть vision/, docs/, backlog/, README.md
- vision/data/ и vision/out/ в .gitignore
- uv run pytest в vision/ зелёный

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
