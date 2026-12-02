"""مرفقات المسح الضوئي: تمر بمسار الرفع نفسه (الفحص، والحدود، والبصمة، والتدقيق)، مع شرطين إضافيين:

- الصلاحية: archive.use_station فوق archive.add_file (أو replace_file).
- تفاصيل المصدر: مفاتيح محددة وقيم مقيّدة فقط، تُحفظ لقطةً ثابتة في source_details. لا محتوى ولا مسارات ولا أسماء أجهزة
  حرة الطول — فلا يصل إلى السجل شيء حساس.
"""

import json
import re

from django.core.exceptions import ValidationError

INVALID = "تفاصيل المسح غير صالحة."
CONNECTORS = {"mock", "wia", "twain", "sane"}  # sane: خدمة المسح على لينكس
COLORS = {"color", "gray", "bw"}
PAPERS = {"A4", "A3", "A5", "Letter", "Legal", "auto"}
SESSION = re.compile(r"^[A-Za-z0-9_-]{8,64}$")
MODEL = re.compile(r"^[\w .()/+-]{1,80}$", re.UNICODE)


def clean_details(raw):
    """يعيد قاموساً نظيفاً أو يرفض. raw: نص JSON أو قاموس."""
    if isinstance(raw, str):
        try:
            raw = json.loads(raw or "{}")
        except ValueError as error:
            raise ValidationError({"scan": INVALID}) from error
    if not isinstance(raw, dict):
        raise ValidationError({"scan": INVALID})
    allowed = {"connector", "dpi", "color", "duplex", "paper", "pages", "session", "model", "adf"}
    if set(raw) - allowed:
        raise ValidationError({"scan": INVALID})
    out = {}
    connector = raw.get("connector")
    if connector not in CONNECTORS:
        raise ValidationError({"scan": INVALID})
    out["connector"] = connector
    dpi = raw.get("dpi")
    if dpi is not None:
        if not isinstance(dpi, int) or isinstance(dpi, bool) or not 50 <= dpi <= 1200:
            raise ValidationError({"scan": INVALID})
        out["dpi"] = dpi
    pages = raw.get("pages")
    if not isinstance(pages, int) or isinstance(pages, bool) or not 1 <= pages <= 1000:
        raise ValidationError({"scan": INVALID})
    out["pages"] = pages
    for key, choices in (("color", COLORS), ("paper", PAPERS)):
        if raw.get(key) is not None:
            if raw[key] not in choices:
                raise ValidationError({"scan": INVALID})
            out[key] = raw[key]
    for key in ("duplex", "adf"):
        if raw.get(key) is not None:
            if not isinstance(raw[key], bool):
                raise ValidationError({"scan": INVALID})
            out[key] = raw[key]
    if raw.get("session") is not None:
        if not isinstance(raw["session"], str) or not SESSION.match(raw["session"]):
            raise ValidationError({"scan": INVALID})
        out["session"] = raw["session"]
    if raw.get("model") is not None:
        if not isinstance(raw["model"], str) or not MODEL.match(raw["model"]):
            raise ValidationError({"scan": INVALID})
        out["model"] = raw["model"]
    return out
