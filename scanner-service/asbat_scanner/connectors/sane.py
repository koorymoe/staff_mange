"""موصل SANE (لينكس) عبر الأمر scanimage من حزمة sane-utils.

اختير الأمر بدل مكتبة python-sane: يعمل على أي توزيعة بلا تجميع ولا حزم تطوير.

الأمان: لا تصل أي قيمة من المتصفح إلى الأمر كما هي.
  - يُستدعى الأمر بقائمة وسائط (لا shell أبداً)، فلا يُفسَّر أي حرف خاص.
  - اسم الجهاز يُقبل فقط إن كان في قائمة الأجهزة التي أعلنها scanimage نفسه، ولا يبدأ بـ«-».
  - الإعدادات تصل بعد ScanSettings.checked() (قيم أعلنها الجهاز فقط)، وتُترجم إلى قيم الجهاز من جداول هنا
    (رقم الدقة، واسم الوضع والمصدر كما كتبها الجهاز، وأبعاد الورق بالمليمتر من جدول ثابت).
  - الرسائل بالإنجليزية (LC_ALL=C) حتى تُترجم أخطاء الجهاز إلى الرموز الموحّدة بثبات.
"""

import os
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path

from .base import (BUSY, NO_DEVICE, NO_PAPER, OFFLINE, PAPER_JAM, SCAN_FAILED, UNSUPPORTED, Capabilities, Connector, Device,
                   ScanError)

# الدقات التي تعرضها الواجهة (مثل موصل WIA)؛ يُعرض منها ما يدعمه الجهاز فقط.
STANDARD_DPI = (100, 150, 200, 240, 300, 400, 600)
# أبعاد الورق بالمليمتر (عرض × ارتفاع)، بترتيب العرض في الواجهة.
PAPER_MM = {"A4": (210.0, 297.0), "Letter": (215.9, 279.4), "Legal": (215.9, 355.6), "A5": (148.0, 210.0), "A3": (297.0, 420.0)}
JPEG = b"\xff\xd8"

LIST_TIMEOUT = 45          # البحث عن الأجهزة (قد يشمل أجهزة الشبكة)
OPTIONS_TIMEOUT = 45
FLATBED_TIMEOUT = 180      # صفحة واحدة بدقة عالية
FEEDER_TIMEOUT = 900       # رزمة كاملة من المغذي
DEVICES_TTL = 20           # ثوانٍ
CAPABILITIES_TTL = 300

OPTION_LINE = re.compile(r"^\s+(--[A-Za-z][\w-]*|-[A-Za-z])\s+(.+?)\s*$")


def _env():
    env = dict(os.environ)
    env["LC_ALL"] = "C"
    env["LANG"] = "C"
    return env


def _error_code(text: str) -> str:
    """ترجمة رسالة scanimage إلى رمز موحّد."""
    text = (text or "").lower()
    if "jam" in text:
        return PAPER_JAM
    if "out of documents" in text or "no more documents" in text or "feeder is empty" in text or "no docs" in text:
        return NO_PAPER
    if "busy" in text:
        return BUSY
    if "open of device" in text or "no such device" in text or "no scanners were identified" in text:
        return NO_DEVICE
    if "i/o" in text or "offline" in text or "not connected" in text:
        return OFFLINE
    if "invalid argument" in text or "unknown format" in text or "unrecognized option" in text:
        return UNSUPPORTED
    return SCAN_FAILED


def _number(text: str):
    try:
        return float(text)
    except ValueError:
        return None


def parse_options(text: str) -> dict:
    """يقرأ ناتج «scanimage -A» إلى {اسم الخيار: (القيم أو المدى، مفعّل؟)}.

    القيم: قائمة نصوص (مثل ["Color", "Gray"]) أو مدى ("range", أدنى, أعلى, خطوة). الخيار المعطّل [inactive] يُعلَّم."""
    options = {}
    for line in (text or "").splitlines():
        match = OPTION_LINE.match(line)
        if not match:
            continue
        name, rest = match.groups()
        active = "[inactive]" not in rest
        rest = re.sub(r"\s*\[[^\]]*\]\s*$", "", rest)            # القيمة الحالية بين []
        step = 1.0
        step_match = re.search(r"\(in steps of ([\d.]+)\)", rest)
        if step_match:
            step = _number(step_match.group(1)) or 1.0
            rest = rest[:step_match.start()].strip()
        rest = re.sub(r"(dpi|mm|%|us|bit)$", "", rest.strip())
        values = [value.strip() for value in rest.split("|") if value.strip() and value.strip().lower() != "auto"]
        ranged = [value for value in values if ".." in value]
        if ranged:
            low, _, high = ranged[0].partition("..")
            low, high = _number(re.sub(r"[^\d.]", "", low)), _number(re.sub(r"[^\d.]", "", high))
            if low is not None and high is not None:
                options[name] = (("range", low, high, step), active)
                continue
        options[name] = (values, active)
    return options


def _resolutions(spec) -> list:
    if spec is None:
        return [150, 200, 300]
    if _is_range(spec):
        _, low, high, step = spec
        found = [dpi for dpi in STANDARD_DPI if low <= dpi <= high and abs(((dpi - low) / step) - round((dpi - low) / step)) < 1e-6]
        return found or [int(low)]
    numbers = sorted({int(value) for value in (_number(re.sub(r"dpi$", "", item)) for item in spec) if value})
    standard = [dpi for dpi in numbers if dpi in STANDARD_DPI]
    return standard or [dpi for dpi in numbers if 50 <= dpi <= 600] or numbers[:1]


def _modes(spec) -> dict:
    """{color|gray|bw: اسم الوضع كما يكتبه الجهاز}."""
    found = {}
    for value in spec or []:
        key = value.lower()
        if key in ("color", "colour", "24bit color") and "color" not in found:
            found["color"] = value
        elif key in ("gray", "grey", "grayscale", "greyscale", "8bit gray") and "gray" not in found:
            found["gray"] = value
        elif key in ("lineart", "binary", "black & white", "black and white", "monochrome") and "bw" not in found:
            found["bw"] = value
    return found


def _sources(spec) -> dict:
    """{flatbed|adf|duplex: اسم المصدر كما يكتبه الجهاز}. بلا خيار مصدر: الجهاز مسطح فقط."""
    if spec is None:
        return {"flatbed": None}
    found = {}
    for value in spec:
        key = value.lower()
        if "duplex" in key:
            found.setdefault("duplex", value)
        elif "flatbed" in key or "platen" in key or key == "normal":
            found.setdefault("flatbed", value)
        elif "adf" in key or "feeder" in key or "document" in key:
            found.setdefault("adf", value)
    return found


def _is_range(spec) -> bool:
    return isinstance(spec, tuple) and len(spec) == 4 and spec[0] == "range"


def _papers(options) -> list:
    """الأوراق التي تسعها مساحة المسح (-x و-y بالمليمتر)، و«auto» دائماً (بلا أبعاد)."""
    width, height = options.get("-x"), options.get("-y")
    papers = []
    if _is_range(width) and _is_range(height):
        max_w, max_h = width[2], height[2]
        papers = [name for name, (w, h) in PAPER_MM.items() if w <= max_w + 0.5 and h <= max_h + 0.5]
    return papers + ["auto"]


class SaneConnector(Connector):
    name = "sane"

    def __init__(self, program: str = "scanimage"):
        self.program = program
        self._lock = threading.Lock()
        self._cache_lock = threading.Lock()
        self._devices = (0.0, [])
        self._options = {}

    # --- تشغيل الأمر ---
    def _binary(self):
        return shutil.which(self.program)

    def _run(self, args, timeout, *, binary=False):
        program = self._binary()
        if program is None:
            raise ScanError(NO_DEVICE, "scanimage is not installed")
        try:
            return subprocess.run([program, *args], capture_output=True, timeout=timeout, env=_env(), stdin=subprocess.DEVNULL,
                                  check=False, text=not binary)
        except subprocess.TimeoutExpired as error:
            raise ScanError(SCAN_FAILED, "scanimage timed out") from error
        except OSError as error:
            raise ScanError(SCAN_FAILED, "scanimage could not start") from error

    # --- العقد ---
    def available(self):
        return sys.platform != "win32" and self._binary() is not None

    def _device_rows(self):
        with self._cache_lock:
            stamp, rows = self._devices
            if rows and time.monotonic() - stamp < DEVICES_TTL:
                return rows
        result = self._run(["-f", "%d\t%v\t%m\t%t%n"], LIST_TIMEOUT)
        rows = []
        for line in (result.stdout or "").splitlines():
            parts = line.split("\t")
            raw = parts[0].strip()
            if not raw or raw.startswith("-") or len(parts) < 3:
                continue
            rows.append((raw, parts[1].strip(), parts[2].strip()))
        with self._cache_lock:
            self._devices = (time.monotonic(), rows)
        return rows

    def devices(self):
        return [Device(f"sane:{raw}", " ".join(part for part in (vendor, model) if part) or raw, self.name, vendor)
                for raw, vendor, model in self._device_rows()]

    def _raw(self, device_id) -> str:
        """اسم الجهاز عند SANE، فقط إن كان من الأجهزة المعلنة."""
        raw = device_id.split(":", 1)[1] if isinstance(device_id, str) and device_id.startswith("sane:") else ""
        if not raw or raw.startswith("-") or raw not in {row[0] for row in self._device_rows()}:
            raise ScanError(NO_DEVICE)
        return raw

    def _device_options(self, raw):
        with self._cache_lock:
            cached = self._options.get(raw)
            if cached and time.monotonic() - cached[0] < CAPABILITIES_TTL:
                return cached[1]
        result = self._run(["-d", raw, "-A"], OPTIONS_TIMEOUT)
        if result.returncode != 0:
            raise ScanError(_error_code(result.stderr), (result.stderr or "").strip()[:200])
        options = {name: spec for name, (spec, active) in parse_options(result.stdout).items() if active or name in ("-x", "-y")}
        with self._cache_lock:
            self._options[raw] = (time.monotonic(), options)
        return options

    def capabilities(self, device_id):
        options = self._device_options(self._raw(device_id))
        modes = _modes(options.get("--mode"))
        sources = _sources(options.get("--source"))
        return Capabilities(
            resolutions=_resolutions(options.get("--resolution")),
            colors=[key for key in ("color", "gray", "bw") if key in modes] or ["color"],
            papers=_papers(options),
            flatbed="flatbed" in sources,
            adf="adf" in sources or "duplex" in sources,
            duplex="duplex" in sources,
        )

    def command(self, raw, options, settings, batch_pattern=None) -> list:
        """وسائط scanimage المبنية من جداول هذا الملف فقط (تُختبر وحدها)."""
        args = ["-d", raw, "--format=jpeg"]
        if "--resolution" in options:
            args += ["--resolution", str(int(settings.dpi))]
        modes = _modes(options.get("--mode"))
        if settings.color in modes:
            args += ["--mode", modes[settings.color]]
        sources = _sources(options.get("--source"))
        if settings.source == "adf":
            token = sources.get("duplex") if settings.duplex else sources.get("adf") or sources.get("duplex")
            if token is None:
                raise ScanError(UNSUPPORTED, "source not offered by the device")
            args += ["--source", token]
        elif sources.get("flatbed"):
            args += ["--source", sources["flatbed"]]
        if settings.paper in PAPER_MM and "-x" in options and "-y" in options:
            width, height = PAPER_MM[settings.paper]
            args += ["-l", "0", "-t", "0", "-x", f"{width:g}", "-y", f"{height:g}"]
        if batch_pattern:
            args += [f"--batch={batch_pattern}", "--batch-start=1"]
        return args

    def scan(self, device_id, settings):
        if not self._lock.acquire(blocking=False):
            raise ScanError(BUSY)
        try:
            raw = self._raw(device_id)
            options = self._device_options(raw)
            if settings.source != "adf":
                result = self._run(self.command(raw, options, settings), FLATBED_TIMEOUT, binary=True)
                if result.returncode != 0 or not result.stdout.startswith(JPEG):
                    message = result.stderr.decode("utf-8", "replace") if isinstance(result.stderr, bytes) else str(result.stderr)
                    raise ScanError(_error_code(message), message.strip()[:200])
                return [result.stdout]
            return self._scan_feeder(raw, options, settings)
        finally:
            self._lock.release()

    def _scan_feeder(self, raw, options, settings):
        # ملفات الرزمة في مجلد مؤقت خاص (0700) تُقرأ ثم تُحذف فوراً؛ الجلسة تشفّرها بعد ذلك.
        with tempfile.TemporaryDirectory(prefix="asbat-scan-") as folder:
            os.chmod(folder, 0o700)
            result = self._run(self.command(raw, options, settings, os.path.join(folder, "page-%04d.jpg")), FEEDER_TIMEOUT)
            pages = []
            for file in sorted(Path(folder).glob("page-*.jpg")):
                data = file.read_bytes()
                if data.startswith(JPEG):
                    pages.append(data)
            message = result.stderr or ""
            code = _error_code(message)
            if result.returncode == 0 or (code == NO_PAPER and pages):
                if pages:
                    return pages          # نفاد الورق بعد صفحات = نهاية طبيعية للرزمة
                raise ScanError(NO_PAPER)
            raise ScanError(code, message.strip()[:200], pages=pages)
