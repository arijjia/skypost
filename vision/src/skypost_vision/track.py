"""Сопровождение целей: фильтр Калмана и связывание обнаружений с треками.

Трек — это одна цель, прослеженная во времени. Состояние трека — вектор
[x, y, vx, vy]: положение в пикселях и скорость в пикселях за кадр.
Модель движения — «постоянная скорость»: за один кадр x += vx, y += vy.

На каждом кадре:
1. predict — предсказываем, где цель должна быть сейчас;
2. связываем предсказания с пятнами детектора (ближайшее в пределах строба);
3. update — исправляем состояние по измерению. Если пятна нет, трек
   какое-то время живёт на одних предсказаниях (цель зависла или скрылась).
"""

from dataclasses import dataclass, field

import numpy as np

from skypost_vision.detect import Blob

# Матрица перехода: x' = x + vx, y' = y + vy, скорости не меняются.
TRANSITION = np.array(
    [
        [1.0, 0.0, 1.0, 0.0],
        [0.0, 1.0, 0.0, 1.0],
        [0.0, 0.0, 1.0, 0.0],
        [0.0, 0.0, 0.0, 1.0],
    ]
)
# Матрица измерения: детектор видит только положение, скорость не видит.
MEASUREMENT = np.array([[1.0, 0.0, 0.0, 0.0], [0.0, 1.0, 0.0, 0.0]])

LABEL_UNKNOWN = "unknown"
LABEL_DRONE = "drone"
LABEL_BIRD = "bird"


@dataclass(frozen=True)
class TrackerParams:
    """Настройки сопровождения."""

    gate: float = 40.0  # строб: дальше этого расстояния (пикс.) пятно не наше
    confirm_hits: int = 4  # столько обнаружений нужно, чтобы поверить в трек
    max_misses: int = 12  # столько кадров подряд без обнаружения — трек удаляем
    process_noise: float = 0.5  # насколько цель может отклониться от модели
    measurement_noise: float = 4.0  # дисперсия ошибки детектора, пикс.^2
    classify_hits: int = 15  # с какого числа обнаружений определяем тип цели
    flapping_threshold: float = 0.3  # порог изменчивости формы: выше — птица


@dataclass
class Track:
    """Одна сопровождаемая цель."""

    track_id: int
    state: np.ndarray  # [x, y, vx, vy]
    covariance: np.ndarray  # 4x4, неопределённость состояния
    hits: int = 1
    misses: int = 0
    aspects: list[float] = field(default_factory=list)  # история ширина/высота

    @property
    def x(self) -> float:
        return float(self.state[0])

    @property
    def y(self) -> float:
        return float(self.state[1])

    def shape_variability(self) -> float:
        """Коэффициент вариации отношения сторон: СКО / среднее.

        Птица машет крыльями — её силуэт то широкий, то узкий, значение
        большое. Дрон — жёсткое тело, значение маленькое.
        """
        if len(self.aspects) < 2:
            return 0.0
        values = np.array(self.aspects)
        return float(values.std() / values.mean())


def predict(track: Track, params: TrackerParams) -> None:
    """Шаг предсказания фильтра Калмана."""
    noise = np.eye(4) * params.process_noise
    track.state = TRANSITION @ track.state
    track.covariance = TRANSITION @ track.covariance @ TRANSITION.T + noise


def update(track: Track, blob: Blob, params: TrackerParams) -> None:
    """Шаг коррекции фильтра Калмана по измерению (центр пятна)."""
    measured = np.array([blob.x, blob.y])
    noise = np.eye(2) * params.measurement_noise
    residual = measured - MEASUREMENT @ track.state
    residual_cov = MEASUREMENT @ track.covariance @ MEASUREMENT.T + noise
    gain = track.covariance @ MEASUREMENT.T @ np.linalg.inv(residual_cov)
    track.state = track.state + gain @ residual
    track.covariance = (np.eye(4) - gain @ MEASUREMENT) @ track.covariance
    track.hits += 1
    track.misses = 0
    track.aspects.append(blob.width / blob.height)


def associate(
    tracks: list[Track], blobs: list[Blob], gate: float
) -> dict[int, int]:
    """Жадное связывание: {индекс трека: индекс пятна}.

    Перебираем все пары «трек — пятно» от самой близкой к самой далёкой и
    берём пару, если и трек, и пятно ещё свободны и расстояние меньше строба.
    """
    pairs = []
    for track_index, track in enumerate(tracks):
        for blob_index, blob in enumerate(blobs):
            distance = float(np.hypot(track.x - blob.x, track.y - blob.y))
            if distance <= gate:
                pairs.append((distance, track_index, blob_index))
    pairs.sort()

    matches: dict[int, int] = {}
    used_blobs: set[int] = set()
    for _, track_index, blob_index in pairs:
        if track_index not in matches and blob_index not in used_blobs:
            matches[track_index] = blob_index
            used_blobs.add(blob_index)
    return matches


class Tracker:
    """Ведёт список треков от кадра к кадру."""

    def __init__(self, params: TrackerParams | None = None) -> None:
        self.params = params or TrackerParams()
        self.tracks: list[Track] = []
        self._next_id = 1

    def step(self, blobs: list[Blob], can_start: list[bool] | None = None) -> list[Track]:
        """Обработать пятна одного кадра, вернуть подтверждённые треки.

        `can_start[i]` — может ли пятно i начать новый трек. Пятна на фоне
        земли продолжают уже идущие треки (дрон снизился к лесу), но новых
        не начинают: там почти всегда качаются ветки.
        """
        for track in self.tracks:
            predict(track, self.params)

        matches = associate(self.tracks, blobs, self.params.gate)
        for track_index, track in enumerate(self.tracks):
            if track_index in matches:
                update(track, blobs[matches[track_index]], self.params)
            else:
                track.misses += 1

        matched_blobs = set(matches.values())
        for blob_index, blob in enumerate(blobs):
            allowed = can_start is None or can_start[blob_index]
            if blob_index not in matched_blobs and allowed:
                self.tracks.append(self._start(blob))

        self.tracks = [t for t in self.tracks if t.misses <= self.params.max_misses]
        return [t for t in self.tracks if t.hits >= self.params.confirm_hits]

    def label(self, track: Track) -> str:
        """Тип цели по изменчивости формы; пока данных мало — unknown."""
        if track.hits < self.params.classify_hits:
            return LABEL_UNKNOWN
        if track.shape_variability() > self.params.flapping_threshold:
            return LABEL_BIRD
        return LABEL_DRONE

    def _start(self, blob: Blob) -> Track:
        track = Track(
            track_id=self._next_id,
            state=np.array([blob.x, blob.y, 0.0, 0.0]),
            # Положение знаем примерно, скорость не знаем совсем.
            covariance=np.diag([10.0, 10.0, 100.0, 100.0]),
            aspects=[blob.width / blob.height],
        )
        self._next_id += 1
        return track
