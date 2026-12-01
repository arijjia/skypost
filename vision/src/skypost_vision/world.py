"""Синтетический мир для демонстрации всей системы на нескольких постах.

Дрон и птица летят по известным траекториям в трёхмерной системе «восток —
север — верх» (метры от опорной точки). Каждый пост видит их своей камерой:
точка мира проецируется в кадр моделью камеры-обскуры (обратное к
`Camera.pixel_to_ray`), объекты рисуются поверх неба с дрожанием, а дальше
кадр обрабатывается обычным конвейером. Поэтому направления с разных
постов согласованы, и бэкенд может найти положение цели триангуляцией —
чего нельзя сделать на роликах датасета, снятых в разных местах.

Время сценария общее для всех постов: t = (время Unix) mod period. Посты в
разных контейнерах рисуют один и тот же момент без какой-либо связи между
собой.

Посты и их камеры читаются из того же JSON, который загружается в реестр
постов (deploy/posts.json): один источник истины для геометрии.
"""

import json
import math
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path

import cv2
import numpy as np

from skypost_vision import synth
from skypost_vision.geometry import Camera

EARTH_RADIUS = 6371008.8  # как в Go-пакете geo
Vec = tuple[float, float, float]


@dataclass(frozen=True)
class Origin:
    """Опорная точка локальной системы координат."""

    lat: float
    lon: float
    alt: float = 0.0

    def to_enu(self, lat: float, lon: float, alt: float) -> np.ndarray:
        """Широта, долгота, высота → восток, север, верх (равнопромежуточная проекция)."""
        east = math.radians(lon - self.lon) * math.cos(math.radians(self.lat)) * EARTH_RADIUS
        north = math.radians(lat - self.lat) * EARTH_RADIUS
        return np.array([east, north, alt - self.alt])


@dataclass(frozen=True)
class Post:
    """Пост: положение в локальной системе и камера."""

    post_id: str
    position: np.ndarray  # E, N, U, м
    camera: Camera
    width: int
    height: int


def load_posts(path: Path, origin: Origin) -> dict[str, Post]:
    """Прочитать посты из JSON реестра (поля как в proto Post)."""
    posts = {}
    for item in json.loads(path.read_text(encoding="utf-8")):
        cam = item["camera"]
        width, height = int(cam.get("width", 640)), int(cam.get("height", 480))
        camera = Camera.from_fov(
            width, height, cam["hfovDeg"], cam.get("azimuthDeg", 0.0), cam.get("elevationDeg", 0.0)
        )
        position = origin.to_enu(item["latitude"], item["longitude"], item.get("altitudeM", 0.0))
        posts[item["id"]] = Post(item["id"], position, camera, width, height)
    return posts


def project(camera: Camera, origin: np.ndarray, point: np.ndarray) -> tuple[float, float, float] | None:
    """Точка мира → пиксель (u, v) и дальность; None, если точка позади камеры.

    Поворот камеры ортогонален, поэтому обратный к нему — транспонированный:
    координаты в системе камеры c = Rᵀ·(p − o), затем u = fx·x/z + cx.
    """
    offset = np.asarray(point, dtype=np.float64) - origin
    x, y, z = camera.rotation().T @ offset
    if z <= 1.0:
        return None
    return camera.fx * x / z + camera.cx, camera.fy * y / z + camera.cy, float(np.linalg.norm(offset))


@dataclass(frozen=True)
class Scenario:
    """Траектории объектов: функции времени сценария → точка или None (объекта нет)."""

    period: float
    drone: Callable[[float], np.ndarray | None]
    bird: Callable[[float], np.ndarray | None]


def _demo_drone(t: float) -> np.ndarray | None:
    """Дрон пролетает над районом за 40 с, затем 20 с тишины (тревога «цель потеряна»)."""
    if t > 40.0:
        return None
    start, velocity = np.array([-250.0, 450.0, 90.0]), np.array([16.0, -9.0, 1.2])
    wobble = np.array([0.0, 6.0 * math.sin(t / 3.0), 3.0 * math.sin(t / 5.0)])
    return start + velocity * t + wobble


def _demo_bird(t: float) -> np.ndarray | None:
    """Птица кружит над полем: радиус 70 м, скорость около 9 м/с."""
    angle = t * 9.0 / 70.0
    return np.array([350.0 + 70.0 * math.cos(angle), 250.0 + 70.0 * math.sin(angle), 60.0 + 5.0 * math.sin(t)])


DEMO = Scenario(period=60.0, drone=_demo_drone, bird=_demo_bird)
JITTER = 0.25  # доля качания из synth.jitter


def _scale(distance: float) -> float:
    """Во сколько раз увеличить силуэт: ближе — крупнее, но в разумных пределах."""
    return max(0.6, min(1.6, 450.0 / max(distance, 1.0)))


def draw_drone(image: np.ndarray, u: float, v: float, scale: float) -> None:
    cx, cy = round(u), round(v)
    arm, body = round(6 * scale), max(2, round(3 * scale))
    cv2.line(image, (cx - arm, cy - arm * 2 // 3), (cx + arm, cy + arm * 2 // 3), 45, 2)
    cv2.line(image, (cx - arm, cy + arm * 2 // 3), (cx + arm, cy - arm * 2 // 3), 45, 2)
    cv2.circle(image, (cx, cy), body, 35, -1)


def draw_bird(image: np.ndarray, u: float, v: float, scale: float, t: float) -> None:
    phase = abs(math.sin(t * 9.0))  # взмахи крыльев
    wingspan = max(2, round((3 + 6 * phase) * scale))
    thickness = max(1, round((2 + 3 * (1 - phase)) * scale))
    cv2.ellipse(image, (round(u), round(v)), (wingspan, thickness), 0, 0, 360, 50, -1)


@dataclass
class Truth:
    """Где объекты на кадре поста (None — не в кадре)."""

    drone: tuple[float, float] | None
    bird: tuple[float, float] | None


class Renderer:
    """Рисует кадры одного поста."""

    def __init__(self, post: Post, scenario: Scenario = DEMO, seed: int | None = None):
        self.post = post
        self.scenario = scenario
        rng = np.random.Generator(np.random.PCG64(seed if seed is not None else abs(hash(post.post_id)) % 2**32))
        self.sky = synth.make_sky(post.width, post.height, rng)
        self.rng = rng

    def _in_frame(self, point: np.ndarray | None, dx: int, dy: int) -> tuple[float, float, float] | None:
        if point is None:
            return None
        hit = project(self.post.camera, self.post.position, point)
        if hit is None:
            return None
        u, v, distance = hit[0] - dx, hit[1] - dy, hit[2]
        if not (0 <= u < self.post.width and 0 <= v < self.post.height):
            return None
        return u, v, distance

    def render(self, t: float, index: int) -> tuple[np.ndarray, Truth]:
        """Кадр в момент сценария t; index задаёт дрожание камеры."""
        t = t % self.scenario.period
        # Качание мачты — это поворот камеры, которого конвейер не знает:
        # каждый пиксель сдвига даёт ~0.1° ошибки направления. Для мачты
        # поста берём качание в 4 раза слабее, чем в тестовой сцене synth.
        jx, jy = synth.jitter(index)
        dx, dy = round(jx * JITTER), round(jy * JITTER)
        top, left = synth.MARGIN + dy, synth.MARGIN + dx
        image = self.sky[top:top + self.post.height, left:left + self.post.width].copy()
        drone = self._in_frame(self.scenario.drone(t), dx, dy)
        bird = self._in_frame(self.scenario.bird(t), dx, dy)
        if drone:
            draw_drone(image, drone[0], drone[1], _scale(drone[2]))
        if bird:
            draw_bird(image, bird[0], bird[1], _scale(bird[2]), t)
        image = cv2.GaussianBlur(image, (3, 3), 0)
        noisy = image.astype(np.float64) + self.rng.normal(0.0, 2.0, image.shape)
        gray = np.clip(noisy, 0, 255).astype(np.uint8)
        truth = Truth(drone[:2] if drone else None, bird[:2] if bird else None)
        return cv2.cvtColor(gray, cv2.COLOR_GRAY2BGR), truth
