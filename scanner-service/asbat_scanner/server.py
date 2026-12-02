"""خادم HTTP المحلي (مكتبة Python القياسية). كل طلب يمر بـ_guard قبل أي عمل.

المسارات (كلها تحت /v1، وكلها تحتاج Origin موثوقاً ورمز اقتران، عدا health وstatus وpair):
  GET    /v1/health                         هل الخدمة تعمل (بلا أي معلومة أخرى)
  GET    /v1/status                         الإصدار، وهل هذا المصدر مقترن، والموصلات المتاحة
  POST   /v1/pair            {code}         يستبدل رمز الاقتران بالرمز الدائم لهذا المصدر
  GET    /v1/devices                        الأجهزة المكتشفة
  GET    /v1/devices/<id>/capabilities      ما يعلنه الجهاز
  POST   /v1/sessions        {device, settings}
  GET    /v1/sessions/<sid>
  POST   /v1/sessions/<sid>/scan  {replace?}  مسح صفحة/صفحات (أو إعادة مسح صفحة)
  GET    /v1/sessions/<sid>/pages/<pid>      صورة الصفحة (JPEG) للمعاينة
  PATCH  /v1/sessions/<sid>  {order?, rotate?}
  DELETE /v1/sessions/<sid>/pages/<pid>
  POST   /v1/sessions/<sid>/pdf             يبني PDF ويتحقق منه ويعيده
  DELETE /v1/sessions/<sid>                 إلغاء الجلسة أو إنهاؤها بعد الإرفاق: حذف كل صفحاتها
"""

import json
import logging
import re
import secrets
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import unquote, urlparse

from . import VERSION, config, pdf, security
from .connectors import ScanError, connector_for, make_registry
from .connectors.base import UNSUPPORTED, ScanSettings
from .sessions import SessionNotFound, SessionStore

log = logging.getLogger("asbat_scanner")
MAX_BODY = 64 * 1024
PUBLIC = {("GET", "/v1/health"), ("GET", "/v1/status"), ("POST", "/v1/pair")}


class Service:
    def __init__(self, settings: config.Settings, home=None):
        self.settings = settings
        self.registry = make_registry(settings.mock)
        self.store = SessionStore(home or config.home(), settings.retention_hours, settings.max_pages)
        self.pairing = security.Pairing()
        self._stop = threading.Event()

    def start_janitor(self, every=600):
        def loop():
            while not self._stop.wait(every):
                removed = self.store.purge_expired()
                if removed:
                    log.info("purged %d expired session(s)", removed)

        self.store.purge_expired()
        threading.Thread(target=loop, daemon=True).start()

    def stop(self):
        self._stop.set()


PAIR_PAGE = """<!doctype html><html lang="ar" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>رمز اقتران السكنر</title><style>
body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f1ea;font-family:Tahoma,Arial,sans-serif;color:#1d2b24}
main{background:#fff;border-radius:20px;padding:32px 40px;text-align:center;box-shadow:0 10px 30px rgba(0,0,0,.08);max-width:440px}
h1{margin:0 0 6px;font-size:20px;color:#0f4d34}p{margin:6px 0;line-height:1.8;color:#555}
.code{direction:ltr;margin:18px 0;font:700 46px/1 Consolas,monospace;letter-spacing:8px;color:#0f4d34;user-select:all}
small{color:#888}</style></head><body><main><h1>رمز اقتران خدمة المسح</h1>
<div class="code">{CODE}</div>
<p>ارجع لنافذة «مسح ضوئي» في النظام، واكتب هذا الرمز، ثم اضغط «اقتران».</p>
<p>انسخه كاملاً (8 أرقام) أو اكتبه.</p><small>صالح نحو {MIN} دقيقة ولمرة واحدة. فتح هذه الصفحة مجدداً يعرض الرمز نفسه ما دام صالحاً.</small>
</main></body></html>"""


class Handler(BaseHTTPRequestHandler):
    server_version = "AsbatScanner"
    sys_version = ""
    service: Service = None

    # --- السجل: المسار والحالة فقط، بلا ترويسات ولا رموز ---
    def log_message(self, fmt, *args):
        log.info("%s %s", self.command, urlparse(self.path).path)

    # --- الردود ---
    def _cors(self):
        origin = self.headers.get("Origin", "")
        if security.origin_ok(origin, self.service.settings.allowed_origins):
            self.send_header("Access-Control-Allow-Origin", origin.rstrip("/"))
            self.send_header("Vary", "Origin")
            self.send_header("Access-Control-Allow-Headers", "Content-Type, X-Scanner-Token")
            self.send_header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
            self.send_header("Access-Control-Allow-Private-Network", "true")
            self.send_header("Access-Control-Max-Age", "600")

    def _send(self, status, body=b"", content_type="application/json; charset=utf-8", extra=None):
        self.send_response(status)
        self._cors()
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        for key, value in (extra or {}).items():
            self.send_header(key, value)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def _json(self, status, data):
        self._send(status, json.dumps(data, ensure_ascii=False).encode("utf-8"))

    def _error(self, status, code, pages=None):
        body = {"error": code}
        if pages is not None:
            body["session"] = pages
        self._json(status, body)

    def _body(self):
        length = int(self.headers.get("Content-Length") or 0)
        if length > MAX_BODY:
            raise ValueError("body too large")
        if not length:
            return {}
        data = json.loads(self.rfile.read(length).decode("utf-8"))
        if not isinstance(data, dict):
            raise ValueError("object expected")
        return data

    # --- الحماية قبل أي عمل ---
    def _guard(self, method, path):
        settings = self.service.settings
        if not security.host_ok(self.headers.get("Host", ""), settings.port):
            self._error(421, "BAD_HOST")
            return False
        if path == "/v1/health" and method == "GET":
            return True
        origin = self.headers.get("Origin", "")
        if not security.origin_ok(origin, settings.allowed_origins):
            self._error(403, "ORIGIN_NOT_ALLOWED")
            return False
        if (method, path) in PUBLIC:
            return True
        if not security.token_ok(self.headers.get("X-Scanner-Token", ""), origin, settings.token_hashes):
            self._error(401, "NOT_PAIRED")
            return False
        return True

    def do_OPTIONS(self):
        if not security.host_ok(self.headers.get("Host", ""), self.service.settings.port) or \
                not security.origin_ok(self.headers.get("Origin", ""), self.service.settings.allowed_origins):
            self.send_response(403)
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        self.send_response(204)
        self._cors()
        self.send_header("Content-Length", "0")
        self.end_headers()

    def do_GET(self):
        self._dispatch("GET")

    def do_POST(self):
        self._dispatch("POST")

    def do_PATCH(self):
        self._dispatch("PATCH")

    def do_DELETE(self):
        self._dispatch("DELETE")

    # --- التوجيه ---
    def _dispatch(self, method):
        path = urlparse(self.path).path
        if method == "GET" and path == "/v1/pair/code":
            return self._pair_page()
        if not self._guard(method, path):
            return
        try:
            self._route(method, path)
        except SessionNotFound:
            self._error(404, "SESSION_NOT_FOUND")
        except ScanError as error:
            status = {"NO_DEVICE": 404, "UNSUPPORTED": 422, "BUSY": 409}.get(error.code, 502)
            self._error(status, error.code)
        except (ValueError, KeyError, TypeError, json.JSONDecodeError):
            self._error(400, "BAD_REQUEST")
        except Exception:  # noqa: BLE001 — لا تفاصيل داخلية للمتصفح
            log.exception("unexpected error")
            self._error(500, "INTERNAL")

    def _pair_page(self):
        """صفحة تعرض رمز اقتران جديداً لمن يفتحها بتبويب على هذا الجهاز.
        تُفتح بالتنقل فقط (لا fetch): المواقع الأخرى لا تقرأ محتوى تبويب من مصدر آخر، والصفحة لا تُضمَّن بإطار."""
        if not security.host_ok(self.headers.get("Host", ""), self.service.settings.port):
            return self._error(421, "BAD_HOST")
        if self.headers.get("Sec-Fetch-Mode", "navigate") != "navigate" or self.headers.get("Sec-Fetch-Dest", "document") != "document":
            return self._error(403, "NAVIGATION_ONLY")
        code = self.service.pairing.current()
        minutes = max(1, round(self.service.pairing.seconds_left() / 60))
        html = PAIR_PAGE.replace("{CODE}", code).replace("{MIN}", str(minutes))
        self.send_response(200)
        for key, value in (("Content-Type", "text/html; charset=utf-8"), ("Cache-Control", "no-store"),
                           ("X-Content-Type-Options", "nosniff"), ("X-Frame-Options", "DENY"),
                           ("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'"),
                           ("Referrer-Policy", "no-referrer"), ("Content-Length", str(len(html.encode("utf-8"))))):
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(html.encode("utf-8"))

    def _route(self, method, path):
        service = self.service
        store = service.store
        if method == "GET" and path == "/v1/health":
            return self._json(200, {"ok": True})
        if method == "GET" and path == "/v1/status":
            origin = self.headers.get("Origin", "").rstrip("/")
            paired = security.token_ok(self.headers.get("X-Scanner-Token", ""), origin, service.settings.token_hashes)
            return self._json(200, {"service": "asbat-scanner", "version": VERSION, "paired": paired,
                                    "connectors": [name for name, connector in service.registry.items() if connector.available()]})
        if method == "POST" and path == "/v1/pair":
            body = self._body()
            if not service.pairing.redeem(body.get("code")):
                return self._error(403, "PAIRING_REFUSED")
            token = secrets.token_urlsafe(32)
            origin = self.headers.get("Origin", "").rstrip("/")
            service.settings.token_hashes[origin] = security.digest(token)
            config.save(service.settings)
            log.info("paired a browser origin")
            return self._json(200, {"token": token})
        if method == "GET" and path == "/v1/devices":
            devices = []
            for connector in service.registry.values():
                if connector.available():
                    devices.extend(device.__dict__ for device in connector.devices())
            return self._json(200, {"devices": devices})
        match = re.fullmatch(r"/v1/devices/([^/]{1,300})/capabilities", path)
        if method == "GET" and match:
            device = unquote(match.group(1))
            return self._json(200, connector_for(service.registry, device).capabilities(device).as_dict())
        if method == "POST" and path == "/v1/sessions":
            body = self._body()
            device = str(body.get("device", ""))
            connector = connector_for(service.registry, device)
            settings = ScanSettings.checked(body.get("settings") or {}, connector.capabilities(device))
            names = {item.id: item.name for item in connector.devices()}
            if device not in names:
                raise ScanError("NO_DEVICE")
            meta = store.create(device, settings.__dict__, names[device])
            return self._json(201, _public(meta))
        match = re.fullmatch(r"/v1/sessions/([A-Za-z0-9_-]{16,64})(/.*)?", path)
        if not match:
            return self._error(404, "NOT_FOUND")
        sid, rest = match.group(1), match.group(2) or ""
        if method == "GET" and rest == "":
            return self._json(200, _public(store.get(sid)))
        if method == "DELETE" and rest == "":
            store.discard(sid)
            return self._json(200, {"discarded": True})
        if method == "PATCH" and rest == "":
            body = self._body()
            return self._json(200, _public(store.arrange(sid, order=body.get("order"), rotate=body.get("rotate"))))
        if method == "POST" and rest == "/scan":
            body = self._body()
            meta = store.get(sid)
            connector = connector_for(service.registry, meta["device"])
            settings = ScanSettings(**meta["settings"])
            replace = body.get("replace")
            try:
                images = connector.scan(meta["device"], settings)
            except ScanError as error:
                # ما مُسح قبل الخطأ (انحشار بعد صفحتين) يُحفظ، فلا يضيع؛ والخطأ يُبلَّغ.
                if error.pages and not replace:
                    store.add_pages(sid, [pdf_image for pdf_image in error.pages if _is_jpeg(pdf_image)])
                status = {"BUSY": 409, "NO_DEVICE": 404}.get(error.code, 502)
                return self._error(status, error.code, pages=_public(store.get(sid)))
            images = [image for image in images if _is_jpeg(image)]
            if not images:
                raise ScanError("SCAN_FAILED")
            if replace and len(images) != 1:
                images = images[:1]
            return self._json(200, _public(store.add_pages(sid, images, replace=replace)))
        match_page = re.fullmatch(r"/pages/([A-Za-z0-9_-]{8,64})", rest)
        if method == "GET" and match_page:
            return self._send(200, store.image(sid, match_page.group(1)), "image/jpeg")
        if method == "DELETE" and match_page:
            return self._json(200, _public(store.remove_page(sid, match_page.group(1))))
        if method == "POST" and rest == "/pdf":
            meta, pages = store.ordered_images(sid)
            if not pages:
                raise ScanError(UNSUPPORTED, "empty session")
            data = pdf.build(pages, dpi=int(meta["settings"].get("dpi") or 200))
            pdf.validate(data, len(pages))
            return self._send(200, data, "application/pdf", {"X-Page-Count": str(len(pages))})
        return self._error(404, "NOT_FOUND")


def _is_jpeg(data):
    try:
        pdf.jpeg_info(data)
        return True
    except pdf.InvalidImage:
        return False


def _public(meta):
    return {"id": meta["id"], "device": meta["device"], "model": meta.get("model", ""), "settings": meta["settings"],
            "pages": meta["pages"]}


def make_server(service: Service, port=None):
    handler = type("BoundHandler", (Handler,), {"service": service})
    return ThreadingHTTPServer((config.HOST, service.settings.port if port is None else port), handler)
