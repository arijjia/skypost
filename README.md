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
| Модуль зрения на настоящих видео | маска неба и метрики по разметке датасета готовы |
| Нейросетевой детектор для сравнения с классикой | не начато |
| Агент mesh-узла (Go) | работает: UDP-mesh, затопление с TTL, обход потерянного узла |
| Микросервисы (Go) | registry, fusion, api — работают в docker compose |

## Бэкенд на Go

Подробная архитектура и соответствие требованиям курса — в [docs/coursework.md](docs/coursework.md#часть-1-проект-на-go).

| Компонент | Каталог | Что делает |
|---|---|---|
| `node-agent` | `cmd/node-agent`, `internal/mesh`, `internal/meshnet`, `internal/agent` | узел mesh-сети: принимает наблюдения модуля зрения по gRPC, пересылает их соседям по UDP; шлюз публикует в Kafka |
| `registry` | `cmd/registry`, `internal/registry` | реестр постов и калибровки камер: PostgreSQL, кэш в Redis, gRPC `PostRegistry` |
| `fusion` | `cmd/fusion`, `internal/fusion`, `internal/geo`, `internal/shard` | связывает лучи разных постов, триангулирует цель, ведёт треки, поднимает тревоги; два шарда PostgreSQL, gRPC `TrackQuery` |
| `api` | `cmd/api`, `internal/api` | REST, Swagger UI, админка с картой; тревоги и состояние сети — из Kafka |

| Требование курса | Чем закрыто |
|---|---|
| Go, ≥ 2 микросервиса | `registry`, `fusion`, `api` + агент узла `node-agent` |
| gRPC между сервисами | `fusion → registry` (`PostRegistry`), `api → fusion` (`TrackQuery`), `api → registry`, `vision → node-agent` (`ObservationSink`, клиентский поток) |
| Kafka, асинхронно | `observations` (шлюз → fusion), `alerts` (fusion → api), `node-status` (шлюз → api) |
| PostgreSQL | база `registry` и два шарда `fusion` |
| Redis | кэш постов `post:{id}` (сброс при изменении), снимок активных целей `tracks:active` |
| Docker | `deploy/docker-compose.yml` — 17 контейнеров одной командой |
| REST + Swagger / админка | `http://localhost:8080/swagger`, админка `http://localhost:8080` |
| Покрытие ≥ 85% | 94% суммарно (`make cover`), бизнес-логика — `mesh` 99%, `geo` 98%, `fusion` 98%, `shard` 100%, `registry` 100%, `api` 99% |
| Шардирование БД | `observations` — шард по `hash(post_id)`, `tracks` и `track_points` — по `hash(track_id)`; список активных целей собирается со всех шардов параллельно (`internal/shard`) |

### Запуск

```sh
docker compose -f deploy/docker-compose.yml up --build
```

Через полминуты:

- админка — http://localhost:8080 (карта постов, радиосвязей и целей, тревоги, узлы сети);
- Swagger UI — http://localhost:8080/swagger;
- REST: `curl localhost:8080/tracks`, `curl localhost:8080/alerts`, `curl localhost:8080/mesh`.

Четыре поста проигрывают общий синтетический сценарий (`vision/src/skypost_vision/world.py`): каждый видит дрон и птицу своей камерой, модуль зрения находит их в кадре и отправляет направления агенту узла. Сценарий повторяется каждую минуту: 40 секунд пролёта дрона через охраняемую зону «Склад», затем 20 секунд тишины.

### Сценарий демонстрации

1. Открыть админку: четыре поста, пунктир — радиосвязи, на карте появляются дрон (~120 м) и птица (~60 м).
2. Тревоги: «новая цель», «дрон в зоне „Склад“», через 5 секунд после пролёта — «цель потеряна».
3. Swagger: `GET /tracks` (заголовок `X-Source: redis` — снимок из кэша), `GET /tracks?source=shards` — то же со шардов, `GET /tracks/{id}` — история из одного шарда.
4. Отказ узла: `docker compose -f deploy/docker-compose.yml stop vision-1 post-1` (модуль зрения живёт в сетевом пространстве своего агента, поэтому останавливаются вместе). Через 3 секунды соседи забывают post-1, наблюдения post-4 идут к шлюзу в обход (post-4 → post-3 → post-2 → шлюз) — цели не пропадают, в `GET /mesh` и админке видно перестроение. Вернуть: `start post-1 vision-1`.
5. Калибровка: `PUT /posts/post-2` с другим `azimuthDeg` — registry сбрасывает кэш Redis, fusion перечитывает пост.
6. Шарды: `docker compose -f deploy/docker-compose.yml exec pg-shard0 psql -U postgres fusion -c "select count(*) from observations"` и то же для `pg-shard1`.

### Тесты

```sh
make cover        # поднимает PostgreSQL и Kafka в Docker, все тесты, покрытие 94% (порог 85%)
go test ./...     # только unit-тесты, без баз: интеграционные пропускаются (покрытие ~74%)
```

Интеграционные тесты — хранилища на настоящем PostgreSQL (в том числе раскладка по шардам), публикация и чтение Kafka, запуск каждого бинарника целиком с проверкой по gRPC/HTTP. `make cover` поднимает для них `deploy/docker-compose.test.yml`; вручную то же самое:

```sh
docker run -d --name skypost-test-pg -e POSTGRES_PASSWORD=postgres -p 127.0.0.1:55432:5432 postgres:17-alpine
docker run -d --name skypost-test-kafka -p 127.0.0.1:59092:59092 \
  -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
  -e KAFKA_LISTENERS=PLAINTEXT://:59092,CONTROLLER://:9093 \
  -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://localhost:59092 \
  -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
  -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
  -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@localhost:9093 \
  -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 apache/kafka:3.9.0
SKYPOST_TEST_PG=postgres://postgres:postgres@127.0.0.1:55432/postgres \
SKYPOST_TEST_KAFKA=localhost:59092 ./scripts/cover.sh
```

CI (`.github/workflows/ci.yml`) поднимает PostgreSQL и Kafka сервисными контейнерами и проверяет порог покрытия.

Контракты gRPC — `proto/skypost/v1`, код генерируется `make proto` (Go — в `gen/`, Python — в `vision/src/skypost`).

## Модуль зрения

Конвейер обработки кадра:

| Этап | Файл | Метод |
|---|---|---|
| Компенсация дрожания камеры | `stabilize.py` | углы Ши — Томаси, оптический поток Лукаса — Канаде, RANSAC |
| Выделение движущихся объектов | `detect.py` | сглаживание по Гауссу, трёхкадровая разность, порог по СКО, морфология, связные области |
| Маска неба | `sky.py` | порог Оцу по синему каналу, тонкие ветки через локальный фон, связные области у нижнего края кадра |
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

На роликах [Drone Detection Dataset](https://zenodo.org/records/5500576) (видимый диапазон, 640×512) маска неба убирает ложные треки на качающихся ветках, не обрывая треки дронов:

| Ролик | Треков без маски | Треков с маской | Самый длинный трек, кадров |
|---|---|---|---|
| V_DRONE_001 | 1 | 1 | 288 из 301 |
| V_DRONE_046 | 2 | 1 | 299 из 312 |
| V_BIRD_001 | 7 | 3 | 59 |
| V_BIRD_002 | 178 | 32 | 89 |

Это подсчёт треков, а не точность. Разметка датасета (объект MATLAB `groundTruth`) выгружается в CSV `frame,label,x,y,w,h` модулем `halmstad.py`:

```sh
uv run --group data python -m skypost_vision.halmstad data/halmstad/video_v data/halmstad/labels
```

По разметке всех 285 роликов (`evaluate_real.py`, подробно — в [docs/coursework.md](docs/coursework.md#оценка-на-реальных-видео)):

| Класс | Покрытие | Ложных треков на ролик | Цель названа дроном |
|---|---|---|---|
| drone | 87% | 0.5 | 74% |
| bird | 59% | 12.9 | 55% |
| airplane | 48% | 8.5 | 45% |
| helicopter | 77% | 16.9 | 13% |

Покрытие — доля размеченных кадров, на которых цель сопровождалась.

Известные ограничения:

- зависший дрон не даёт межкадровой разности — трек какое-то время держится на предсказаниях Калмана, потом теряется;
- признак «птица машет крыльями» на далёких птицах в несколько пикселей не работает — их часто называет дронами;
- самые тонкие кончики веток маска неба не ловит;
- наблюдения выдаются с задержкой 5 кадров.
