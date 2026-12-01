from collections import Counter

import cv2
import numpy as np

from skypost_vision import evaluate_real
from skypost_vision.evaluate_real import markdown_table, score, summarize, target_class
from skypost_vision.halmstad import Box, write_csv
from skypost_vision.pipeline import Observation


def obs(frame, track_id, u, v, label="drone"):
    return Observation(frame, track_id, u, v, 0.0, 0.0, label)


def test_target_class():
    assert target_class("V_DRONE_001") == "drone"
    assert target_class("V_HELICOPTER_010") == "helicopter"


def test_score_counts_coverage_false_tracks_and_fragments():
    boxes = [Box(f, "drone", 100, 100, 20, 20) for f in range(5, 10)]
    observations = [
        obs(5, 1, 110, 110),
        obs(6, 1, 125, 110),  # рамка + запас 10 пикс.
        obs(8, 2, 110, 110, "bird"),
        obs(8, 3, 300, 300),  # ложный трек: ни разу не в рамке
        obs(9, 3, 300, 300),
        obs(20, 2, 110, 110),  # кадр вне диапазона оценки
    ]
    result = score("V_DRONE_001", observations, boxes, 5, 9)
    assert result.labelled_frames == 5
    assert result.covered_frames == 3
    assert result.coverage == 0.6
    assert (result.tracks, result.false_tracks, result.target_tracks) == (3, 1, 2)
    assert result.labels == Counter(drone=2, bird=1)


def test_score_without_labels():
    result = score("V_BIRD_001", [], [], 0, 10)
    assert result.coverage == 0.0
    assert result.target == "bird"


def test_summarize_and_table():
    a = score("V_DRONE_001", [obs(1, 1, 5, 5)], [Box(1, "drone", 0, 0, 10, 10)], 0, 9)
    b = score("V_DRONE_002", [obs(1, 1, 50, 50)], [Box(1, "drone", 0, 0, 10, 10)], 0, 9)
    c = score("V_BIRD_001", [obs(1, 1, 5, 5, "bird")], [Box(1, "bird", 0, 0, 10, 10)], 0, 9)
    summaries = summarize([c, a, b, score("V_KITE_001", [], [], 0, 1)])
    assert [s.target for s in summaries] == ["drone", "bird", "kite"]
    drone = summaries[0]
    assert (drone.videos, drone.tracked_videos, drone.false_tracks) == (2, 1, 1)
    assert drone.coverage == 0.5
    assert drone.tracks_per_target == 1.0
    assert drone.false_per_video == 0.5
    assert drone.label_share("drone") == 1.0
    assert summaries[2].coverage == 0.0
    assert summaries[2].tracks_per_target == 0.0
    assert summaries[2].label_share("bird") == 0.0
    table = markdown_table(summaries)
    assert "| drone | 2 | 50% | 0.5 | 1.0 | 100% | 0% | 0% |" in table


def test_main_on_tiny_video(tmp_path, capsys):
    videos, labels = tmp_path / "v", tmp_path / "l"
    videos.mkdir()
    labels.mkdir()
    writer = cv2.VideoWriter(str(videos / "V_DRONE_001.mp4"), cv2.VideoWriter.fourcc(*"mp4v"), 25, (64, 48))
    for _ in range(15):
        writer.write(np.full((48, 64, 3), 200, np.uint8))
    writer.release()
    (videos / "V_BIRD_001.mp4").touch()  # без разметки — пропускается
    write_csv([Box(7, "drone", 10, 10, 5, 5)], labels / "V_DRONE_001.csv")
    evaluate_real.main([str(videos), str(labels), "--workers", "1", "--limit", "1"])
    out = capsys.readouterr()
    assert "| drone | 1 | 0% |" in out.out
    assert "V_DRONE_001" in out.err
