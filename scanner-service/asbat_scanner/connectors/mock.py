"""موصل تجريبي يحاكي جهازين وأخطاءهما، للتطوير والاختبار بلا سكنر. يعمل فقط حين mock=true في الإعدادات.

- mock:flatbed  مسطح فقط: صفحة لكل مسح.
- mock:adf      مغذٍّ بوجهين: 3 صفحات (أو 6 بالوجهين) لكل مسح.
محاكاة الأخطاء عبر simulate() من الاختبارات فقط: jam بعد N صفحات، أو نفاد الورق، أو جهاز مشغول.
"""

import base64
import threading

from ..mock_pages import PAGES_B64
from .base import BUSY, NO_DEVICE, NO_PAPER, PAPER_JAM, Capabilities, Connector, Device, ScanError

PAGES = [base64.b64decode(item) for item in PAGES_B64]


class MockConnector(Connector):
    name = "mock"

    def __init__(self):
        self._fault = None
        self._lock = threading.Lock()

    def simulate(self, fault=None):
        """fault: None | ("jam", after_pages) | ("no_paper",) | ("busy",)"""
        self._fault = fault

    def available(self):
        return True

    def devices(self):
        return [Device("mock:flatbed", "Mock Flatbed", self.name, "Asbat Test"),
                Device("mock:adf", "Mock ADF Duplex", self.name, "Asbat Test")]

    def capabilities(self, device_id):
        if device_id == "mock:flatbed":
            return Capabilities(resolutions=[150, 200, 300, 600], papers=["A4", "A5", "Letter"])
        if device_id == "mock:adf":
            return Capabilities(resolutions=[150, 200, 300], papers=["A4", "Letter", "Legal"], flatbed=False, adf=True, duplex=True)
        raise ScanError(NO_DEVICE)

    def scan(self, device_id, settings):
        self.capabilities(device_id)
        if not self._lock.acquire(blocking=False):
            raise ScanError(BUSY)
        try:
            fault, self._fault = self._fault, None
            if fault and fault[0] == "busy":
                raise ScanError(BUSY)
            if fault and fault[0] == "no_paper":
                raise ScanError(NO_PAPER)
            count = 1 if settings.source == "flatbed" else 3 * (2 if settings.duplex else 1)
            pages = [PAGES[index % len(PAGES)] for index in range(count)]
            if fault and fault[0] == "jam":
                raise ScanError(PAPER_JAM, pages=pages[:fault[1]])
            return pages
        finally:
            self._lock.release()
