"""Оценка конвейера на роликах Drone Detection Dataset по разметке.

Для каждого ролика считаем:

- **покрытие** — доля размеченных кадров, на которых хотя бы одно наблюдение
  попало в рамку цели (рамка расширяется на `margin` пикселей: центр
  маленькой птицы и центр пятна разности могут разойтись на пару пикселей);
- **ложные треки** — треки, у которых больше половины наблюдений не попали
  ни в одну рамку;
- **треков на цель** — сколько разных треков сопровождали цель; 1 — без
  разрывов, больше — трек рвался и начинался заново;
- **метки** — как конвейер называл цель (drone / bird / unknown) на кадрах,
  где он её сопровождал.

    uv run python -m skypost_vision.evaluate_real data/halmstad/video_v data/halmstad/labels
"""

import argparse
import sys
from collections import Counter, defaultdict
from concurrent.futures import ProcessPoolExecutor
from dataclasses import dataclass, field
from pathlib import Path

import cv2

from skypost_vision.geometry import Camera
from skypost_vision.halmstad import Box, read_csv
from skypost_vision.pipeline import Observation, Pipeline

CLASS_ORDER = ("drone", "bird", "airplane", "helicopter")


@dataclass
class VideoScore:
    """Метрики одного ролика."""

    name: str
    target: str  # класс ролика по имени файла: drone, bird, ...
    labelled_frames: int = 0  # кадров с разметкой, доступных конвейеру
    covered_frames: int = 0  # из них цель сопровождалась
    tracks: int = 0  # всего подтверждённых треков
    false_tracks: int = 0
    target_tracks: int = 0  # треков, сопровождавших цель
    labels: Counter[str] = field(default_factory=Counter)  # метки на цели

    @property
    def coverage(self) -> float:
        return self.covered_frames / self.labelled_frames if self.labelled_frames else 0.0


def target_class(name: str) -> str:
    """Класс ролика по имени: V_DRONE_001 → drone."""
    return name.split("_")[1].lower()


def inside(obs: Observation, box: Box, margin: float) -> bool:
    """Попадает ли наблюдение в рамку, расширенную на margin."""
    return (
        box.x - margin <= obs.u <= box.x + box.w + margin
        and box.y - margin <= obs.v <= box.y + box.h + margin
    )


def score(
    name: str,
    observations: list[Observation],
    boxes: list[Box],
    first_frame: int,
    last_frame: int,
    margin: float = 10.0,
) -> VideoScore:
    """Сравнить наблюдения с разметкой на кадрах [first_frame, last_frame]."""
    result = VideoScore(name, target_class(name))
    by_frame: dict[int, list[Box]] = defaultdict(list)
    for box in boxes:
        if first_frame <= box.frame <= last_frame:
            by_frame[box.frame].append(box)
    result.labelled_frames = len(by_frame)

    hits_per_track: Counter[int] = Counter()
    total_per_track: Counter[int] = Counter()
    covered = set()
    for obs in observations:
        total_per_track[obs.track_id] += 1
        if any(inside(obs, box, margin) for box in by_frame.get(obs.frame, ())):
            hits_per_track[obs.track_id] += 1
            covered.add(obs.frame)
            result.labels[obs.label] += 1

    result.covered_frames = len(covered)
    result.tracks = len(total_per_track)
    result.target_tracks = len(hits_per_track)
    result.false_tracks = sum(
        1 for track, total in total_per_track.items() if hits_per_track[track] * 2 < total
    )
    return result


def run_video(video: Path, labels: Path, gap: int = 5, use_sky_mask: bool = True) -> VideoScore:
    """Прогнать ролик через конвейер и оценить по его CSV-разметке."""
    capture = cv2.VideoCapture(str(video))
    width = int(capture.get(cv2.CAP_PROP_FRAME_WIDTH))
    height = int(capture.get(cv2.CAP_PROP_FRAME_HEIGHT))
    pipeline = Pipeline(Camera.from_fov(width, height, 60.0), gap=gap, use_sky_mask=use_sky_mask)
    observations: list[Observation] = []
    frames = 0
    while True:
        ok, image = capture.read()
        if not ok:
            break
        frames += 1
        observations.extend(pipeline.feed(image))
    capture.release()
    # Конвейер выдаёт кадры gap .. frames-1-gap: края без соседей не оцениваем.
    return score(video.stem, observations, read_csv(labels), gap, frames - 1 - gap)


@dataclass
class ClassSummary:
    """Метрики, сведённые по классу роликов."""

    target: str
    videos: int = 0
    labelled_frames: int = 0
    covered_frames: int = 0
    false_tracks: int = 0
    target_tracks: int = 0
    tracked_videos: int = 0  # роликов, где цель хоть раз сопровождалась
    labels: Counter[str] = field(default_factory=Counter)

    @property
    def coverage(self) -> float:
        return self.covered_frames / self.labelled_frames if self.labelled_frames else 0.0

    @property
    def tracks_per_target(self) -> float:
        return self.target_tracks / self.tracked_videos if self.tracked_videos else 0.0

    @property
    def false_per_video(self) -> float:
        return self.false_tracks / self.videos if self.videos else 0.0

    def label_share(self, label: str) -> float:
        total = sum(self.labels.values())
        return self.labels[label] / total if total else 0.0


def summarize(scores: list[VideoScore]) -> list[ClassSummary]:
    """Свести метрики роликов по классам."""
    summaries: dict[str, ClassSummary] = {}
    for item in scores:
        summary = summaries.setdefault(item.target, ClassSummary(item.target))
        summary.videos += 1
        summary.labelled_frames += item.labelled_frames
        summary.covered_frames += item.covered_frames
        summary.false_tracks += item.false_tracks
        summary.target_tracks += item.target_tracks
        summary.tracked_videos += item.target_tracks > 0
        summary.labels.update(item.labels)
    order = {name: index for index, name in enumerate(CLASS_ORDER)}
    return sorted(summaries.values(), key=lambda s: order.get(s.target, len(order)))


def markdown_table(summaries: list[ClassSummary]) -> str:
    """Таблица метрик по классам в Markdown."""
    lines = [
        "| Класс | Роликов | Покрытие | Ложных треков на ролик | Треков на цель | drone | bird | unknown |",
        "|---|---|---|---|---|---|---|---|",
    ]
    for s in summaries:
        lines.append(
            f"| {s.target} | {s.videos} | {s.coverage:.0%} | {s.false_per_video:.1f} "
            f"| {s.tracks_per_target:.1f} | {s.label_share('drone'):.0%} "
            f"| {s.label_share('bird'):.0%} | {s.label_share('unknown'):.0%} |"
        )
    return "\n".join(lines)


def _job(args: tuple[Path, Path, bool]) -> VideoScore:
    return run_video(args[0], args[1], use_sky_mask=args[2])


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(prog="evaluate_real")
    parser.add_argument("videos", type=Path, help="папка с роликами V_*.mp4")
    parser.add_argument("labels", type=Path, help="папка с CSV-разметкой")
    parser.add_argument("--only", default="", help="подстрока имени ролика, напр. DRONE")
    parser.add_argument("--limit", type=int, default=0, help="не больше N роликов на класс")
    parser.add_argument("--no-sky-mask", action="store_true")
    parser.add_argument("--workers", type=int, default=0)
    args = parser.parse_args(argv)

    per_class: Counter[str] = Counter()
    jobs = []
    for video in sorted(args.videos.glob("V_*.mp4")):
        labels = args.labels / f"{video.stem}.csv"
        if args.only not in video.stem or not labels.exists():
            continue
        target = target_class(video.stem)
        if args.limit and per_class[target] >= args.limit:
            continue
        per_class[target] += 1
        jobs.append((video, labels, not args.no_sky_mask))

    with ProcessPoolExecutor(max_workers=args.workers or None) as pool:
        scores = list(pool.map(_job, jobs))
    for item in scores:
        print(
            f"{item.name}: покрытие {item.coverage:.0%}, треков {item.tracks}, "
            f"ложных {item.false_tracks}, на цель {item.target_tracks}, метки {dict(item.labels)}",
            file=sys.stderr,
        )
    print(markdown_table(summarize(scores)))


if __name__ == "__main__":
    main()
