import math

import numpy as np
import pytest

from skypost_vision.geometry import Camera


def test_focal_length_from_fov():
    camera = Camera.from_fov(640, 480, 90.0)
    assert camera.fx == pytest.approx(320.0)  # tg(45°) = 1
    assert (camera.cx, camera.cy) == (320.0, 240.0)


@pytest.mark.parametrize("azimuth, elevation", [(0.0, 0.0), (90.0, 30.0), (250.0, 60.0)])
def test_center_pixel_looks_along_optical_axis(azimuth, elevation):
    camera = Camera.from_fov(640, 480, 60.0, azimuth, elevation)
    assert camera.pixel_to_bearing(320.0, 240.0) == pytest.approx((azimuth, elevation))


def test_right_edge_is_half_fov_clockwise():
    camera = Camera.from_fov(640, 480, 60.0, azimuth_deg=10.0)
    azimuth, elevation = camera.pixel_to_bearing(640.0, 240.0)
    assert azimuth == pytest.approx(40.0)
    assert elevation == pytest.approx(0.0)


def test_pixel_above_center_is_higher():
    camera = Camera.from_fov(640, 480, 60.0, elevation_deg=20.0)
    _, elevation = camera.pixel_to_bearing(320.0, 100.0)
    expected = 20.0 + math.degrees(math.atan(140.0 / camera.fy))
    assert elevation == pytest.approx(expected)


def test_azimuth_wraps_into_0_360():
    camera = Camera.from_fov(640, 480, 60.0, azimuth_deg=5.0)
    azimuth, _ = camera.pixel_to_bearing(0.0, 240.0)
    assert azimuth == pytest.approx(335.0)


def test_rotation_is_orthonormal():
    rotation = Camera.from_fov(640, 480, 60.0, 123.0, 37.0).rotation()
    assert rotation @ rotation.T == pytest.approx(np.eye(3))
    assert np.linalg.det(rotation) == pytest.approx(1.0)
