import numpy as np

from skypost_vision.halmstad import Box, boxes_from_label_data, convert_folder, positions, read_csv, write_csv


def label_data(rows):
    """Структурный массив как у LabelData: строка на кадр, столбец на класс."""
    dtype = [("DRONE", object), ("BIRD", object)]
    data = np.empty(len(rows), dtype=dtype)
    for index, (drone, bird) in enumerate(rows):
        data[index]["DRONE"] = drone
        data[index]["BIRD"] = bird
    return data


def test_positions_plain_matrix():
    assert positions(np.array([1, 2, 3, 4])).shape == (1, 4)
    assert positions(np.empty((0, 0))).shape == (0, 4)


def test_positions_struct_with_position_field():
    cell = np.empty(2, dtype=[("Position", object)])
    cell[0]["Position"] = np.array([1.0, 2.0, 3.0, 4.0])
    cell[1]["Position"] = np.empty(0)
    assert positions(cell).tolist() == [[1.0, 2.0, 3.0, 4.0]]


def test_positions_nested_object_cells():
    cell = np.empty(2, dtype=object)
    cell[0] = np.array([[1, 2, 3, 4], [5, 6, 7, 8]])
    cell[1] = np.empty((0, 4))
    assert positions(cell).shape == (2, 4)
    assert positions(np.empty(0, dtype=object)).shape == (0, 4)


def test_boxes_shift_to_zero_based_and_lowercase():
    data = label_data([(np.array([11.0, 21.0, 5.0, 6.0]), np.empty((0, 4))), (np.empty((0, 4)), np.array([1.0, 1.0, 2.0, 2.0]))])
    assert boxes_from_label_data(data) == [
        Box(0, "drone", 10.0, 20.0, 5.0, 6.0),
        Box(1, "bird", 0.0, 0.0, 2.0, 2.0),
    ]


def test_csv_round_trip(tmp_path):
    boxes = [Box(0, "drone", 1.5, 2.25, 3.0, 4.0), Box(7, "bird", 0.0, 0.0, 1.0, 1.0)]
    path = tmp_path / "v.csv"
    write_csv(boxes, path)
    assert path.read_text().splitlines()[0] == "frame,label,x,y,w,h"
    assert read_csv(path) == boxes


def test_convert_folder(tmp_path, monkeypatch):
    import skypost_vision.halmstad as halmstad

    (tmp_path / "V_DRONE_001_LABELS.mat").touch()
    (tmp_path / "V_DRONE_001.mp4").touch()
    monkeypatch.setattr(halmstad, "load_boxes", lambda path: [Box(0, "drone", 0, 0, 1, 1)])
    assert convert_folder(tmp_path, tmp_path / "labels") == 1
    assert read_csv(tmp_path / "labels" / "V_DRONE_001.csv") == [Box(0, "drone", 0, 0, 1, 1)]
