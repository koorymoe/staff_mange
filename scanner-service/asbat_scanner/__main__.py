"""تشغيل الخدمة:  python -m asbat_scanner [run|pair|origins|check]

  run       يشغّل الخدمة على 127.0.0.1 (الافتراضي)، ويعرض رمز اقتران لمرة واحدة في النافذة.
  pair      يعرض رمز اقتران جديداً (ويندوز: بنافذة؛ لينكس: بتنبيه وفي الطرفية). إن كانت الخدمة متوقفة يشغّلها.
  check     فحص بعد التثبيت: الموصلات المتاحة، والأجهزة، وحماية الصفحات المؤقتة. لا يمسح ولا يغيّر شيئاً.
  origins   يعرض المصادر الموثوقة. لإضافة مصدر: origins add https://archive.example.edu
"""

import logging
import sys

from . import VERSION, config, notice
from .server import Service, make_server


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    command = argv[0] if argv else "run"
    settings = config.load()
    if command == "origins":
        if len(argv) == 3 and argv[1] == "add" and argv[2].startswith(("http://", "https://")):
            origin = argv[2].rstrip("/")
            if origin not in settings.allowed_origins:
                settings.allowed_origins.append(origin)
                config.save(settings)
        elif len(argv) == 3 and argv[1] == "remove":
            settings.allowed_origins = [item for item in settings.allowed_origins if item != argv[2].rstrip("/")]
            settings.token_hashes.pop(argv[2].rstrip("/"), None)
            config.save(settings)
        print("\n".join(settings.allowed_origins) or "(none)")
        return 0
    if command == "pair" and _running(settings.port):
        notice.request_new_code()
        if sys.platform == "win32":
            print("سيظهر رمز الاقتران بنافذة على الشاشة خلال ثانية.", flush=True)
            return 0
        # لينكس: الخدمة بالخلفية بلا شاشة؛ هذا الأمر (من سطح المكتب) يعرض الرمز الذي كتبته.
        code = notice.wait_for_code()
        if code is None:
            print("لم يصل رمز الاقتران من الخدمة. تأكد أنها تعمل: systemctl --user status asbat-scanner", flush=True)
            return 1
        text = notice.message(code, settings.port)
        print(text, flush=True)
        notice.desktop_notify(text)
        return 0
    if command == "check":
        return _check(settings)
    if command not in ("run", "pair"):
        print(__doc__)
        return 2
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    service = Service(settings)
    service.start_janitor()
    server = make_server(service)
    code = service.pairing.start()
    print(f"Asbat Scanner {VERSION} — http://{config.HOST}:{settings.port}", flush=True)
    print(f"Pairing code (valid 10 minutes, one use): {code}", flush=True)
    print("Allowed origins: " + ", ".join(settings.allowed_origins), flush=True)
    notice.watch(service, settings.port)
    # أول تشغيل بلا متصفح مقترن، أو طلب «pair» صريح: الرمز بنافذة ظاهرة (الخدمة تعمل بلا نافذة)
    if command == "pair" or not settings.token_hashes:
        notice.show_code(code, settings.port)
    if settings.mock:
        print("MOCK connector is ENABLED (testing only).", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        service.stop()
        server.server_close()
    return 0


def _check(settings):
    from . import protect
    from .connectors import make_registry

    ok = True
    print(f"Asbat Scanner {VERSION} — {sys.platform}, Python {sys.version.split()[0]}")
    print(f"المجلد: {config.home()}")
    print("المصادر الموثوقة: " + (", ".join(settings.allowed_origins) or "(لا شيء)"))
    try:
        sample = b"asbat-check"
        if protect.unprotect(protect.protect(sample)) != sample:
            raise protect.ProtectionUnavailable("round trip failed")
        where = protect.key_source() if sys.platform.startswith("linux") else "DPAPI"
        print(f"حماية الصفحات: تعمل ({where})")
    except Exception as error:  # noqa: BLE001
        ok = False
        print(f"حماية الصفحات: لا تعمل — {error}")
    for name, connector in make_registry(False).items():
        if not connector.available():
            ok = False
            print(f"الموصل {name}: غير متاح" + (" (نصّب sane-utils)" if name == "sane" else ""))
            continue
        try:
            devices = connector.devices()
        except Exception as error:  # noqa: BLE001
            ok = False
            print(f"الموصل {name}: خطأ — {error}")
            continue
        print(f"الموصل {name}: {len(devices)} جهاز")
        for device in devices:
            print(f"  - {device.name}  ({device.id})")
    print("الخدمة: " + ("شغالة" if _running(settings.port) else "متوقفة") + f" على 127.0.0.1:{settings.port}")
    return 0 if ok else 1


def _running(port):
    import urllib.request

    try:
        with urllib.request.urlopen(f"http://{config.HOST}:{port}/v1/health", timeout=2) as response:
            return response.status in (200, 401, 403)
    except Exception as error:  # noqa: BLE001
        return getattr(error, "code", None) in (401, 403)


if __name__ == "__main__":
    sys.exit(main())
