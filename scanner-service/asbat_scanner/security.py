"""طبقات الحماية حول الخدمة المحلية (لا يكفي أي منها وحده):

1) الاستماع على 127.0.0.1 فقط (server.py) — لا يصل إليها جهاز آخر على الشبكة.
2) Host: يجب أن يكون 127.0.0.1:<المنفذ> أو localhost:<المنفذ> — يمنع هجمات DNS rebinding.
3) Origin: يجب أن يكون في allowed_origins — يمنع أي موقع آخر يفتحه الموظف من استدعاء الخدمة. طلب بلا Origin
   (من برنامج محلي أو صفحة أخرى) يُرفض أيضاً، عدا /v1/health.
4) رمز الاقتران: لكل مصدر رمز عشوائي (32 بايت) لا يُخزَّن إلا بصمته؛ يُقارن بزمن ثابت؛ لا يُطبع في السجلات.
   الاقتران برمز لمرة واحدة من 8 أرقام يظهر في نافذة الخدمة، صالح 10 دقائق و5 محاولات.
5) CORS وPrivate Network Access: ترويسات السماح للمصدر الموثوق فقط، مع Access-Control-Allow-Private-Network.
"""

import hashlib
import hmac
import secrets
import threading
import time

PAIR_TTL = 600
PAIR_ATTEMPTS = 5


def digest(token: str) -> str:
    return hashlib.sha256(token.encode("utf-8")).hexdigest()


def host_ok(host: str, port: int) -> bool:
    return (host or "").lower() in {f"127.0.0.1:{port}", f"localhost:{port}"}


def origin_ok(origin: str, allowed) -> bool:
    return bool(origin) and origin.rstrip("/") in allowed


def token_ok(token: str, origin: str, hashes: dict) -> bool:
    expected = hashes.get(origin.rstrip("/")) if origin else None
    if not token or not expected:
        return False
    return hmac.compare_digest(digest(token), expected)


class Pairing:
    """رمز اقتران لمرة واحدة يظهر لمن يجلس أمام الجهاز فقط (نافذة الخدمة)."""

    def __init__(self):
        self._code = None
        self._expires = 0.0
        self._attempts = 0
        self._lock = threading.Lock()

    def start(self) -> str:
        with self._lock:
            self._code = f"{secrets.randbelow(10**8):08d}"
            self._expires = time.time() + PAIR_TTL
            self._attempts = 0
            return self._code

    def current(self) -> str:
        """الرمز الصالح الحالي إن وُجد (فتح الصفحة مجدداً لا يلغيه)، وإلا رمز جديد."""
        with self._lock:
            if self._code and time.time() < self._expires and self._attempts < PAIR_ATTEMPTS:
                return self._code
        return self.start()

    def seconds_left(self) -> int:
        with self._lock:
            return max(0, int(self._expires - time.time())) if self._code else 0

    def redeem(self, code: str) -> bool:
        with self._lock:
            if not self._code or time.time() > self._expires or self._attempts >= PAIR_ATTEMPTS:
                self._code = None
                return False
            self._attempts += 1
            if hmac.compare_digest(str(code or ""), self._code):
                self._code = None
                return True
            return False
