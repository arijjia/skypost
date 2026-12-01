import json
import math

import numpy as np
import pytest

from skypost_vision import world
from skypost_vision.geometry import Camera

ORIGIN = world.Origin(56.67, 12.86, 0.0)


def test_origin_to_enu():
    assert ORIGIN.to_enu(56.67, 12.86, 5.0) == pytest.approx([0.0, 0.0, 5.0])
    north = ORIGIN.to_enu(56.67 + math.degrees(1000 / world.EARTH_RADIUS), 12.86, 0.0)
    assert north == pytest.approx([0.0, 1000.0, 0.0])


def test_project_is_inverse_of_pixel_to_ray():
    camera = Camera.from_fov(640, 480, 60.0, 40.0, 15.0)
    origin = np.array([10.0, 20.0, 2.0])
    for u, v in [(320.0, 240.0), (100.0, 50.0), (600.0, 400.0)]:
        point = origin + 500.0 * camera.pixel_to_ray(u, v)
        pu, pv, distance = world.project(camera, origin, point)
        assert (pu, pv) == pytest.approx((u, v))
        assert distance == pytest.approx(500.0)
    behind = origin - 100.0 * camera.pixel_to_ray(320.0, 240.0)
    assert world.project(camera, origin, behind) is None


@pytest.fixture
def posts_file(tmp_path):
    path = tmp_path / "posts.json"
    path.write_text(json.dumps([{
        "id": "p1", "latitude": 56.67, "longitude": 12.86, "altitudeM": 2,
        "camera": {"azimuthDeg": 31.0, "elevationDeg": 20.0, "hfovDeg": 75, "width": 320, "height": 240},
    }]))
    return path


def test_render_draws_target_where_truth_says(posts_file):
    post = world.load_posts(posts_file, ORIGIN)["p1"]
    assert post.width == 320 and post.position == pytest.approx([0.0, 0.0, 2.0])
    renderer = world.Renderer(post, seed=1)
    image, truth = renderer.render(10.0, 0)
    assert image.shape == (240, 320, 3)
    assert truth.bird is not None
    u, v = (round(c) for c in truth.bird)
    assert image[v, u, 0] < 120  # тёмный силуэт птицы на светлом небе
    _, later = renderer.render(50.0, 1)  # после 40 с дрона нет
    assert later.drone is None


def test_out_of_frame_targets_are_not_drawn(posts_file):
    post = world.load_posts(posts_file, ORIGIN)["p1"]
    away = world.Scenario(period=10.0, drone=lambda t: np.array([0.0, -500.0, 50.0]), bird=lambda t: None)
    _, truth = world.Renderer(post, away, seed=1).render(1.0, 0)
    assert truth.drone is None and truth.bird is None
    assert world._scale(10.0) == 1.6 and world._scale(1e6) == 0.6
