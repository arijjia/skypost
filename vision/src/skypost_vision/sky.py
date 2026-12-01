"""Маска неба: где в кадре небо, а где земля, лес и строения.

Движущиеся объекты на земле (качающиеся деревья, трава, машины) детектор
принимает за цели. Поэтому новый трек может начаться только на фоне
неба; уже идущий трек продолжается и над землёй — низколетящий дрон
тоже бывает на фоне леса.

Алгоритм:
1. Берём синий канал: небо — и ясное, и облачное — в нём яркое, а лес,
   трава и крыши тёмные. Сглаживаем по Гауссу (лекция 3).
2. Порог Оцу (лекция 8) делит пиксели на светлый и тёмный классы.
   Если средние классов отличаются мало, в кадре одно небо, и Оцу просто
   разрезал его градиент пополам — тогда весь кадр считаем небом.
3. Отдельно ищем тонкие тёмные линии — голые ветки на фоне неба. После
   сглаживания они растворяются в небе, и Оцу их не видит. Поэтому
   сравниваем исходный пиксель с сильно размытым окружением (локальный
   фон, лекция 7 — адаптивный порог): ветка заметно темнее фона.
4. Землёй считаем только тёмные области, касающиеся нижнего края кадра
   (разметка связных областей, лекции 5 и 8). Так тёмные облака и сама
   цель — тёмные пятна посреди неба — остаются небом.
5. Расширяем землю на `margin` пикселей: верхушки деревьев качаются, и
   движение у самой кромки — почти всегда ветки.
"""

from dataclasses import dataclass

import cv2
import numpy as np

BLUE = 0  # номер синего канала в порядке BGR, принятом в OpenCV


@dataclass(frozen=True)
class SkyParams:
    """Настройки маски неба."""

    blur_size: int = 9  # ядро сглаживания перед порогом
    min_contrast: float = 50.0  # минимальная разница средних классов «небо» и «земля»
    margin: int = 8  # на сколько пикселей отступить от кромки земли
    background_sigma: float = 15.0  # размытие для оценки локального фона
    thin_delta: float = 20.0  # насколько ветка темнее локального фона


def otsu_split(channel: np.ndarray) -> tuple[float, np.ndarray, float]:
    """Порог Оцу: (порог, маска светлого класса, разница средних классов)."""
    threshold, bright = cv2.threshold(channel, 0, 255, cv2.THRESH_BINARY + cv2.THRESH_OTSU)
    light = channel[bright > 0]
    dark = channel[bright == 0]
    if light.size == 0 or dark.size == 0:
        return threshold, bright, 0.0
    return threshold, bright, float(light.mean()) - float(dark.mean())


def ground_from_dark(dark: np.ndarray) -> np.ndarray:
    """Оставить из тёмных областей только касающиеся нижнего края кадра."""
    _, labels = cv2.connectedComponents(dark, connectivity=8)
    touching = np.unique(labels[-1, :])
    touching = touching[touching != 0]  # метка 0 — не тёмные пиксели
    return np.isin(labels, touching).astype(np.uint8) * 255


def thin_dark(blue: np.ndarray, params: SkyParams) -> np.ndarray:
    """Пиксели заметно темнее локального фона (ветки, провода, мачты)."""
    background = cv2.GaussianBlur(blue.astype(np.float32), (0, 0), params.background_sigma)
    dark = (blue.astype(np.float32) < background - params.thin_delta).astype(np.uint8) * 255
    # Ветка к концу светлеет и рвётся на куски; расширение на пиксель
    # склеивает куски, чтобы они остались связаны со стволом.
    return cv2.dilate(dark, np.ones((3, 3), dtype=np.uint8))


def sky_mask(frame_bgr: np.ndarray, params: SkyParams | None = None) -> np.ndarray:
    """Маска неба кадра: 255 — небо, 0 — земля и полоса у её кромки."""
    params = params or SkyParams()
    raw_blue = frame_bgr[:, :, BLUE]
    kernel = (params.blur_size, params.blur_size)
    blue = cv2.GaussianBlur(raw_blue, kernel, 0)

    dark = thin_dark(raw_blue, params)
    _, bright, contrast = otsu_split(blue)
    if contrast >= params.min_contrast:
        dark = cv2.bitwise_or(dark, cv2.bitwise_not(bright))

    ground = ground_from_dark(dark)
    if params.margin > 0:
        size = 2 * params.margin + 1
        element = cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (size, size))
        ground = cv2.dilate(ground, element)
    return cv2.bitwise_not(ground)
