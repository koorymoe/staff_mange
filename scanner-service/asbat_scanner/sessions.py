"""جلسات المسح: صفحات مؤقتة مشفّرة على قرص المستخدم، تبقى عند انقطاع الاتصال وتُحذف عند الإرفاق أو الإلغاء
أو تلقائياً بعد retention_hours (24 افتراضياً).

- كل جلسة مجلد باسم عشوائي داخل sessions/؛ كل صفحة ملف .bin مشفّر (DPAPI على ويندوز، وAES-GCM على لينكس)؛ meta.json يحمل الترتيب والتدوير فقط.
- المعرّفات من token_urlsafe ويُتحقق من شكلها قبل أي وصول للقرص، فلا يمكن طلب مسار خارج مجلد الجلسات.
"""

import json
import os
import re
import secrets
import shutil
import threading
import time
from pathlib import Path

from . import protect

ID = re.compile(r"^[A-Za-z0-9_-]{16,64}$")


class SessionNotFound(KeyError):
    pass


class SessionStore:
    def __init__(self, root: Path, retention_hours: int = 24, max_pages: int = 300):
        self.root = root / "sessions"
        self.root.mkdir(parents=True, exist_ok=True)
        self.retention = retention_hours * 3600
        self.max_pages = max_pages
        self._lock = threading.RLock()

    # --- أدوات ---
    def _dir(self, sid: str) -> Path:
        if not isinstance(sid, str) or not ID.match(sid):
            raise SessionNotFound(sid)
        path = self.root / sid
        if not (path / "meta.json").exists():
            raise SessionNotFound(sid)
        return path

    def _meta(self, sid):
        return json.loads((self._dir(sid) / "meta.json").read_text(encoding="utf-8"))

    def _write(self, sid, meta):
        path = self._dir(sid) / "meta.json"
        temp = path.with_suffix(".tmp")
        temp.write_text(json.dumps(meta), encoding="utf-8")
        os.replace(temp, path)

    # --- دورة الجلسة ---
    def create(self, device: str, settings: dict, model: str = "") -> dict:
        sid = secrets.token_urlsafe(18)
        with self._lock:
            path = self.root / sid
            path.mkdir()
            meta = {"id": sid, "device": device, "model": model[:80], "settings": settings, "pages": [], "created": time.time()}
            (path / "meta.json").write_text(json.dumps(meta), encoding="utf-8")
        return meta

    def get(self, sid):
        with self._lock:
            return self._meta(sid)

    def add_pages(self, sid, images, *, replace: str | None = None):
        with self._lock:
            meta = self._meta(sid)
            if len(meta["pages"]) + len(images) - (1 if replace else 0) > self.max_pages:
                raise ValueError("too many pages")
            new = []
            for data in images:
                pid = secrets.token_urlsafe(12)
                (self._dir(sid) / f"{pid}.bin").write_bytes(protect.protect(data))
                new.append({"id": pid, "rotation": 0})
            if replace:
                index = next((i for i, page in enumerate(meta["pages"]) if page["id"] == replace), None)
                if index is None:
                    raise SessionNotFound(replace)
                self._remove_file(sid, replace)
                meta["pages"][index:index + 1] = new
            else:
                meta["pages"].extend(new)
            self._write(sid, meta)
            return meta

    def image(self, sid, pid) -> bytes:
        with self._lock:
            meta = self._meta(sid)
            if not any(page["id"] == pid for page in meta["pages"]):
                raise SessionNotFound(pid)
            return protect.unprotect((self._dir(sid) / f"{pid}.bin").read_bytes())

    def arrange(self, sid, *, order=None, rotate=None):
        with self._lock:
            meta = self._meta(sid)
            pages = {page["id"]: page for page in meta["pages"]}
            if order is not None:
                if sorted(order) != sorted(pages):
                    raise ValueError("order must list every page once")
                meta["pages"] = [pages[pid] for pid in order]
            for pid, degrees in (rotate or {}).items():
                if pid not in pages or degrees not in (0, 90, 180, 270):
                    raise ValueError("bad rotation")
                pages[pid]["rotation"] = degrees
            self._write(sid, meta)
            return meta

    def remove_page(self, sid, pid):
        with self._lock:
            meta = self._meta(sid)
            if not any(page["id"] == pid for page in meta["pages"]):
                raise SessionNotFound(pid)
            meta["pages"] = [page for page in meta["pages"] if page["id"] != pid]
            self._remove_file(sid, pid)
            self._write(sid, meta)
            return meta

    def ordered_images(self, sid):
        meta = self.get(sid)
        return meta, [(self.image(sid, page["id"]), page["rotation"]) for page in meta["pages"]]

    def discard(self, sid):
        with self._lock:
            path = self._dir(sid)
            shutil.rmtree(path, ignore_errors=True)

    def _remove_file(self, sid, pid):
        file = self._dir(sid) / f"{pid}.bin"
        if file.exists():
            file.unlink()

    def purge_expired(self, now=None) -> int:
        """يحذف الجلسات الأقدم من مدة الاحتفاظ؛ ومعها أي مجلد ناقص أو غريب داخل sessions/."""
        now = now or time.time()
        removed = 0
        with self._lock:
            for path in self.root.iterdir():
                try:
                    created = json.loads((path / "meta.json").read_text(encoding="utf-8"))["created"]
                except Exception:  # noqa: BLE001 — مجلد تالف
                    created = 0
                if now - created > self.retention:
                    shutil.rmtree(path, ignore_errors=True) if path.is_dir() else path.unlink(missing_ok=True)
                    removed += 1
        return removed
