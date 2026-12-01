import pytest

from skypost_vision.detect import Blob
from skypost_vision.track import (
    LABEL_BIRD,
    LABEL_DRONE,
    LABEL_UNKNOWN,
    Tracker,
    TrackerParams,
    associate,
)


def blob(x: float, y: float, width: int = 10, height: int = 10) -> Blob:
    return Blob(x=x, y=y, area=width * height, width=width, height=height)


def test_track_is_confirmed_only_after_enough_hits():
    tracker = Tracker(TrackerParams(confirm_hits=3))
    assert tracker.step([blob(10, 10)]) == []
    assert tracker.step([blob(12, 10)]) == []
    confirmed = tracker.step([blob(14, 10)])
    assert [t.track_id for t in confirmed] == [1]


def test_kalman_learns_velocity():
    tracker = Tracker()
    for frame in range(20):
        tracker.step([blob(100 + 3 * frame, 50 - 2 * frame)])
    track = tracker.tracks[0]
    assert track.state[2] == pytest.approx(3.0, abs=0.1)
    assert track.state[3] == pytest.approx(-2.0, abs=0.1)


def test_track_coasts_through_missed_detections():
    tracker = Tracker()
    for frame in range(20):
        tracker.step([blob(100 + 3 * frame, 50)])
    for _ in range(5):  # цель пропала на пять кадров
        confirmed = tracker.step([])
    assert len(confirmed) == 1
    assert confirmed[0].x == pytest.approx(100 + 3 * 24, abs=2.0)
    confirmed = tracker.step([blob(100 + 3 * 25, 50)])
    assert [t.track_id for t in confirmed] == [1]  # подхватили тот же трек


def test_track_is_dropped_after_too_many_misses():
    tracker = Tracker(TrackerParams(max_misses=3))
    tracker.step([blob(10, 10)])
    for _ in range(4):
        tracker.step([])
    assert tracker.tracks == []


def test_two_targets_keep_their_ids_when_crossing_far_apart():
    tracker = Tracker()
    for frame in range(30):
        tracker.step([blob(50 + 4 * frame, 100), blob(400 - 4 * frame, 300)])
    by_id = {t.track_id: t for t in tracker.tracks}
    assert set(by_id) == {1, 2}
    assert by_id[1].y == pytest.approx(100, abs=1.0)
    assert by_id[2].y == pytest.approx(300, abs=1.0)


def test_associate_respects_gate_and_prefers_nearest():
    tracker = Tracker()
    tracker.step([blob(0, 0), blob(100, 0)])
    matches = associate(tracker.tracks, [blob(98, 0), blob(3, 0), blob(500, 500)], gate=40.0)
    assert matches == {0: 1, 1: 0}


def test_far_blob_starts_new_track():
    tracker = Tracker()
    tracker.step([blob(0, 0)])
    tracker.step([blob(300, 300)])
    assert len(tracker.tracks) == 2


def test_label_is_unknown_until_enough_data():
    tracker = Tracker()
    tracker.step([blob(0, 0)])
    assert tracker.label(tracker.tracks[0]) == LABEL_UNKNOWN


def test_rigid_shape_is_drone_and_flapping_shape_is_bird():
    tracker = Tracker()
    for frame in range(20):
        flap = 4 if frame % 2 else 16  # силуэт птицы то узкий, то широкий
        tracker.step([blob(10 + frame, 10), blob(300 + frame, 300, width=flap)])
    rigid, flapping = tracker.tracks
    assert tracker.label(rigid) == LABEL_DRONE
    assert tracker.label(flapping) == LABEL_BIRD
    assert rigid.shape_variability() == pytest.approx(0.0)


def test_blob_outside_sky_does_not_start_track_but_continues_one():
    tracker = Tracker(TrackerParams(confirm_hits=2))
    tracker.step([blob(10, 10)], can_start=[False])
    assert tracker.tracks == []  # на земле трек не начинается

    tracker.step([blob(10, 10)], can_start=[True])
    tracker.step([blob(12, 10)], can_start=[False])  # дрон снизился к лесу
    assert [t.hits for t in tracker.tracks] == [2]  # трек продолжился
