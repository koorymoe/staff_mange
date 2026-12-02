"""اختبارات الخدمة المحلية بالموصل التجريبي فقط (لا سكنر حقيقي، ولا وثائق حقيقية).

تشغيل:  python -m unittest discover -s tests   (من مجلد scanner-service)
"""

import http.client
import json
import os
import shutil
import tempfile
import threading
import time
import unittest

ORIGIN = "http://localhost:3000"


class ServiceTests(unittest.TestCase):

    @classmethod
    def setUpClass(cls):
        cls.home = tempfile.mkdtemp(prefix="asbat-scanner-test-")
        os.environ["ASBAT_SCANNER_HOME"] = cls.home
        os.environ["ASBAT_SCANNER_MOCK"] = "1"
        from asbat_scanner import config
        from asbat_scanner.server import Service, make_server

        settings = config.load()
        cls.service = Service(settings)
        cls.server = make_server(cls.service, port=0)
        settings.port = cls.server.server_address[1]
        cls.port = settings.port
        threading.Thread(target=cls.server.serve_forever, daemon=True).start()
        cls.token = cls.pair()

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()
        shutil.rmtree(cls.home, ignore_errors=True)

    # --- أدوات ---
    @classmethod
    def call(cls, method, path, body=None, *, origin=ORIGIN, token=None, host=None, raw=False):
        connection = http.client.HTTPConnection("127.0.0.1", cls.port, timeout=10)
        headers = {"Host": host or f"127.0.0.1:{cls.port}"}
        if origin:
            headers["Origin"] = origin
        if token:
            headers["X-Scanner-Token"] = token
        data = None
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        connection.request(method, path, body=data, headers=headers)
        response = connection.getresponse()
        payload = response.read()
        result = (response.status, dict(response.getheaders()), payload if raw else (json.loads(payload) if payload else None))
        connection.close()
        return result

    @classmethod
    def pair(cls):
        code = cls.service.pairing.start()
        status, _headers, body = cls.call("POST", "/v1/pair", {"code": code})
        assert status == 200, body
        return body["token"]

    def mock(self):
        return self.service.registry["mock"]

    def session(self, device="mock:adf", settings=None):
        settings = settings or {"dpi": 200, "color": "gray", "paper": "A4", "source": "adf", "duplex": False}
        status, _headers, body = self.call("POST", "/v1/sessions", {"device": device, "settings": settings}, token=self.token)
        self.assertEqual(status, 201, body)
        return body["id"]

    # --- الحماية ---
    def test_untrusted_origin_missing_origin_and_bad_host_are_refused(self):
        self.assertEqual(self.call("GET", "/v1/devices", origin="https://evil.example", token=self.token)[0], 403)
        self.assertEqual(self.call("GET", "/v1/devices", origin=None, token=self.token)[0], 403)
        self.assertEqual(self.call("GET", "/v1/devices", token=self.token, host="evil.example:80")[0], 421)
        self.assertEqual(self.call("GET", "/v1/health", origin=None)[0], 200)

    def test_commands_need_the_pairing_token_of_that_origin(self):
        self.assertEqual(self.call("GET", "/v1/devices")[0], 401)
        self.assertEqual(self.call("GET", "/v1/devices", token="wrong")[0], 401)
        status, _h, body = self.call("GET", "/v1/status", token=self.token)
        self.assertEqual((status, body["paired"]), (200, True))
        with open(os.path.join(self.home, "config.json"), encoding="utf-8") as handle:
            self.assertNotIn(self.token, handle.read())

    def test_preflight_allows_only_the_trusted_origin_with_private_network_header(self):
        status, headers, _ = self.call("OPTIONS", "/v1/devices", raw=True)
        self.assertEqual(status, 204)
        self.assertEqual(headers.get("Access-Control-Allow-Origin"), ORIGIN)
        self.assertEqual(headers.get("Access-Control-Allow-Private-Network"), "true")
        self.assertEqual(self.call("OPTIONS", "/v1/devices", origin="https://evil.example", raw=True)[0], 403)

    def test_pairing_codes_are_single_use_and_limited(self):
        code = self.service.pairing.start()
        for _ in range(5):
            self.assertEqual(self.call("POST", "/v1/pair", {"code": "00000000"})[0], 403)
        self.assertEqual(self.call("POST", "/v1/pair", {"code": code})[0], 403)  # استُنفدت المحاولات

    def test_paths_cannot_escape_the_session_folder(self):
        for path in ("/v1/sessions/..%2F..%2Fconfig.json", "/v1/sessions/aaaaaaaaaaaaaaaaaaaa/pages/..%2Fmeta.json",
                     "/v1/sessions/aaaaaaaaaaaaaaaaaaaa"):
            self.assertIn(self.call("GET", path, token=self.token)[0], (404,))

    # --- الأجهزة والجلسات ---
    def test_devices_capabilities_and_unsupported_settings(self):
        status, _h, body = self.call("GET", "/v1/devices", token=self.token)
        self.assertEqual({row["id"] for row in body["devices"]} >= {"mock:flatbed", "mock:adf"}, True)
        caps = self.call("GET", "/v1/devices/mock:flatbed/capabilities", token=self.token)[2]
        self.assertFalse(caps["adf"])
        bad = self.call("POST", "/v1/sessions", {"device": "mock:flatbed", "settings": {"source": "adf"}}, token=self.token)
        self.assertEqual((bad[0], bad[2]["error"]), (422, "UNSUPPORTED"))
        self.assertEqual(self.call("POST", "/v1/sessions", {"device": "twain:x"}, token=self.token)[0], 404)

    def test_multi_page_scan_arrange_rotate_remove_rescan_and_pdf(self):
        sid = self.session(settings={"dpi": 200, "color": "gray", "paper": "A4", "source": "adf", "duplex": True})
        pages = self.call("POST", f"/v1/sessions/{sid}/scan", {}, token=self.token)[2]["pages"]
        self.assertEqual(len(pages), 6)
        ids = [page["id"] for page in pages]
        image = self.call("GET", f"/v1/sessions/{sid}/pages/{ids[0]}", token=self.token, raw=True)
        self.assertEqual((image[0], image[2][:2]), (200, b"\xff\xd8"))
        arranged = self.call("PATCH", f"/v1/sessions/{sid}", {"order": list(reversed(ids)), "rotate": {ids[0]: 90}}, token=self.token)[2]
        self.assertEqual(arranged["pages"][0]["id"], ids[-1])
        self.assertEqual(self.call("DELETE", f"/v1/sessions/{sid}/pages/{ids[1]}", token=self.token)[2]["pages"].__len__(), 5)
        self.mock().simulate(None)
        rescanned = self.call("POST", f"/v1/sessions/{sid}/scan", {"replace": ids[2]}, token=self.token)[2]["pages"]
        self.assertEqual(len(rescanned), 5)
        self.assertNotIn(ids[2], [page["id"] for page in rescanned])
        status, headers, data = self.call("POST", f"/v1/sessions/{sid}/pdf", token=self.token, raw=True)
        self.assertEqual((status, headers.get("X-Page-Count")), (200, "5"))
        self.assertTrue(data.startswith(b"%PDF-") and b"/Rotate 90" in data)

    def test_faults_keep_scanned_pages_and_report_a_clear_code(self):
        sid = self.session()
        self.mock().simulate(("jam", 2))
        status, _h, body = self.call("POST", f"/v1/sessions/{sid}/scan", {}, token=self.token)
        self.assertEqual((status, body["error"], len(body["session"]["pages"])), (502, "PAPER_JAM", 2))
        self.mock().simulate(("no_paper",))
        self.assertEqual(self.call("POST", f"/v1/sessions/{sid}/scan", {}, token=self.token)[2]["error"], "NO_PAPER")
        self.mock().simulate(("busy",))
        self.assertEqual(self.call("POST", f"/v1/sessions/{sid}/scan", {}, token=self.token)[0], 409)
        empty = self.session()
        self.assertEqual(self.call("POST", f"/v1/sessions/{empty}/pdf", token=self.token)[0], 422)

    def test_cancel_wipes_the_session_and_pages_are_encrypted_on_disk(self):
        sid = self.session()
        pages = self.call("POST", f"/v1/sessions/{sid}/scan", {}, token=self.token)[2]["pages"]
        with open(os.path.join(self.home, "sessions", sid, pages[0]["id"] + ".bin"), "rb") as handle:
            stored = handle.read()
        self.assertFalse(stored.startswith(b"\xff\xd8"))  # ليست JPEG مكشوفاً
        self.assertEqual(self.call("DELETE", f"/v1/sessions/{sid}", token=self.token)[0], 200)
        self.assertFalse(os.path.exists(os.path.join(self.home, "sessions", sid)))
        self.assertEqual(self.call("GET", f"/v1/sessions/{sid}", token=self.token)[0], 404)

    def test_expired_sessions_are_purged_after_the_retention_period(self):
        sid = self.session()
        self.assertEqual(self.service.store.purge_expired(now=time.time() + 23 * 3600), 0)
        self.assertGreaterEqual(self.service.store.purge_expired(now=time.time() + 25 * 3600), 1)
        self.assertEqual(self.call("GET", f"/v1/sessions/{sid}", token=self.token)[0], 404)


class PdfTests(unittest.TestCase):

    def test_build_and_validate(self):
        from asbat_scanner import pdf
        from asbat_scanner.connectors.mock import PAGES

        data = pdf.build([(PAGES[0], 0), (PAGES[1], 270)], dpi=150)
        pdf.validate(data, 2)
        with self.assertRaises(ValueError):
            pdf.validate(data, 3)
        with self.assertRaises(pdf.InvalidImage):
            pdf.jpeg_info(b"not a jpeg")


if __name__ == "__main__":
    unittest.main()
