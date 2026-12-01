import json

import pytest

from evaluate import evaluate
from skypost_vision import __main__ as cli
from skypost_vision.track import LABEL_BIRD, LABEL_DRONE


@pytest.fixture(scope="module")
def report():
    return evaluate(frames=120)


def test_drone_is_tracked_almost_everywhere(report):
    assert len(report.drone_frames) >= 0.95 * report.frames
    assert len(report.drone_ids) == 1  # трек ни разу не порвался


def test_drone_and_bird_get_correct_labels(report):
    assert LABEL_BIRD not in report.drone_labels
    assert LABEL_DRONE not in report.bird_labels
    assert report.drone_labels[LABEL_DRONE] > 0.8 * len(report.drone_frames)
    assert report.bird_labels[LABEL_BIRD] > 0.8 * len(report.bird_frames)


def test_no_false_tracks(report):
    assert report.stray == 0


def test_pipeline_without_sky_mask_still_tracks():
    from evaluate import evaluate as run

    assert len(run(frames=60, use_sky_mask=False).drone_frames) > 0


def test_cli_roundtrip(tmp_path, monkeypatch, capsys):
    video = tmp_path / "synth.mp4"
    events = tmp_path / "events.jsonl"
    annotated = tmp_path / "annotated.mp4"

    monkeypatch.setattr("sys.argv", ["skypost_vision", "synth", str(video), "--frames", "40"])
    cli.main()
    assert video.stat().st_size > 0

    monkeypatch.setattr(
        "sys.argv",
        ["skypost_vision", "run", str(video), "--video", str(annotated), "--events", str(events)],
    )
    cli.main()
    assert "наблюдений" in capsys.readouterr().out
    assert annotated.stat().st_size > 0

    rows = [json.loads(line) for line in events.read_text().splitlines()]
    assert rows, "конвейер должен выдать наблюдения на сжатом видео"
    assert {"frame", "track_id", "azimuth_deg", "elevation_deg", "label"} <= rows[0].keys()
    assert all(0.0 <= row["azimuth_deg"] < 360.0 for row in rows)
