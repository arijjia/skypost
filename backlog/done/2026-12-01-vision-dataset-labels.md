---
schema: 1.0.0
id: vision-dataset-labels
title: "Модуль зрения: выгрузить разметку Halmstad из .mat в CSV"
status: done
priority: P1
size: M
area: vision
repo: skypost
created: 2026-12-01
updated: 2026-12-01
tags: ["cv", "data"]
depends: ["baseline-commit"]
---
## Описание

Разметка датасета Halmstad сохранена объектом MATLAB groundTruth (MCOS), scipy его не читает. Варианты: питоновский разбор MCOS, готовая сконвертированная копия, однократная выгрузка через MATLAB.

## Критерии готовности

- скрипт выгружает для каждого ролика CSV: кадр, класс, x, y, w, h
- выгрузка проверена визуально на 2–3 роликах
- если автоматически не выходит — карточка помечается blocked-owner с понятной просьбой

## Журнал

- 2026-12-01: создано (`gitctl backlog new`).
- 2026-12-01: done — halmstad.py: groundTruth через mat-io → CSV frame,label,x,y,w,h (координаты с нуля); 285 роликов выгружены, рамки проверены на V_DRONE_001, V_BIRD_002, V_HELICOPTER_010; тесты разбора.
