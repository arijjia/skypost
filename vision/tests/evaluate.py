"""Оценка конвейера на синтетической сцене: общая для тестов и для отчёта."""

import math
from collections import Counter
from dataclasses import dataclass, field

from skypost_vision import synth
from skypost_vision.geometry import Camera
from skypost_vision.pipeline import Pipeline

MATCH_RADIUS = 15.0  # наблюдение ближе этого к истине считаем попаданием, пикс.


@dataclass
class Report:
    """Итог прогона: сколько кадров цель сопровождалась и как была названа."""

    frames: int = 0  # кадров, на которых конвейер мог что-то выдать
    drone_frames: set[int] = field(default_factory=set)
    bird_frames: set[int] = field(default_factory=set)
    drone_labels: Counter[str] = field(default_factory=Counter)
    bird_labels: Counter[str] = field(default_factory=Counter)
    drone_ids: set[int] = field(default_factory=set)
    bird_ids: set[int] = field(default_factory=set)
    stray: int = 0  # наблюдения, не совпавшие ни с дроном, ни с птицей


def evaluate(frames: int = 200, gap: int = 5, use_sky_mask: bool = True) -> Report:
    scene = list(synth.generate(frames))
    height, width = scene[0][0].shape[:2]
    camera = Camera.from_fov(width, height, 60.0, 0.0, 30.0)
    pipeline = Pipeline(camera, gap=gap, use_sky_mask=use_sky_mask)
    report = Report(frames=frames - 2 * gap)
    for image, _ in scene:
        for obs in pipeline.feed(image):
            truth = scene[obs.frame][1]
            if math.dist((obs.u, obs.v), truth.drone) <= MATCH_RADIUS:
                report.drone_frames.add(obs.frame)
                report.drone_labels[obs.label] += 1
                report.drone_ids.add(obs.track_id)
            elif math.dist((obs.u, obs.v), truth.bird) <= MATCH_RADIUS:
                report.bird_frames.add(obs.frame)
                report.bird_labels[obs.label] += 1
                report.bird_ids.add(obs.track_id)
            else:
                report.stray += 1
    return report


if __name__ == "__main__":
    result = evaluate()
    print(f"кадров для оценки: {result.frames}")
    print(f"дрон сопровождался: {len(result.drone_frames)}, метки: {dict(result.drone_labels)}")
    print(f"птица сопровождалась: {len(result.bird_frames)}, метки: {dict(result.bird_labels)}")
    print(f"треков на дрон: {len(result.drone_ids)}, на птицу: {len(result.bird_ids)}")
    print(f"ложных наблюдений: {result.stray}")
