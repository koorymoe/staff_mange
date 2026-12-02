"""العقد الموحّد لكل موصل سكنر. الواجهة والجلسات لا تعرف إلا هذا العقد، فإضافة TWAIN أو غيره = موصل جديد فقط.

موصل جديد:
  1) صنف يرث Connector ويطبّق available() وdevices() وcapabilities() وscan().
  2) يُسجَّل في connectors/__init__.py (REGISTRY).
  3) يحوّل أخطاء الجهاز إلى ScanError بأحد الرموز أدناه، ولا يُرجع إلا بايتات JPEG.
"""

from dataclasses import asdict, dataclass, field

# رموز الأخطاء الموحّدة التي تعرضها الواجهة برسائل عربية.
NO_DEVICE = "NO_DEVICE"
UNSUPPORTED = "UNSUPPORTED"
BUSY = "BUSY"
PAPER_JAM = "PAPER_JAM"
NO_PAPER = "NO_PAPER"
OFFLINE = "OFFLINE"
SCAN_FAILED = "SCAN_FAILED"
CANCELLED = "CANCELLED"


class ScanError(Exception):
    def __init__(self, code: str, message: str = "", pages=None):
        super().__init__(message or code)
        self.code = code
        self.pages = pages or []  # الصفحات التي مُسحت قبل الخطأ (مثل انحشار بعد صفحتين)


@dataclass
class Device:
    id: str          # "<connector>:<معرّف الجهاز عند الموصل>"
    name: str
    connector: str
    manufacturer: str = ""


@dataclass
class Capabilities:
    resolutions: list = field(default_factory=lambda: [150, 200, 300])
    colors: list = field(default_factory=lambda: ["color", "gray", "bw"])
    papers: list = field(default_factory=lambda: ["A4"])
    flatbed: bool = True
    adf: bool = False
    duplex: bool = False

    def as_dict(self):
        return asdict(self)


@dataclass
class ScanSettings:
    dpi: int = 200
    color: str = "gray"
    paper: str = "A4"
    source: str = "flatbed"  # flatbed | adf
    duplex: bool = False

    @classmethod
    def checked(cls, raw: dict, caps: Capabilities):
        """يقبل فقط ما أبلغ عنه الجهاز؛ وإلا UNSUPPORTED."""
        raw = raw or {}
        allowed = {"dpi", "color", "paper", "source", "duplex"}
        if set(raw) - allowed:
            raise ScanError(UNSUPPORTED, "unknown setting")
        settings = cls(**{key: raw[key] for key in raw})
        if settings.dpi not in caps.resolutions or settings.color not in caps.colors or settings.paper not in caps.papers:
            raise ScanError(UNSUPPORTED, "setting not offered by the device")
        if settings.source not in ("flatbed", "adf") or (settings.source == "adf" and not caps.adf) or (settings.source == "flatbed" and not caps.flatbed):
            raise ScanError(UNSUPPORTED, "source not offered by the device")
        if settings.duplex and not (caps.duplex and settings.source == "adf"):
            raise ScanError(UNSUPPORTED, "duplex not offered")
        return settings


class Connector:
    name = "base"

    def available(self) -> bool:
        raise NotImplementedError

    def devices(self) -> list:
        raise NotImplementedError

    def capabilities(self, device_id: str) -> Capabilities:
        raise NotImplementedError

    def scan(self, device_id: str, settings: ScanSettings) -> list:
        """يعيد قائمة صور JPEG (bytes). من المسطح: صفحة واحدة. من المغذي: حتى نفاد الورق."""
        raise NotImplementedError
