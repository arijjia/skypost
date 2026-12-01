import cv2
import numpy as np

from skypost_vision import synth
from skypost_vision.sky import SkyParams, ground_from_dark, otsu_split, sky_mask

SKY = (230, 170, 120)  # BGR: голубое небо, синий канал яркий
FOREST = (40, 70, 50)  # BGR: тёмно-зелёный лес


def scene(horizon: int = 300, size: tuple[int, int] = (400, 320)) -> np.ndarray:
    """Небо сверху, лес снизу от строки horizon."""
    height, width = size
    image = np.zeros((height, width, 3), dtype=np.uint8)
    image[:horizon] = SKY
    image[horizon:] = FOREST
    return image


def test_forest_below_horizon_is_not_sky():
    mask = sky_mask(scene(), SkyParams(margin=0))
    assert mask[:295].min() == 255
    assert mask[305:].max() == 0


def test_margin_moves_edge_up():
    mask = sky_mask(scene(), SkyParams(margin=8))
    assert mask[285].min() == 255
    assert mask[295].max() == 0


def test_dark_target_in_sky_stays_sky():
    image = scene()
    cv2.circle(image, (160, 100), 6, (20, 20, 20), -1)  # дрон посреди неба
    cv2.circle(image, (60, 60), 30, (110, 110, 110), -1)  # тёмное облако
    mask = sky_mask(image)
    assert mask[100, 160] == 255
    assert mask[60, 60] == 255


def test_thin_branch_from_ground_is_masked():
    image = scene(horizon=380)
    cv2.line(image, (200, 380), (230, 120), (60, 60, 60), 1)  # голая ветка
    mask = sky_mask(image, SkyParams(margin=4))
    assert mask[250, 215] == 0  # середина ветки
    assert mask[250, 100] == 255  # небо в стороне


def test_sky_only_frame_is_almost_all_sky():
    image, truth = next(synth.generate(1))  # облака дают перепад, но земли нет
    mask = sky_mask(image)
    # Текстура облаков у нижнего края может отщипнуть несколько пикселей.
    assert (mask > 0).mean() > 0.99
    assert mask[round(truth.drone[1]), round(truth.drone[0])] == 255
    assert mask[round(truth.bird[1]), round(truth.bird[0])] == 255


def test_otsu_split_on_flat_image_has_zero_contrast():
    flat = np.full((10, 10), 128, dtype=np.uint8)
    assert otsu_split(flat)[2] == 0.0


def test_ground_keeps_only_regions_touching_bottom():
    dark = np.zeros((10, 10), dtype=np.uint8)
    dark[8:, :] = 255  # земля у нижнего края
    dark[2:4, 2:4] = 255  # пятно посреди кадра
    ground = ground_from_dark(dark)
    assert ground[9, 0] == 255
    assert ground[3, 3] == 0
