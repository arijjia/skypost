"""Разметка Drone Detection Dataset (Хальмстадский университет) в CSV.

Разметка хранится объектом MATLAB `groundTruth` в файлах `*_LABELS.mat`.
Внутри — таблица `LabelData`: строка на кадр, столбец на класс, в ячейке
матрица N×4 рамок `[x, y, w, h]`, где (x, y) — левый верхний угол в
системе MATLAB с отсчётом от единицы.

Выгружаем в CSV со строками `frame,label,x,y,w,h`: кадр с нуля, координаты
с нуля (как в OpenCV), один объект на строку.

    uv run --group data python -m skypost_vision.halmstad data/halmstad/video_v data/halmstad/labels
"""

import csv
import sys
from dataclasses import dataclass
from pathlib import Path

import numpy as np

CLASSES = ("AIRPLANE", "BIRD", "DRONE", "HELICOPTER")
CSV_HEADER = ("frame", "label", "x", "y", "w", "h")


@dataclass(frozen=True)
class Box:
    """Рамка объекта на кадре, координаты в пикселях с нуля."""

    frame: int
    label: str
    x: float
    y: float
    w: float
    h: float


def positions(cell: np.ndarray) -> np.ndarray:
    """Матрица N×4 рамок из ячейки таблицы.

    Встречаются два формата: просто матрица N×4 и (в части файлов, с
    идентификаторами меток) структура с полем Position, где лежит та же
    матрица.
    """
    cell = np.asarray(cell)
    if cell.dtype.names and "Position" in cell.dtype.names:
        parts = [np.asarray(item["Position"], dtype=np.float64) for item in cell.ravel()]
        parts = [part.reshape(-1, 4) for part in parts if part.size]
        return np.vstack(parts) if parts else np.empty((0, 4))
    if cell.dtype == object:
        parts = [positions(item) for item in cell.ravel()]
        return np.vstack(parts) if parts else np.empty((0, 4))
    return np.asarray(cell, dtype=np.float64).reshape(-1, 4)


def boxes_from_label_data(label_data: np.ndarray) -> list[Box]:
    """Разобрать структурный массив LabelData (строка на кадр) в рамки."""
    boxes = []
    for frame, row in enumerate(label_data.ravel()):
        for label in CLASSES:
            if label not in label_data.dtype.names:
                continue
            for x, y, w, h in positions(row[label]):
                boxes.append(Box(frame, label.lower(), x - 1.0, y - 1.0, w, h))
    return boxes


def load_boxes(mat_path: Path) -> list[Box]:
    """Прочитать рамки из файла `*_LABELS.mat` (нужен пакет mat-io)."""
    import matio  # ставится группой зависимостей data, нужен только здесь

    ground_truth = matio.load_from_mat(str(mat_path))["gTruth"]
    payload = ground_truth.properties["any"].flat[0]
    return boxes_from_label_data(payload["LabelData"])


def write_csv(boxes: list[Box], path: Path) -> None:
    """Сохранить рамки в CSV."""
    with path.open("w", newline="", encoding="utf-8") as stream:
        writer = csv.writer(stream)
        writer.writerow(CSV_HEADER)
        for box in boxes:
            writer.writerow(
                (box.frame, box.label, f"{box.x:.2f}", f"{box.y:.2f}", f"{box.w:.2f}", f"{box.h:.2f}")
            )


def read_csv(path: Path) -> list[Box]:
    """Прочитать рамки из CSV, записанного `write_csv`."""
    with path.open(encoding="utf-8") as stream:
        return [
            Box(
                int(row["frame"]),
                row["label"],
                float(row["x"]),
                float(row["y"]),
                float(row["w"]),
                float(row["h"]),
            )
            for row in csv.DictReader(stream)
        ]


def convert_folder(source: Path, target: Path) -> int:
    """Выгрузить разметку всех роликов папки; вернуть число файлов."""
    target.mkdir(parents=True, exist_ok=True)
    count = 0
    for mat_path in sorted(source.glob("*_LABELS.mat")):
        name = mat_path.name.removesuffix("_LABELS.mat")
        write_csv(load_boxes(mat_path), target / f"{name}.csv")
        count += 1
    return count


if __name__ == "__main__":
    print(f"выгружено файлов: {convert_folder(Path(sys.argv[1]), Path(sys.argv[2]))}")
