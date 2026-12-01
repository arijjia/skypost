"""Компенсация дрожания камеры.

Пост стоит на мачте и качается от ветра, поэтому соседние кадры сдвинуты
друг относительно друга. Прежде чем искать движущиеся объекты вычитанием
кадров, сдвиг фона нужно убрать:

1. на исходном кадре ищем углы (детектор Ши — Томаси, лекция 4);
2. находим, куда каждый угол переехал на целевом кадре
   (оптический поток Лукаса — Канаде, лекция 10);
3. по парам точек оцениваем преобразование «сдвиг + поворот + масштаб»,
   отбрасывая выбросы методом RANSAC (выбросы — это углы на самих дронах
   и птицах: они движутся не так, как фон).
"""

import cv2
import numpy as np

MIN_POINTS = 3  # меньше трёх пар точек — преобразование не оценить
MAX_CORNERS = 300
# Порог качества угла задаётся долей от самого сильного угла в кадре. Самые
# сильные углы — сами дрон и птица, а облака гораздо слабее, поэтому порог
# очень низкий: иначе на фоне не останется ни одной точки.
QUALITY_LEVEL = 0.001
MIN_DISTANCE = 10  # минимальное расстояние между углами, пикс.
FLOW_WINDOW = (31, 31)  # окно Лукаса — Канаде: на слабой текстуре нужно большое


def identity() -> np.ndarray:
    """Матрица 2x3 тождественного преобразования (кадр не сдвинут)."""
    return np.array([[1.0, 0.0, 0.0], [0.0, 1.0, 0.0]])


def estimate_motion(src_gray: np.ndarray, dst_gray: np.ndarray) -> np.ndarray:
    """Оценить матрицу 2x3, переводящую координаты src в координаты dst."""
    corners = cv2.goodFeaturesToTrack(
        src_gray,
        maxCorners=MAX_CORNERS,
        qualityLevel=QUALITY_LEVEL,
        minDistance=MIN_DISTANCE,
    )
    if corners is None or len(corners) < MIN_POINTS:
        return identity()

    moved, status, _ = cv2.calcOpticalFlowPyrLK(
        src_gray, dst_gray, corners, None, winSize=FLOW_WINDOW
    )
    found = status.ravel() == 1
    if int(found.sum()) < MIN_POINTS:
        return identity()

    matrix, _ = cv2.estimateAffinePartial2D(
        corners[found], moved[found], method=cv2.RANSAC
    )
    return identity() if matrix is None else matrix


def align(src_gray: np.ndarray, dst_gray: np.ndarray) -> tuple[np.ndarray, np.ndarray]:
    """Совместить кадр src с кадром dst.

    Возвращает совмещённый кадр и маску: 255 там, где после сдвига есть
    настоящие пиксели, 0 — на пустых полосах у края кадра.
    """
    height, width = dst_gray.shape
    matrix = estimate_motion(src_gray, dst_gray)
    warped = cv2.warpAffine(src_gray, matrix, (width, height))
    filled = np.full(src_gray.shape, 255, dtype=np.uint8)
    valid = cv2.warpAffine(filled, matrix, (width, height))
    return warped, valid
