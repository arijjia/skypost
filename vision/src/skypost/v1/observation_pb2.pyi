from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class TargetClass(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    TARGET_CLASS_UNSPECIFIED: _ClassVar[TargetClass]
    TARGET_CLASS_UNKNOWN: _ClassVar[TargetClass]
    TARGET_CLASS_DRONE: _ClassVar[TargetClass]
    TARGET_CLASS_BIRD: _ClassVar[TargetClass]
TARGET_CLASS_UNSPECIFIED: TargetClass
TARGET_CLASS_UNKNOWN: TargetClass
TARGET_CLASS_DRONE: TargetClass
TARGET_CLASS_BIRD: TargetClass

class Observation(_message.Message):
    __slots__ = ("post_id", "seq", "time_unix_ms", "azimuth_deg", "elevation_deg", "target_class", "local_track_id", "u", "v")
    POST_ID_FIELD_NUMBER: _ClassVar[int]
    SEQ_FIELD_NUMBER: _ClassVar[int]
    TIME_UNIX_MS_FIELD_NUMBER: _ClassVar[int]
    AZIMUTH_DEG_FIELD_NUMBER: _ClassVar[int]
    ELEVATION_DEG_FIELD_NUMBER: _ClassVar[int]
    TARGET_CLASS_FIELD_NUMBER: _ClassVar[int]
    LOCAL_TRACK_ID_FIELD_NUMBER: _ClassVar[int]
    U_FIELD_NUMBER: _ClassVar[int]
    V_FIELD_NUMBER: _ClassVar[int]
    post_id: str
    seq: int
    time_unix_ms: int
    azimuth_deg: float
    elevation_deg: float
    target_class: TargetClass
    local_track_id: int
    u: float
    v: float
    def __init__(self, post_id: _Optional[str] = ..., seq: _Optional[int] = ..., time_unix_ms: _Optional[int] = ..., azimuth_deg: _Optional[float] = ..., elevation_deg: _Optional[float] = ..., target_class: _Optional[_Union[TargetClass, str]] = ..., local_track_id: _Optional[int] = ..., u: _Optional[float] = ..., v: _Optional[float] = ...) -> None: ...

class PushSummary(_message.Message):
    __slots__ = ("accepted",)
    ACCEPTED_FIELD_NUMBER: _ClassVar[int]
    accepted: int
    def __init__(self, accepted: _Optional[int] = ...) -> None: ...
