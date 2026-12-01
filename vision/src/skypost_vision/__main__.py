"""Запуск из командной строки.

    python -m skypost_vision synth out/synth.mp4
    python -m skypost_vision run out/synth.mp4 --video out/annotated.mp4 --events out/events.jsonl
"""

import argparse
import json
from dataclasses import asdict
from pathlib import Path

import cv2

from skypost_vision import synth
from skypost_vision.geometry import Camera
from skypost_vision.pipeline import Observation, Pipeline
from skypost_vision.track import LABEL_BIRD, LABEL_DRONE

FOURCC = cv2.VideoWriter.fourcc(*"mp4v")
COLORS = {LABEL_DRONE: (0, 0, 255), LABEL_BIRD: (0, 200, 0)}  # BGR
DEFAULT_COLOR = (0, 200, 255)


def write_synth(path: Path, frames: int, fps: float) -> None:
    """Сохранить синтетическую сцену в видеофайл."""
    path.parent.mkdir(parents=True, exist_ok=True)
    writer = None
    for image, _ in synth.generate(frames):
        if writer is None:
            height, width = image.shape[:2]
            writer = cv2.VideoWriter(str(path), FOURCC, fps, (width, height))
        writer.write(image)
    if writer is not None:
        writer.release()


def draw(image, observations: list[Observation]) -> None:
    """Нарисовать рамки и подписи целей на кадре."""
    for obs in observations:
        color = COLORS.get(obs.label, DEFAULT_COLOR)
        center = (round(obs.u), round(obs.v))
        cv2.rectangle(
            image, (center[0] - 12, center[1] - 12), (center[0] + 12, center[1] + 12), color, 1
        )
        text = f"#{obs.track_id} {obs.label} az{obs.azimuth_deg:.1f} el{obs.elevation_deg:.1f}"
        cv2.putText(
            image, text, (center[0] + 15, center[1]), cv2.FONT_HERSHEY_SIMPLEX, 0.4, color, 1
        )


def run(args: argparse.Namespace) -> int:
    """Прогнать видео через конвейер; вернуть число наблюдений."""
    capture = cv2.VideoCapture(str(args.input))
    if not capture.isOpened():
        raise SystemExit(f"не удалось открыть видео: {args.input}")
    width = int(capture.get(cv2.CAP_PROP_FRAME_WIDTH))
    height = int(capture.get(cv2.CAP_PROP_FRAME_HEIGHT))
    fps = capture.get(cv2.CAP_PROP_FPS) or 25.0

    camera = Camera.from_fov(width, height, args.hfov, args.azimuth, args.elevation)
    pipeline = Pipeline(camera, gap=args.gap, use_sky_mask=not args.no_sky_mask)

    writer = None
    if args.video:
        args.video.parent.mkdir(parents=True, exist_ok=True)
        writer = cv2.VideoWriter(str(args.video), FOURCC, fps, (width, height))
    events = None
    if args.events:
        args.events.parent.mkdir(parents=True, exist_ok=True)
        events = args.events.open("w", encoding="utf-8")

    total = 0
    delayed = []  # кадры, ожидающие своих наблюдений (задержка gap кадров)
    while True:
        ok, image = capture.read()
        if not ok:
            break
        delayed.append(image)
        observations = pipeline.feed(image)
        total += len(observations)
        if events:
            for obs in observations:
                events.write(json.dumps(asdict(obs)) + "\n")
        if len(delayed) > args.gap:
            shown = delayed.pop(0)
            draw(shown, observations)
            if writer:
                writer.write(shown)

    capture.release()
    if writer:
        writer.release()
    if events:
        events.close()
    return total


def main() -> None:
    parser = argparse.ArgumentParser(prog="skypost_vision")
    commands = parser.add_subparsers(dest="command", required=True)

    synth_cmd = commands.add_parser("synth", help="сгенерировать синтетическое видео")
    synth_cmd.add_argument("output", type=Path)
    synth_cmd.add_argument("--frames", type=int, default=200)
    synth_cmd.add_argument("--fps", type=float, default=25.0)

    run_cmd = commands.add_parser("run", help="обработать видео")
    run_cmd.add_argument("input", type=Path)
    run_cmd.add_argument("--video", type=Path, help="куда сохранить видео с разметкой")
    run_cmd.add_argument("--events", type=Path, help="куда сохранить наблюдения (JSON Lines)")
    run_cmd.add_argument("--hfov", type=float, default=60.0, help="горизонтальный угол обзора, °")
    run_cmd.add_argument("--azimuth", type=float, default=0.0, help="азимут оси камеры, °")
    run_cmd.add_argument("--elevation", type=float, default=30.0, help="угол места оси камеры, °")
    run_cmd.add_argument("--gap", type=int, default=5, help="шаг трёхкадровой разности, кадров")
    run_cmd.add_argument(
        "--no-sky-mask", action="store_true", help="не отбрасывать цели вне неба"
    )

    args = parser.parse_args()
    if args.command == "synth":
        write_synth(args.output, args.frames, args.fps)
        print(f"видео сохранено: {args.output}")
    else:
        print(f"наблюдений: {run(args)}")


if __name__ == "__main__":
    main()
