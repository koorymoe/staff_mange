"""مقارنة أسماء المؤسسات: تطبيع آمن للتطابق المؤكد، ومقارنة أوسع للتحذير فقط.

التطابق المؤكد (يُرفض): الاسم المطبّع يساوي اسماً أو اسماً بديلاً لمؤسسة تحت الجهة الأم نفسها.
التشابه (تحذير فقط): تطابق بعد تجاهل «ال» والمسافات، أو احتواء اسم في آخر. لا يعني أنها المؤسسة نفسها، ولا يُدمج شيء.
"""

import re

_DIACRITICS = re.compile(r"[ؐ-ًؚ-ٰٟۖ-ۭـ]")
_LETTERS = str.maketrans({"أ": "ا", "إ": "ا", "آ": "ا", "ٱ": "ا", "ة": "ه", "ى": "ي", "ؤ": "و", "ئ": "ي", "ک": "ك", "ی": "ي",
                          "گ": "ك", "ژ": "ز", "پ": "ب", "چ": "ج"})
_PUNCTUATION = re.compile(r"[\s\-_.,،:;/\\()\"'«»]+")


def normalize(name):
    """تطبيع التطابق المؤكد: الحروف المتكافئة والتشكيل والمسافات وحالة الأحرف اللاتينية. لا يحذف كلمات."""
    text = _DIACRITICS.sub("", (name or "").strip()).translate(_LETTERS).casefold()
    return _PUNCTUATION.sub(" ", text).strip()


def loose(name):
    """مفتاح التشابه للتحذير فقط: بلا «ال» في أول الكلمات وبلا مسافات."""
    words = [re.sub(r"^ال(?=..)", "", word) for word in normalize(name).split()]
    return "".join(words)


def similar(a, b):
    first, second = loose(a), loose(b)
    if not first or not second:
        return False
    if first == second:
        return True
    shorter, longer = sorted((first, second), key=len)
    return len(shorter) >= 5 and shorter in longer
