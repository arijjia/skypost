import cv2
import numpy as np
import pytest

from skypost_vision import synth
from skypost_vision.detect import DetectorParams, find_blobs, motion_mask
from skypost_vision.stabilize import align, estimate_motion, identity

PARAMS = DetectorParams()


def textured(seed: int = 1, size: tuple[int, int] = (240, 320)) -> np.ndarray:
    rng = np.random.Generator(np.random.PCG64(seed))
    noise = cv2.GaussianBlur(rng.normal(0.0, 1.0, size), (0, 0), 4)
    return np.clip(128 + 60 * noise / noise.std(), 0, 255).astype(np.uint8)


def shifted(image: np.ndarray, dx: int, dy: int) -> np.ndarray:
    matrix = np.array([[1.0, 0.0, dx], [0.0, 1.0, dy]])
    return cv2.warpAffine(image, matrix, image.shape[::-1], borderMode=cv2.BORDER_REFLECT)


def test_estimate_motion_recovers_shift():
    image = textured()
    matrix = estimate_motion(image, shifted(image, 7, -4))
    assert matrix[:, 2] == pytest.approx([7.0, -4.0], abs=0.3)
    assert matrix[:, :2] == pytest.approx(np.eye(2), abs=0.01)


def test_estimate_motion_on_flat_image_is_identity():
    flat = np.full((100, 100), 128, dtype=np.uint8)
    assert estimate_motion(flat, flat) == pytest.approx(identity())


def test_align_marks_empty_border_as_invalid():
    image = textured()
    _, valid = align(image, shifted(image, 10, 0))
    assert valid[:, :8].max() == 0  # слева после сдвига пусто
    assert valid[5:-5, 20:-5].min() == 255  # внутри кадра всё настоящее


def test_static_scene_gives_no_blobs():
    image = textured()
    mask = motion_mask(image, image, image, PARAMS)
    assert find_blobs(mask, PARAMS) == []


def test_camera_shake_alone_gives_no_blobs():
    image = textured()
    mask = motion_mask(shifted(image, 5, 3), image, shifted(image, -6, 2), PARAMS)
    assert find_blobs(mask, PARAMS) == []


def test_moving_object_is_found_once_at_current_position():
    background = textured()
    frames = []
    for x in (60, 100, 140):
        frame = background.copy()
        cv2.circle(frame, (x, 120), 5, 20, -1)
        frames.append(frame)
    blobs = find_blobs(motion_mask(*frames, PARAMS), PARAMS)
    assert len(blobs) == 1
    assert (blobs[0].x, blobs[0].y) == pytest.approx((100, 120), abs=1.5)


def test_blobs_outside_area_limits_are_dropped():
    mask = np.zeros((100, 100), dtype=np.uint8)
    mask[10:12, 10:12] = 255  # 4 пикселя — шум
    mask[40:50, 40:50] = 255  # 100 пикселей — годится
    blobs = find_blobs(mask, DetectorParams(min_area=6, max_area=200))
    assert [b.area for b in blobs] == [100]
    assert (blobs[0].width, blobs[0].height) == (10, 10)


def test_synthetic_truth_accounts_for_jitter():
    index = 30
    _, truth = list(synth.generate(index + 1))[index]
    dx, dy = synth.jitter(index)
    x, y = synth.drone_position(index)
    assert truth.drone == pytest.approx((x - dx, y - dy))
