from skypost.v1 import observation_pb2 as _observation_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class TrackState(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    TRACK_STATE_UNSPECIFIED: _ClassVar[TrackState]
    TRACK_STATE_TENTATIVE: _ClassVar[TrackState]
    TRACK_STATE_CONFIRMED: _ClassVar[TrackState]
    TRACK_STATE_LOST: _ClassVar[TrackState]

class AlertKind(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    ALERT_KIND_UNSPECIFIED: _ClassVar[AlertKind]
    ALERT_KIND_NEW_TARGET: _ClassVar[AlertKind]
    ALERT_KIND_ZONE_ENTRY: _ClassVar[AlertKind]
    ALERT_KIND_TARGET_LOST: _ClassVar[AlertKind]
TRACK_STATE_UNSPECIFIED: TrackState
TRACK_STATE_TENTATIVE: TrackState
TRACK_STATE_CONFIRMED: TrackState
TRACK_STATE_LOST: TrackState
ALERT_KIND_UNSPECIFIED: AlertKind
ALERT_KIND_NEW_TARGET: AlertKind
ALERT_KIND_ZONE_ENTRY: AlertKind
ALERT_KIND_TARGET_LOST: AlertKind

class TrackPoint(_message.Message):
    __slots__ = ("time_unix_ms", "latitude", "longitude", "altitude_m", "residual_m")
    TIME_UNIX_MS_FIELD_NUMBER: _ClassVar[int]
    LATITUDE_FIELD_NUMBER: _ClassVar[int]
    LONGITUDE_FIELD_NUMBER: _ClassVar[int]
    ALTITUDE_M_FIELD_NUMBER: _ClassVar[int]
    RESIDUAL_M_FIELD_NUMBER: _ClassVar[int]
    time_unix_ms: int
    latitude: float
    longitude: float
    altitude_m: float
    residual_m: float
    def __init__(self, time_unix_ms: _Optional[int] = ..., latitude: _Optional[float] = ..., longitude: _Optional[float] = ..., altitude_m: _Optional[float] = ..., residual_m: _Optional[float] = ...) -> None: ...

class Track(_message.Message):
    __slots__ = ("id", "state", "target_class", "last", "speed_mps", "first_seen_unix_ms", "post_ids", "points")
    ID_FIELD_NUMBER: _ClassVar[int]
    STATE_FIELD_NUMBER: _ClassVar[int]
    TARGET_CLASS_FIELD_NUMBER: _ClassVar[int]
    LAST_FIELD_NUMBER: _ClassVar[int]
    SPEED_MPS_FIELD_NUMBER: _ClassVar[int]
    FIRST_SEEN_UNIX_MS_FIELD_NUMBER: _ClassVar[int]
    POST_IDS_FIELD_NUMBER: _ClassVar[int]
    POINTS_FIELD_NUMBER: _ClassVar[int]
    id: str
    state: TrackState
    target_class: _observation_pb2.TargetClass
    last: TrackPoint
    speed_mps: float
    first_seen_unix_ms: int
    post_ids: _containers.RepeatedScalarFieldContainer[str]
    points: _containers.RepeatedCompositeFieldContainer[TrackPoint]
    def __init__(self, id: _Optional[str] = ..., state: _Optional[_Union[TrackState, str]] = ..., target_class: _Optional[_Union[_observation_pb2.TargetClass, str]] = ..., last: _Optional[_Union[TrackPoint, _Mapping]] = ..., speed_mps: _Optional[float] = ..., first_seen_unix_ms: _Optional[int] = ..., post_ids: _Optional[_Iterable[str]] = ..., points: _Optional[_Iterable[_Union[TrackPoint, _Mapping]]] = ...) -> None: ...

class ListActiveTracksRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ListActiveTracksResponse(_message.Message):
    __slots__ = ("tracks",)
    TRACKS_FIELD_NUMBER: _ClassVar[int]
    tracks: _containers.RepeatedCompositeFieldContainer[Track]
    def __init__(self, tracks: _Optional[_Iterable[_Union[Track, _Mapping]]] = ...) -> None: ...

class GetTrackRequest(_message.Message):
    __slots__ = ("id",)
    ID_FIELD_NUMBER: _ClassVar[int]
    id: str
    def __init__(self, id: _Optional[str] = ...) -> None: ...

class Alert(_message.Message):
    __slots__ = ("id", "kind", "track_id", "time_unix_ms", "position", "target_class", "zone", "message")
    ID_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    TRACK_ID_FIELD_NUMBER: _ClassVar[int]
    TIME_UNIX_MS_FIELD_NUMBER: _ClassVar[int]
    POSITION_FIELD_NUMBER: _ClassVar[int]
    TARGET_CLASS_FIELD_NUMBER: _ClassVar[int]
    ZONE_FIELD_NUMBER: _ClassVar[int]
    MESSAGE_FIELD_NUMBER: _ClassVar[int]
    id: str
    kind: AlertKind
    track_id: str
    time_unix_ms: int
    position: TrackPoint
    target_class: _observation_pb2.TargetClass
    zone: str
    message: str
    def __init__(self, id: _Optional[str] = ..., kind: _Optional[_Union[AlertKind, str]] = ..., track_id: _Optional[str] = ..., time_unix_ms: _Optional[int] = ..., position: _Optional[_Union[TrackPoint, _Mapping]] = ..., target_class: _Optional[_Union[_observation_pb2.TargetClass, str]] = ..., zone: _Optional[str] = ..., message: _Optional[str] = ...) -> None: ...
