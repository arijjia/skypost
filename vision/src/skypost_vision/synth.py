"""Синтетическая сцена с известной истиной — для тестов и отладки.

В кадре небо с облаками, дрон (жёсткий крестик), птица (эллипс, который
«машет крыльями») и дрожание камеры. Для каждого кадра известно, где на
самом деле дрон и птица, поэтому качество конвейера можно измерить числом.
Это не замена настоящим видео, а проверка, что алгоритмы работают.
"""

import math
from collections.abc import Iterator
from dataclasses import dataclass

import cv2
import numpy as np

MARGIN = 24  # запас неба вокруг кадра, чтобы было куда «дрожать»


@dataclass(frozen=True)
class Truth:
    """Истинные положения объектов на кадре, пикс."""

    drone: tuple[float, float]
    bird: tuple[float, float]


def make_sky(width: int, height: int, rng: np.random.Generator) -> np.ndarray:
    """Небо: градиент к горизонту, крупные облака и мелкая текстура."""
    full_w, full_h = width + 2 * MARGIN, height + 2 * MARGIN
    gradient = np.linspace(150.0, 205.0, full_h)[:, None] * np.ones((1, full_w))
    clouds = cv2.GaussianBlur(rng.normal(0.0, 1.0, (full_h, full_w)), (0, 0), 25)
    texture = cv2.GaussianBlur(rng.normal(0.0, 1.0, (full_h, full_w)), (0, 0), 3)
    sky = gradient + 35.0 * clouds / clouds.std() * 0.5 + 5.0 * texture / texture.std()
    return np.clip(sky, 0, 255).astype(np.uint8)


def drone_position(frame: int) -> tuple[float, float]:
    """Дрон летит слева направо с набором высоты и лёгким покачиванием."""
    return 80.0 + 2.2 * frame, 300.0 - 0.8 * frame + 25.0 * math.sin(frame / 15.0)


def bird_position(frame: int) -> tuple[float, float]:
    """Птица летит справа налево."""
    return 600.0 - 2.5 * frame, 120.0 + 10.0 * math.sin(frame / 8.0)


def jitter(frame: int) -> tuple[int, int]:
    """Сдвиг камеры на кадре: плавное качание мачты."""
    dx = 8.0 * math.sin(frame / 7.0) + 3.0 * math.sin(frame / 2.3)
    dy = 6.0 * math.cos(frame / 9.0) + 2.0 * math.sin(frame / 3.1)
    return round(dx), round(dy)


def draw_drone(image: np.ndarray, x: float, y: float) -> None:
    """Квадрокоптер издалека: тёмный корпус и два луча крест-накрест."""
    cx, cy = round(x), round(y)
    cv2.line(image, (cx - 6, cy - 4), (cx + 6, cy + 4), 45, 2)
    cv2.line(image, (cx - 6, cy + 4), (cx + 6, cy - 4), 45, 2)
    cv2.circle(image, (cx, cy), 3, 35, -1)


def draw_bird(image: np.ndarray, x: float, y: float, frame: int) -> None:
    """Птица: размах крыльев и толщина силуэта меняются при взмахе."""
    phase = abs(math.sin(frame * 0.6))
    wingspan = 3 + round(6 * phase)
    thickness = 2 + round(3 * (1 - phase))
    cv2.ellipse(image, (round(x), round(y)), (wingspan, thickness), 0, 0, 360, 50, -1)


def generate(
    frames: int = 200, width: int = 640, height: int = 480, seed: int = 7
) -> Iterator[tuple[np.ndarray, Truth]]:
    """Выдавать пары (кадр BGR, истина) для синтетической сцены."""
    rng = np.random.Generator(np.random.PCG64(seed))
    sky = make_sky(width, height, rng)
    for index in range(frames):
        dx, dy = jitter(index)
        top, left = MARGIN + dy, MARGIN + dx
        image = sky[top:top + height, left:left + width].copy()

        # Объекты живут в координатах неба; в кадре они смещены на дрожание.
        drone_x, drone_y = drone_position(index)
        bird_x, bird_y = bird_position(index)
        truth = Truth(drone=(drone_x - dx, drone_y - dy), bird=(bird_x - dx, bird_y - dy))
        draw_drone(image, *truth.drone)
        draw_bird(image, *truth.bird, index)

        image = cv2.GaussianBlur(image, (3, 3), 0)  # размытие оптики
        noisy = image.astype(np.float64) + rng.normal(0.0, 2.0, image.shape)  # шум матрицы
        gray = np.clip(noisy, 0, 255).astype(np.uint8)
        yield cv2.cvtColor(gray, cv2.COLOR_GRAY2BGR), truth
