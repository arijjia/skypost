import threading
import time
from concurrent import futures

import grpc
import pytest

from skypost.v1 import observation_pb2 as pb
from skypost.v1 import observation_pb2_grpc as pb_grpc
from skypost_vision.pipeline import Observation
from skypost_vision.sink import GrpcSink, to_proto


class FakeAgent(pb_grpc.ObservationSinkServicer):
    """Поддельный агент узла: запоминает принятые наблюдения."""

    def __init__(self):
        self.received: list[pb.Observation] = []
        self.done = threading.Event()

    def Push(self, request_iterator, context):
        count = 0
        for message in request_iterator:
            self.received.append(message)
            count += 1
        self.done.set()
        return pb.PushSummary(accepted=count)


def start_server(agent, port=0):
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=2))
    pb_grpc.add_ObservationSinkServicer_to_server(agent, server)
    port = server.add_insecure_port(f"127.0.0.1:{port}")
    server.start()
    return server, port


def obs(label="drone", track_id=3):
    return Observation(frame=10, track_id=track_id, u=1.5, v=2.5, azimuth_deg=45.0, elevation_deg=20.0, label=label)


def test_to_proto_maps_classes():
    assert to_proto(obs("drone"), "p", 1).target_class == pb.TARGET_CLASS_DRONE
    assert to_proto(obs("bird"), "p", 1).target_class == pb.TARGET_CLASS_BIRD
    message = to_proto(obs("unknown"), "post-1", 1234)
    assert message.target_class == pb.TARGET_CLASS_UNKNOWN
    assert (message.post_id, message.time_unix_ms, message.local_track_id) == ("post-1", 1234, 3)
    assert (message.azimuth_deg, message.elevation_deg, message.u, message.v) == (45.0, 20.0, 1.5, 2.5)


def test_sink_streams_to_agent():
    agent = FakeAgent()
    server, port = start_server(agent)
    try:
        sink = GrpcSink(f"127.0.0.1:{port}", "post-7")
        sink.send(obs(), time_unix_ms=100)
        sink.send(obs("bird", 4))  # время — текущее
        sink.close()
        assert agent.done.wait(5)
        assert [m.local_track_id for m in agent.received] == [3, 4]
        assert agent.received[0].time_unix_ms == 100
        assert agent.received[1].time_unix_ms > 1_600_000_000_000
        assert sink.sent == 2
    finally:
        server.stop(None)


def test_sink_reconnects_when_agent_appears_later():
    agent = FakeAgent()
    probe, port = start_server(FakeAgent())  # занять свободный порт
    probe.stop(None).wait()
    sink = GrpcSink(f"127.0.0.1:{port}", "p", retry=0.05)
    sink.send(obs())
    time.sleep(0.2)  # агента ещё нет: поток падает и переоткрывается
    server, _ = start_server(agent, port)
    try:
        deadline = time.time() + 5
        while not agent.received and time.time() < deadline:
            sink.send(obs())
            time.sleep(0.05)
        assert agent.received, "после появления агента наблюдения не дошли"
        sink.close()
    finally:
        server.stop(None)


def test_queue_overflow_drops_oldest():
    sink = GrpcSink("127.0.0.1:1", "p", max_queue=2, retry=10)
    for index in range(5):
        sink.send(obs(track_id=index))
    assert sink.dropped >= 2
    sink._closed.set()
    sink._channel.close()


@pytest.mark.parametrize("label", ["drone", "bird", "unknown"])
def test_labels_roundtrip(label):
    assert to_proto(obs(label), "p", 0).local_track_id == 3
