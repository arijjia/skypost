"""Отправка наблюдений агенту своего поста по gRPC (ObservationSink.Push).

Модуль зрения держит один клиентский поток на всё время работы. Если агент
недоступен, поток переоткрывается раз в секунду; наблюдения, накопившиеся
сверх размера очереди, отбрасываются (старые наблюдения цели бесполезны,
важны свежие).
"""

import queue
import threading
import time
from collections.abc import Iterator

import grpc

from skypost.v1 import observation_pb2 as pb
from skypost.v1 import observation_pb2_grpc as pb_grpc
from skypost_vision.pipeline import Observation
from skypost_vision.track import LABEL_BIRD, LABEL_DRONE

CLASSES = {LABEL_DRONE: pb.TARGET_CLASS_DRONE, LABEL_BIRD: pb.TARGET_CLASS_BIRD}
_STOP = object()


def to_proto(obs: Observation, post_id: str, time_unix_ms: int) -> pb.Observation:
    """Наблюдение конвейера → сообщение proto."""
    return pb.Observation(
        post_id=post_id,
        time_unix_ms=time_unix_ms,
        azimuth_deg=obs.azimuth_deg,
        elevation_deg=obs.elevation_deg,
        target_class=CLASSES.get(obs.label, pb.TARGET_CLASS_UNKNOWN),
        local_track_id=obs.track_id,
        u=obs.u,
        v=obs.v,
    )


class GrpcSink:
    """Клиентский поток наблюдений к агенту узла."""

    def __init__(self, target: str, post_id: str = "", max_queue: int = 1000, retry: float = 1.0):
        self.post_id = post_id
        self.retry = retry
        self.sent = 0  # наблюдений, переданных в поток
        self.dropped = 0  # отброшено из-за переполнения очереди
        self._queue: queue.Queue = queue.Queue(maxsize=max_queue)
        self._channel = grpc.insecure_channel(target)
        self._stub = pb_grpc.ObservationSinkStub(self._channel)
        self._closed = threading.Event()
        self._thread = threading.Thread(target=self._run, name="grpc-sink", daemon=True)
        self._thread.start()

    def send(self, obs: Observation, time_unix_ms: int | None = None) -> None:
        """Поставить наблюдение в очередь на отправку (не блокирует)."""
        if time_unix_ms is None:
            time_unix_ms = int(time.time() * 1000)
        message = to_proto(obs, self.post_id, time_unix_ms)
        while True:
            try:
                self._queue.put_nowait(message)
                return
            except queue.Full:
                try:
                    self._queue.get_nowait()
                    self.dropped += 1
                except queue.Empty:
                    pass

    def close(self, timeout: float = 5.0) -> None:
        """Дождаться отправки очереди и закрыть соединение."""
        self._closed.set()
        self._queue.put(_STOP)
        self._thread.join(timeout)
        self._channel.close()

    def _messages(self) -> Iterator[pb.Observation]:
        while True:
            item = self._queue.get()
            if item is _STOP:
                return
            self.sent += 1
            yield item

    def _run(self) -> None:
        while True:
            try:
                self._stub.Push(self._messages())
                return  # очередь закрыта, поток завершён штатно
            except grpc.RpcError:
                if self._closed.is_set():
                    return
                time.sleep(self.retry)
