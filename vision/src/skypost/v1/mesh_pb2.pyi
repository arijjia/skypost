from skypost.v1 import observation_pb2 as _observation_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class Neighbor(_message.Message):
    __slots__ = ("node_id", "gateway", "last_seen_unix_ms", "received")
    NODE_ID_FIELD_NUMBER: _ClassVar[int]
    GATEWAY_FIELD_NUMBER: _ClassVar[int]
    LAST_SEEN_UNIX_MS_FIELD_NUMBER: _ClassVar[int]
    RECEIVED_FIELD_NUMBER: _ClassVar[int]
    node_id: str
    gateway: bool
    last_seen_unix_ms: int
    received: int
    def __init__(self, node_id: _Optional[str] = ..., gateway: _Optional[bool] = ..., last_seen_unix_ms: _Optional[int] = ..., received: _Optional[int] = ...) -> None: ...

class NodeStatus(_message.Message):
    __slots__ = ("post_id", "time_unix_ms", "gateway", "neighbors", "originated", "forwarded", "duplicates")
    POST_ID_FIELD_NUMBER: _ClassVar[int]
    TIME_UNIX_MS_FIELD_NUMBER: _ClassVar[int]
    GATEWAY_FIELD_NUMBER: _ClassVar[int]
    NEIGHBORS_FIELD_NUMBER: _ClassVar[int]
    ORIGINATED_FIELD_NUMBER: _ClassVar[int]
    FORWARDED_FIELD_NUMBER: _ClassVar[int]
    DUPLICATES_FIELD_NUMBER: _ClassVar[int]
    post_id: str
    time_unix_ms: int
    gateway: bool
    neighbors: _containers.RepeatedCompositeFieldContainer[Neighbor]
    originated: int
    forwarded: int
    duplicates: int
    def __init__(self, post_id: _Optional[str] = ..., time_unix_ms: _Optional[int] = ..., gateway: _Optional[bool] = ..., neighbors: _Optional[_Iterable[_Union[Neighbor, _Mapping]]] = ..., originated: _Optional[int] = ..., forwarded: _Optional[int] = ..., duplicates: _Optional[int] = ...) -> None: ...

class MeshPayload(_message.Message):
    __slots__ = ("observation", "status")
    OBSERVATION_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    observation: _observation_pb2.Observation
    status: NodeStatus
    def __init__(self, observation: _Optional[_Union[_observation_pb2.Observation, _Mapping]] = ..., status: _Optional[_Union[NodeStatus, _Mapping]] = ...) -> None: ...

class MeshPacket(_message.Message):
    __slots__ = ("kind", "gateway", "origin", "seq", "ttl", "payload")
    class Kind(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
        __slots__ = ()
        KIND_UNSPECIFIED: _ClassVar[MeshPacket.Kind]
        KIND_HELLO: _ClassVar[MeshPacket.Kind]
        KIND_DATA: _ClassVar[MeshPacket.Kind]
    KIND_UNSPECIFIED: MeshPacket.Kind
    KIND_HELLO: MeshPacket.Kind
    KIND_DATA: MeshPacket.Kind
    KIND_FIELD_NUMBER: _ClassVar[int]
    FROM_FIELD_NUMBER: _ClassVar[int]
    GATEWAY_FIELD_NUMBER: _ClassVar[int]
    ORIGIN_FIELD_NUMBER: _ClassVar[int]
    SEQ_FIELD_NUMBER: _ClassVar[int]
    TTL_FIELD_NUMBER: _ClassVar[int]
    PAYLOAD_FIELD_NUMBER: _ClassVar[int]
    kind: MeshPacket.Kind
    gateway: bool
    origin: str
    seq: int
    ttl: int
    payload: bytes
    def __init__(self, kind: _Optional[_Union[MeshPacket.Kind, str]] = ..., gateway: _Optional[bool] = ..., origin: _Optional[str] = ..., seq: _Optional[int] = ..., ttl: _Optional[int] = ..., payload: _Optional[bytes] = ..., **kwargs) -> None: ...
