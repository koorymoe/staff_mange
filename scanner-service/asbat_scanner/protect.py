"""حماية الملفات المؤقتة (صفحات المسح على القرص).

- ويندوز: DPAPI لحساب المستخدم الحالي (CryptProtectData عبر ctypes، بلا حزم إضافية). لا يفك التشفير إلا الحساب
  نفسه على الجهاز نفسه.
- لينكس: AES-256-GCM (حزمة cryptography) بمفتاح خاص بالمستخدم:
    1) في حافظة مفاتيح سطح المكتب (libsecret عبر الأمر secret-tool) إن وُجدت — مثل DPAPI: مقفل بجلسة المستخدم.
    2) وإلا في ملف page.key بصلاحية 0600 داخل مجلد الخدمة الخاص (0700).
  يُثبَّت مصدر المفتاح أول مرة في key.source، ولا يتحول بصمت بعدها: إن تعذّر المصدر المثبّت تتوقف الحماية بخطأ
  واضح بدل أن يُكتب شيء بلا تشفير أو بمفتاح آخر.
- لا تشغيل بلا تشفير أبداً، إلا بتصريح صريح للاختبار ASBAT_SCANNER_INSECURE_TEST=1 (وعلى غير ويندوز ولينكس فقط).
"""

import base64
import ctypes
import os
import secrets
import shutil
import subprocess
import sys
import threading

from . import config


class ProtectionUnavailable(RuntimeError):
    pass


ENTROPY = b"asbat-scanner/v1"


# ---------------------------------------------------------------- ويندوز (DPAPI)
if sys.platform == "win32":
    from ctypes import wintypes

    class _Blob(ctypes.Structure):
        _fields_ = [("cbData", wintypes.DWORD), ("pbData", ctypes.POINTER(ctypes.c_char))]

    def _blob(data: bytes):
        buffer = ctypes.create_string_buffer(data, len(data))
        return _Blob(len(data), ctypes.cast(buffer, ctypes.POINTER(ctypes.c_char))), buffer

    def _take(blob) -> bytes:
        try:
            return ctypes.string_at(blob.pbData, blob.cbData)
        finally:
            ctypes.windll.kernel32.LocalFree(blob.pbData)

    def _dpapi_protect(data: bytes) -> bytes:
        source, _keep = _blob(data)
        entropy, _keep2 = _blob(ENTROPY)
        out = _Blob()
        if not ctypes.windll.crypt32.CryptProtectData(ctypes.byref(source), None, ctypes.byref(entropy), None, None, 0x1, ctypes.byref(out)):
            raise ProtectionUnavailable("CryptProtectData failed")
        return _take(out)

    def _dpapi_unprotect(data: bytes) -> bytes:
        source, _keep = _blob(data)
        entropy, _keep2 = _blob(ENTROPY)
        out = _Blob()
        if not ctypes.windll.crypt32.CryptUnprotectData(ctypes.byref(source), None, ctypes.byref(entropy), None, None, 0x1, ctypes.byref(out)):
            raise ProtectionUnavailable("CryptUnprotectData failed")
        return _take(out)


# ---------------------------------------------------------------- لينكس (AES-GCM)
MAGIC = b"ASL1"            # بادئة الملف المشفّر على لينكس: الإصدار، ثم 12 بايت nonce، ثم النص المشفّر
NONCE_SIZE = 12
KEY_SIZE = 32
SOURCE_FILE = "key.source"  # «keyring» أو «file»
KEY_FILE = "page.key"
SECRET_ATTRS = ["service", "asbat-scanner", "key", "page-key"]
SECRET_TIMEOUT = 10

_key_lock = threading.Lock()
_key_cache: dict = {}


def _aead():
    try:
        from cryptography.hazmat.primitives.ciphers.aead import AESGCM
    except ImportError as error:
        raise ProtectionUnavailable("the 'cryptography' package is required on Linux (pip install -r requirements.txt)") from error
    return AESGCM


def _private_file(path, data: bytes) -> None:
    """يكتب ملفاً جديداً بصلاحية 0600 (يفشل إن وُجد)، فلا لحظة يكون فيها مقروءاً لغير المستخدم."""
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        os.write(fd, data)
    finally:
        os.close(fd)


def _secret_tool(args, stdin=None):
    program = shutil.which("secret-tool")
    if program is None:
        return None
    try:
        result = subprocess.run([program, *args], input=stdin, capture_output=True, timeout=SECRET_TIMEOUT, check=False,
                                stdin=None if stdin is not None else subprocess.DEVNULL)
    except (subprocess.TimeoutExpired, OSError):
        return None
    return result


def _keyring_lookup():
    result = _secret_tool(["lookup", *SECRET_ATTRS])
    if result is None or result.returncode != 0 or not result.stdout.strip():
        return None
    try:
        key = base64.b64decode(result.stdout.strip(), validate=True)
    except ValueError:
        return None
    return key if len(key) == KEY_SIZE else None


def _keyring_store(key: bytes) -> bool:
    result = _secret_tool(["store", "--label=Asbat Scanner page key", *SECRET_ATTRS], stdin=base64.b64encode(key))
    return result is not None and result.returncode == 0 and _keyring_lookup() == key


def _file_key(home, *, create: bool):
    path = home / KEY_FILE
    if not path.exists():
        if not create:
            return None
        _private_file(path, base64.b64encode(secrets.token_bytes(KEY_SIZE)))
    info = path.stat()
    if hasattr(os, "getuid") and info.st_uid != os.getuid():
        raise ProtectionUnavailable(f"{path} is not owned by this user")
    if info.st_mode & 0o077:
        os.chmod(path, 0o600)  # صلاحية أوسع من اللازم: تُضيَّق قبل الاستعمال
    key = base64.b64decode(path.read_bytes().strip())
    if len(key) != KEY_SIZE:
        raise ProtectionUnavailable(f"{path} is not a valid key")
    return key


def linux_key() -> bytes:
    """مفتاح المستخدم، من المصدر المثبّت أول مرة (حافظة المفاتيح، وإلا الملف)."""
    home = config.home()
    with _key_lock:
        if str(home) in _key_cache:
            return _key_cache[str(home)]
        marker = home / SOURCE_FILE
        source = marker.read_text(encoding="utf-8").strip() if marker.exists() else ""
        if source == "keyring":
            key = _keyring_lookup()
            if key is None:
                raise ProtectionUnavailable("the desktop keyring is locked or unavailable; unlock it and try again")
        elif source == "file":
            key = _file_key(home, create=False)
            if key is None:
                raise ProtectionUnavailable(f"{home / KEY_FILE} is missing")
        elif source:
            raise ProtectionUnavailable(f"unknown key source {source!r} in {marker}")
        else:
            key = secrets.token_bytes(KEY_SIZE)
            if _keyring_store(key):
                source = "keyring"
            else:
                key = _file_key(home, create=True)
                source = "file"
            _private_file(marker, source.encode())
        _key_cache[str(home)] = key
        return key


def key_source() -> str:
    """من أين يأتي المفتاح على لينكس («keyring» أو «file»)؛ للعرض في التثبيت والتشخيص."""
    linux_key()
    return (config.home() / SOURCE_FILE).read_text(encoding="utf-8").strip()


def _linux_protect(data: bytes) -> bytes:
    aead = _aead()(linux_key())
    nonce = secrets.token_bytes(NONCE_SIZE)
    return MAGIC + nonce + aead.encrypt(nonce, data, ENTROPY)


def _linux_unprotect(data: bytes) -> bytes:
    if not data.startswith(MAGIC) or len(data) < len(MAGIC) + NONCE_SIZE + 16:
        raise ProtectionUnavailable("not an Asbat Scanner page")
    nonce = data[len(MAGIC):len(MAGIC) + NONCE_SIZE]
    try:
        return _aead()(linux_key()).decrypt(nonce, data[len(MAGIC) + NONCE_SIZE:], ENTROPY)
    except ProtectionUnavailable:
        raise
    except Exception as error:  # noqa: BLE001 — InvalidTag: ملف معدَّل أو مفتاح آخر
        raise ProtectionUnavailable("page could not be decrypted (modified, or another key)") from error


# ---------------------------------------------------------------- الواجهة
def protect(data: bytes) -> bytes:
    if sys.platform == "win32":
        return _dpapi_protect(data)
    if sys.platform.startswith("linux"):
        return _linux_protect(data)
    return _insecure(data)


def unprotect(data: bytes) -> bytes:
    if sys.platform == "win32":
        return _dpapi_unprotect(data)
    if sys.platform.startswith("linux"):
        return _linux_unprotect(data)
    return _insecure(data)


def _insecure(data: bytes) -> bytes:
    if os.environ.get("ASBAT_SCANNER_INSECURE_TEST") != "1":
        raise ProtectionUnavailable("page protection is only available on Windows and Linux")
    return data
