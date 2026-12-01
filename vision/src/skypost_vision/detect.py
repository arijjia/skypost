"""Выделение движущихся объектов на фоне неба.

Метод — трёхкадровая разность. Берём три кадра: прошлый, текущий и будущий
(на `gap` кадров раньше и позже текущего). Объект, который движется, на
текущем кадре отличается И от прошлого, И от будущего. Поэтому берём
попиксельный минимум двух разностей: он большой только там, где объект
находится именно сейчас. Обычная разность двух кадров дала бы два пятна —
на старом и на новом месте.

Ограничение метода: зависший на месте дрон разности не даёт.
"""

from dataclasses import dataclass

import cv2
import numpy as np

from skypost_vision.stabilize import align


@dataclass(frozen=True)
class DetectorParams:
    """Настройки детектора."""

    blur_size: int = 5  # размер ядра сглаживания по Гауссу (лекция 3)
    sigma_factor: float = 6.0  # порог = среднее + sigma_factor * СКО разности
    min_threshold: float = 12.0  # нижняя граница порога, чтобы не ловить шум
    close_size: int = 7  # размер ядра морфологического замыкания
    min_area: int = 6  # пятна меньше — шум матрицы
    max_area: int = 4000  # пятна больше — облако или сбой стабилизации


@dataclass(frozen=True)
class Blob:
    """Пятно-кандидат: центр, площадь и размеры описанного прямоугольника."""

    x: float
    y: float
    area: int
    width: int
    height: int


def motion_mask(
    prev_gray: np.ndarray,
    curr_gray: np.ndarray,
    next_gray: np.ndarray,
    params: DetectorParams,
) -> np.ndarray:
    """Бинарная маска движущихся объектов на текущем кадре (0 или 255)."""
    kernel = (params.blur_size, params.blur_size)
    prev_blur = cv2.GaussianBlur(prev_gray, kernel, 0)
    curr_blur = cv2.GaussianBlur(curr_gray, kernel, 0)
    next_blur = cv2.GaussianBlur(next_gray, kernel, 0)

    prev_aligned, prev_valid = align(prev_blur, curr_blur)
    next_aligned, next_valid = align(next_blur, curr_blur)

    diff = cv2.min(
        cv2.absdiff(curr_blur, prev_aligned), cv2.absdiff(curr_blur, next_aligned)
    )
    # На пустых полосах после сдвига сравнивать не с чем — обнуляем.
    diff[(prev_valid == 0) | (next_valid == 0)] = 0

    threshold = max(
        params.min_threshold, float(diff.mean()) + params.sigma_factor * float(diff.std())
    )
    _, mask = cv2.threshold(diff, threshold, 255, cv2.THRESH_BINARY)

    # Замыкание склеивает куски одного объекта (корпус и лучи дрона).
    element = cv2.getStructuringElement(
        cv2.MORPH_ELLIPSE, (params.close_size, params.close_size)
    )
    return cv2.morphologyEx(mask, cv2.MORPH_CLOSE, element)


def find_blobs(mask: np.ndarray, params: DetectorParams) -> list[Blob]:
    """Найти связные области маски и отсеять слишком мелкие и слишком крупные."""
    count, _, stats, centroids = cv2.connectedComponentsWithStats(mask, connectivity=8)
    blobs = []
    for label in range(1, count):  # метка 0 — фон
        area = int(stats[label, cv2.CC_STAT_AREA])
        if params.min_area <= area <= params.max_area:
            blobs.append(
                Blob(
                    x=float(centroids[label][0]),
                    y=float(centroids[label][1]),
                    area=area,
                    width=int(stats[label, cv2.CC_STAT_WIDTH]),
                    height=int(stats[label, cv2.CC_STAT_HEIGHT]),
                )
            )
    return blobs
