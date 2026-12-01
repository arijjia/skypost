"""Пиксель → направление на цель (азимут и угол места), лекция 9.

Системы координат:
- камера: x — вправо, y — вниз, z — вперёд по оптической оси;
- мир: E — восток, N — север, U — вверх.

Азимут отсчитывается от севера по часовой стрелке, угол места — от
горизонта вверх. Обе величины в градусах.
"""

import math
from dataclasses import dataclass

import numpy as np


@dataclass(frozen=True)
class Camera:
    """Модель камеры-обскуры и ориентация камеры на посту."""

    fx: float  # фокусное расстояние по горизонтали, пикс.
    fy: float  # фокусное расстояние по вертикали, пикс.
    cx: float  # главная точка (где оптическая ось пересекает кадр), пикс.
    cy: float
    azimuth_deg: float  # куда смотрит оптическая ось
    elevation_deg: float

    @staticmethod
    def from_fov(
        width: int,
        height: int,
        horizontal_fov_deg: float,
        azimuth_deg: float = 0.0,
        elevation_deg: float = 0.0,
    ) -> "Camera":
        """Собрать камеру по размеру кадра и горизонтальному углу обзора.

        Из треугольника «центр кадра — край кадра — оптический центр»:
        tg(fov / 2) = (width / 2) / f, откуда f = (width / 2) / tg(fov / 2).
        Пиксели считаем квадратными, поэтому fy = fx.
        """
        focal = (width / 2) / math.tan(math.radians(horizontal_fov_deg) / 2)
        return Camera(focal, focal, width / 2, height / 2, azimuth_deg, elevation_deg)

    def rotation(self) -> np.ndarray:
        """Матрица 3x3 поворота из системы камеры в мировую (E, N, U).

        Её столбцы — оси камеры, записанные в мировых координатах.
        """
        azimuth = math.radians(self.azimuth_deg)
        elevation = math.radians(self.elevation_deg)
        right = [math.cos(azimuth), -math.sin(azimuth), 0.0]
        down = [
            math.sin(azimuth) * math.sin(elevation),
            math.cos(azimuth) * math.sin(elevation),
            -math.cos(elevation),
        ]
        forward = [
            math.sin(azimuth) * math.cos(elevation),
            math.cos(azimuth) * math.cos(elevation),
            math.sin(elevation),
        ]
        return np.array([right, down, forward]).T

    def pixel_to_ray(self, u: float, v: float) -> np.ndarray:
        """Единичный вектор направления на пиксель (u, v) в мировой системе."""
        in_camera = np.array([(u - self.cx) / self.fx, (v - self.cy) / self.fy, 1.0])
        in_world = self.rotation() @ in_camera
        return in_world / np.linalg.norm(in_world)

    def pixel_to_bearing(self, u: float, v: float) -> tuple[float, float]:
        """Азимут [0, 360) и угол места [-90, 90] для пикселя (u, v)."""
        east, north, up = self.pixel_to_ray(u, v)
        azimuth = math.degrees(math.atan2(east, north)) % 360.0
        elevation = math.degrees(math.asin(max(-1.0, min(1.0, float(up)))))
        return azimuth, elevation
