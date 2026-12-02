"""إعدادات الخدمة: ملف JSON في مجلد بيانات المستخدم (لا في مجلد التثبيت).

- المجلد: %LOCALAPPDATA%\\AsbatScanner على ويندوز، و~/.config/asbat-scanner (0700) على لينكس،
  أو ASBAT_SCANNER_HOME للاختبارات.
- المنفذ ثابت على 127.0.0.1 فقط؛ لا خيار للاستماع على الشبكة.
- allowed_origins: المصادر الموثوقة الوحيدة المسموح لها بالطلب (مثل http://localhost:3000 أو عنوان النظام الرسمي).
- token_hashes: بصمة SHA-256 لرمز الاقتران لكل مصدر؛ الرمز نفسه لا يُخزَّن.
"""

import json
import os
import sys
import threading
from dataclasses import asdict, dataclass, field
from pathlib import Path

DEFAULT_PORT = 47115
HOST = "127.0.0.1"


def _default_home() -> str:
    if sys.platform == "win32":
        return os.path.join(os.environ.get("LOCALAPPDATA") or str(Path.home()), "AsbatScanner")
    # لينكس وغيره: $XDG_CONFIG_HOME/asbat-scanner أو ~/.config/asbat-scanner
    return os.path.join(os.environ.get("XDG_CONFIG_HOME") or os.path.join(str(Path.home()), ".config"), "asbat-scanner")


def home() -> Path:
    path = Path(os.environ.get("ASBAT_SCANNER_HOME") or _default_home())
    path.mkdir(parents=True, exist_ok=True)
    if sys.platform != "win32":
        # المجلد خاص بالمستخدم وحده (الإعدادات، والمفتاح، والصفحات المؤقتة)
        try:
            if path.stat().st_mode & 0o077:
                os.chmod(path, 0o700)
        except OSError:
            pass
    return path


@dataclass
class Settings:
    port: int = DEFAULT_PORT
    allowed_origins: list = field(default_factory=lambda: ["http://localhost:3000"])
    retention_hours: int = 24
    max_pages: int = 300
    mock: bool = False
    token_hashes: dict = field(default_factory=dict)


_lock = threading.Lock()


def path() -> Path:
    return home() / "config.json"


def load() -> Settings:
    file = path()
    if not file.exists():
        settings = Settings(mock=os.environ.get("ASBAT_SCANNER_MOCK") == "1")
        save(settings)
        return settings
    data = json.loads(file.read_text(encoding="utf-8"))
    known = {key: value for key, value in data.items() if key in Settings.__dataclass_fields__}
    settings = Settings(**known)
    if os.environ.get("ASBAT_SCANNER_MOCK") == "1":
        settings.mock = True
    settings.allowed_origins = [origin.rstrip("/") for origin in settings.allowed_origins if isinstance(origin, str)]
    return settings


def save(settings: Settings) -> None:
    with _lock:
        file = path()
        temp = file.with_suffix(".tmp")
        temp.write_text(json.dumps(asdict(settings), ensure_ascii=False, indent=2), encoding="utf-8")
        os.replace(temp, file)
