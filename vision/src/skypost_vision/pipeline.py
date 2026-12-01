"""Конвейер поста: кадры на входе, наблюдения целей на выходе."""

from collections import deque
from dataclasses import dataclass

import cv2
import numpy as np

from skypost_vision.detect import Blob, DetectorParams, find_blobs, motion_mask
from skypost_vision.geometry import Camera
from skypost_vision.sky import SkyParams, sky_mask
from skypost_vision.track import Tracker, TrackerParams


@dataclass(frozen=True)
class Observation:
    """Одно наблюдение цели: то, что пост отправляет в сеть."""

    frame: int  # номер кадра, к которому относится наблюдение
    track_id: int
    u: float  # положение в кадре, пикс.
    v: float
    azimuth_deg: float
    elevation_deg: float
    label: str  # drone / bird / unknown


class Pipeline:
    """Склеивает детектор, трекер и геометрию.

    Детектору нужен кадр «из будущего», поэтому наблюдения выдаются с
    задержкой в `gap` кадров: подав кадр n, получаем цели на кадре n - gap.
    """

    def __init__(
        self,
        camera: Camera,
        gap: int = 5,
        detector: DetectorParams | None = None,
        tracker: TrackerParams | None = None,
        sky: SkyParams | None = None,
        use_sky_mask: bool = True,
    ) -> None:
        self.camera = camera
        self.gap = gap
        self.detector = detector or DetectorParams()
        self.tracker = Tracker(tracker)
        self.sky = sky or SkyParams()
        self.use_sky_mask = use_sky_mask
        # Очередь FIFO из последних 2 * gap + 1 кадров: [прошлый ... будущий].
        self._frames: deque[np.ndarray] = deque(maxlen=2 * gap + 1)
        # Цветные кадры нужны только для маски неба текущего (среднего) кадра.
        self._colors: deque[np.ndarray] = deque(maxlen=gap + 1)
        self._fed = 0

    def feed(self, frame_bgr: np.ndarray) -> list[Observation]:
        """Подать очередной кадр, получить наблюдения (пока буфер не полон — пусто)."""
        self._frames.append(cv2.cvtColor(frame_bgr, cv2.COLOR_BGR2GRAY))
        self._colors.append(frame_bgr)
        self._fed += 1
        if len(self._frames) < 2 * self.gap + 1:
            return []

        mask = motion_mask(
            self._frames[0], self._frames[self.gap], self._frames[-1], self.detector
        )
        blobs = find_blobs(mask, self.detector)
        can_start = self._in_sky(blobs, self._colors[0])
        frame_index = self._fed - 1 - self.gap

        observations = []
        for track in self.tracker.step(blobs, can_start):
            azimuth, elevation = self.camera.pixel_to_bearing(track.x, track.y)
            observations.append(
                Observation(
                    frame=frame_index,
                    track_id=track.track_id,
                    u=track.x,
                    v=track.y,
                    azimuth_deg=azimuth,
                    elevation_deg=elevation,
                    label=self.tracker.label(track),
                )
            )
        return observations

    def _in_sky(self, blobs: list[Blob], frame_bgr: np.ndarray) -> list[bool]:
        """Для каждого пятна: лежит ли его центр на фоне неба."""
        if not self.use_sky_mask or not blobs:
            return [True] * len(blobs)
        sky = sky_mask(frame_bgr, self.sky)
        return [bool(sky[round(b.y), round(b.x)] > 0) for b in blobs]
