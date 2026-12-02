"""نص الكتاب المنسّق (من محرر الواجهة): تنظيف بقائمة سماح قبل الحفظ، وملء الحقول عند الطباعة.

- النص القديم (بلا وسوم) يبقى كما هو ويُعامَل نصاً عادياً.
- يُسمح فقط بوسوم التنسيق والجداول، وبخصائص CSS محددة بقيم آمنة. كل ما عداها يُحذف (سكربت، روابط، صور، أحداث…).
- الحقول {{number}} وأخواتها نص عادي داخل HTML؛ قيمها تُهرَّب قبل الإدخال.
"""

import html
import re
from html.parser import HTMLParser

TAGS = {"p", "br", "strong", "b", "em", "i", "u", "s", "span", "ol", "ul", "li", "table", "thead", "tbody", "tr", "th", "td",
        "hr", "h1", "h2", "h3", "blockquote", "div", "colgroup", "col"}
VOID = {"br", "hr", "col"}
# ما يُحذف مع محتواه كله
DROP_WITH_CONTENT = {"script", "style", "iframe", "object", "embed", "svg", "math", "template", "noscript", "textarea", "select"}
ATTRS = {"style", "dir", "colspan", "rowspan", "class", "start", "data-colwidth"}
CLASSES = {"page-break"}
STYLE_PROPS = {"text-align", "font-family", "font-size", "color", "background-color", "line-height", "margin-right", "margin-left",
               "padding-right", "padding-left", "text-indent", "direction", "font-weight", "font-style", "text-decoration",
               "width", "min-width", "border", "vertical-align"}
SAFE_VALUE = re.compile(r"^[#\w\s.,%'\"()+-]{1,120}$", re.UNICODE)
BAD_VALUE = re.compile(r"url\s*\(|expression|javascript|\\|/\*|@import|behavior", re.IGNORECASE)
NUMBER = re.compile(r"^\d{1,3}$")
LOOKS_RICH = re.compile(r"^\s*<(p|h[1-3]|ul|ol|table|div|blockquote|hr)[\s>]", re.IGNORECASE)


def is_rich(text):
    return bool(text) and bool(LOOKS_RICH.match(text))


def _style(value):
    kept = []
    for part in value.split(";"):
        if ":" not in part:
            continue
        name, _sep, raw = part.partition(":")
        name, raw = name.strip().lower(), raw.strip()
        if name in STYLE_PROPS and raw and SAFE_VALUE.match(raw) and not BAD_VALUE.search(raw):
            kept.append(f"{name}: {raw}")
    return "; ".join(kept)


class _Cleaner(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.out, self.stack, self.skip = [], [], 0

    def handle_starttag(self, tag, attrs):
        tag = tag.lower()
        if tag in DROP_WITH_CONTENT:
            self.skip += 1
            return
        if self.skip or tag not in TAGS:
            return
        parts = []
        for name, value in attrs:
            name = (name or "").lower()
            if name not in ATTRS or value is None:
                continue
            if name == "style":
                value = _style(value)
            elif name == "dir":
                value = value if value in ("rtl", "ltr", "auto") else ""
            elif name in ("colspan", "rowspan", "start"):
                value = value if NUMBER.match(value) else ""
            elif name == "data-colwidth":
                value = value if re.fullmatch(r"[\d,]{1,40}", value) else ""
            elif name == "class":
                value = " ".join(item for item in value.split() if item in CLASSES)
            if value:
                parts.append(f' {name}="{html.escape(value, quote=True)}"')
        self.out.append(f"<{tag}{''.join(parts)}>")
        if tag not in VOID:
            self.stack.append(tag)

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)
        if tag.lower() in TAGS and tag.lower() not in VOID and self.stack and self.stack[-1] == tag.lower():
            self.handle_endtag(tag)

    def handle_endtag(self, tag):
        tag = tag.lower()
        if tag in DROP_WITH_CONTENT:
            self.skip = max(0, self.skip - 1)
            return
        if self.skip or tag not in TAGS or tag in VOID or tag not in self.stack:
            return
        while self.stack:
            top = self.stack.pop()
            self.out.append(f"</{top}>")
            if top == tag:
                break

    def handle_data(self, data):
        if not self.skip:
            self.out.append(html.escape(data, quote=False))

    def result(self):
        while self.stack:
            self.out.append(f"</{self.stack.pop()}>")
        return "".join(self.out)


def clean(text):
    """ينظّف HTML المحرر. النص العادي يعود كما هو."""
    if not is_rich(text):
        return text
    cleaner = _Cleaner()
    cleaner.feed(text)
    cleaner.close()
    return cleaner.result()


def fill(text, values):
    """يملأ الحقول. في النص المنسّق تُهرَّب القيم حتى لا تُحقن وسوم عبر بيانات الكتاب."""
    rich = is_rich(text)
    for key, value in values.items():
        text = text.replace("{{" + key + "}}", html.escape(value, quote=False) if rich else value)
    return text
