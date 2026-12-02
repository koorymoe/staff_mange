"""إظهار رمز الاقتران لمن يجلس أمام الجهاز.

- ويندوز: نافذة فوق كل النوافذ (الخدمة تعمل بلا نافذة عبر pythonw).
- لينكس: الخدمة تعمل بالخلفية (systemd --user) بلا شاشة، فتكتب الرمز في ملف خاص pair.code (0600) داخل مجلدها،
  وأمر «python -m asbat_scanner pair» الذي يشغّله الموظف من سطح المكتب يقرؤه ويعرضه (تنبيه notify-send إن وُجد،
  وفي الطرفية دائماً) ثم يحذفه.

طلب رمز جديد والخدمة شغالة: «python -m asbat_scanner pair» يكتب ملف طلب في مجلد الخدمة الخاص بالمستخدم؛ الخدمة
تلتقطه خلال ثانية وتنشئ رمزاً جديداً. لا مسار شبكي لطلب الرمز، فلا يصل إليه موقع ويب.
"""

import os
import shutil
import subprocess
import sys
import threading
import time

from . import config

REQUEST = "pair.request"
CODE_FILE = "pair.code"
TITLE = "خدمة المسح — Asbat Scanner"


def message(code: str, port: int) -> str:
    return (f"رمز الاقتران:  {code[:4]} {code[4:]}\n\n"
            "اكتبه في نافذة «مسح ضوئي» ثم اضغط «اقتران».\n"
            "صالح 10 دقائق ولمرة واحدة.\n\n"
            f"Pairing code: {code}  (valid 10 minutes, one use) — port {port}")


def show_code(code: str, port: int) -> None:
    text = message(code, port)
    if sys.platform != "win32":
        print(text, flush=True)
        _write_code(code)
        return

    def box():
        import ctypes

        # MB_OK | MB_ICONINFORMATION | MB_TOPMOST | MB_SETFOREGROUND | MB_RTLREADING | MB_RIGHT
        ctypes.windll.user32.MessageBoxW(None, text, TITLE, 0x0 | 0x40 | 0x40000 | 0x10000 | 0x100000 | 0x80000)

    threading.Thread(target=box, daemon=True).start()


def _write_code(code: str) -> None:
    """لينكس: الرمز في ملف خاص بالمستخدم، يُستبدل ذرّياً، ليقرأه أمر pair من سطح المكتب."""
    target = config.home() / CODE_FILE
    temp = target.with_suffix(".tmp")
    try:
        temp.unlink(missing_ok=True)
        fd = os.open(temp, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        try:
            os.write(fd, code.encode())
        finally:
            os.close(fd)
        os.replace(temp, target)
    except OSError:
        pass


def desktop_notify(text: str) -> None:
    """تنبيه سطح المكتب على لينكس إن وُجد notify-send وجلسة رسومية؛ وإلا لا شيء (الطرفية تكفي)."""
    program = shutil.which("notify-send")
    if program is None or not (os.environ.get("DISPLAY") or os.environ.get("WAYLAND_DISPLAY")):
        return
    try:
        subprocess.run([program, "--app-name=Asbat Scanner", "--expire-time=600000", TITLE, text],
                       timeout=5, check=False, capture_output=True)
    except (subprocess.TimeoutExpired, OSError):
        pass


def request_new_code() -> None:
    (config.home() / CODE_FILE).unlink(missing_ok=True)  # لا يُعرض رمز قديم بدل الجديد
    (config.home() / REQUEST).write_text(str(time.time()), encoding="utf-8")


def wait_for_code(timeout: float = 6.0):
    """لينكس: ينتظر الرمز الذي تكتبه الخدمة بعد الطلب، ثم يحذف ملفه. None إن لم يصل."""
    file = config.home() / CODE_FILE
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            code = file.read_text(encoding="utf-8").strip()
        except OSError:
            code = ""
        if code:
            file.unlink(missing_ok=True)
            return code
        time.sleep(0.2)
    return None


def watch(service, port: int, every: float = 1.0) -> None:
    """يراقب ملف الطلب ويعرض رمزاً جديداً عند وجوده."""
    marker = config.home() / REQUEST

    def loop():
        while True:
            time.sleep(every)
            try:
                if marker.exists():
                    marker.unlink(missing_ok=True)
                    show_code(service.pairing.start(), port)
            except OSError:
                pass

    threading.Thread(target=loop, daemon=True).start()
