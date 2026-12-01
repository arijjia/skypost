# skypost

Mesh-сеть автономных оптических постов для пассивного обнаружения и сопровождения БПЛА.

Камеры на постах смотрят в небо. Модуль зрения находит цель в кадре, ведёт её и вычисляет направление на неё. Посты передают наблюдения друг другу по mesh-сети до узла-шлюза, а бэкенд собирает наблюдения со всех постов, определяет положение цели по двум и более постам и рассылает оповещения.

Оптика выбрана потому, что дроны на оптоволокне и автономные аппараты не излучают радиосигнал: радиодетекторы их не видят, а у акустических датчиков малая дальность по небольшим аппаратам.

Состав:

- **Модуль зрения** `vision/` — Python, OpenCV.
- **Агент mesh-узла и микросервисы** — Go, gRPC, Kafka, PostgreSQL с шардированием, Redis, Docker.

## Схема

```mermaid
%%{init: {'theme': 'dark'}}%%
flowchart LR
    subgraph posts["Оптические посты"]
        direction TB
        subgraph p1["Пост 1"]
            direction LR
            cam1(["📷 Камера"]) --> cv1["Модуль зрения<br/><i>Python · OpenCV</i>"] --> a1["Агент узла<br/><i>Go</i>"]
        end
        subgraph p2["Пост 2"]
            direction LR
            cam2(["📷 Камера"]) --> cv2["Модуль зрения<br/><i>Python · OpenCV</i>"] --> a2["Агент узла<br/><i>Go</i>"]
        end
        subgraph p3["Пост N"]
            direction LR
            cam3(["📷 Камера"]) --> cv3["Модуль зрения<br/><i>Python · OpenCV</i>"] --> a3["Агент узла<br/><i>Go</i>"]
        end
    end

    a1 <-. mesh .-> a2
    a2 <-. mesh .-> a3
    a1 <-. mesh .-> gw
    a3 <-. mesh .-> gw

    gw{{"Узел-шлюз"}}

    subgraph backend["Бэкенд · Docker"]
        direction TB
        kafka1[["Kafka · наблюдения"]]
        track["Сервис сопровождения<br/><i>треки · триангуляция</i>"]
        reg["Сервис постов<br/><i>реестр · калибровка</i>"]
        pg[("PostgreSQL<br/>2 шарда")]
        redis[("Redis<br/>кэш")]
        kafka2[["Kafka · тревоги"]]
        api["Оповещения и REST-шлюз"]

        kafka1 --> track
        track <-- gRPC --> reg
        track --> pg
        reg --> redis
        track --> kafka2 --> api
        api <-- gRPC --> track
    end

    gw --> kafka1
    api --> ui(["Swagger · админка"])

    classDef cam fill:#2a2d33,stroke:#8b929c,color:#e6e8eb
    classDef post fill:#16283f,stroke:#4f8fdc,color:#d6e6fa
    classDef bus fill:#3a2a10,stroke:#e0a040,color:#fbe3b8
    classDef store fill:#14301c,stroke:#4fb46a,color:#cdeed6
    classDef svc fill:#2a1d40,stroke:#9b6fdc,color:#e6dafa
    class cam1,cam2,cam3,ui cam
    class cv1,cv2,cv3,a1,a2,a3,gw post
    class kafka1,kafka2 bus
    class pg,redis store
    class track,reg,api svc
    style posts fill:#0f1620,stroke:#35557d,color:#a9c3e3
    style backend fill:#150f1f,stroke:#5b4683,color:#cdbbe8
    style p1 fill:#121c29,stroke:#2b4466,color:#a9c3e3
    style p2 fill:#121c29,stroke:#2b4466,color:#a9c3e3
    style p3 fill:#121c29,stroke:#2b4466,color:#a9c3e3
```

Пунктир — радиосвязь между постами: каждый узел пересылает наблюдения соседям, пока они не дойдут до шлюза, и при потере узла маршрут перестраивается. Сплошные линии — сеть внутри бэкенда.

## Состояние

| Часть | Статус |
|---|---|
| Модуль зрения, классические методы | работает на синтетической сцене |
| Модуль зрения на настоящих видео | не начато |
| Нейросетевой детектор для сравнения с классикой | не начато |
| Агент mesh-узла (Go) | не начато |
| Микросервисы (Go) | не начато |

## Модуль зрения

Конвейер обработки кадра:

| Этап | Файл | Метод |
|---|---|---|
| Компенсация дрожания камеры | `stabilize.py` | углы Ши — Томаси, оптический поток Лукаса — Канаде, RANSAC |
| Выделение движущихся объектов | `detect.py` | сглаживание по Гауссу, трёхкадровая разность, порог по СКО, морфология, связные области |
| Сопровождение | `track.py` | фильтр Калмана (модель постоянной скорости), жадное связывание в стробе |
| Дрон или птица | `track.py` | изменчивость формы силуэта вдоль трека |
| Направление на цель | `geometry.py` | модель камеры-обскуры, поворот в систему «восток — север — верх» |

Запуск:

```sh
cd vision
uv sync
uv run pytest --cov=skypost_vision          # тесты
uv run python tests/evaluate.py              # метрики на синтетической сцене
uv run python -m skypost_vision synth out/synth.mp4
uv run python -m skypost_vision run out/synth.mp4 --video out/annotated.mp4 --events out/events.jsonl
```

На синтетической сцене (200 кадров, дрон, птица, облака, дрожание камеры) дрон и птица сопровождаются на 187 кадрах из 190, каждый одним треком, ложных наблюдений нет. Это проверка алгоритмов, а не оценка качества: настоящие видео сложнее.

Известные ограничения:

- зависший дрон не даёт межкадровой разности — трек какое-то время держится на предсказаниях Калмана, потом теряется;
- признак «птица машет крыльями» проверен только на синтетике;
- наблюдения выдаются с задержкой 5 кадров.
