"""توحيد رقم الكتاب للمقارنة فقط؛ الرقم الأصلي يُحفظ كما ورد.

- الأرقام العربية والفارسية ← 0-9.
- تُحذف المسافات وعلامات الاتجاه الخفية.
- الفواصل الشائعة (- – — / \\ . _ ، , :) تصير «/» واحدة، وتُحذف من الطرفين.
- الحروف اللاتينية بحرف كبير. الأصفار البادئة تبقى (قد تكون جزءاً من الرقم).
"""

import re

DIGITS = str.maketrans("٠١٢٣٤٥٦٧٨٩۰۱۲۳۴۵۶۷۸۹", "01234567890123456789")
INVISIBLE = re.compile(r"[\s​-‏‪-‮⁦-⁩﻿]+")
SEPARATORS = re.compile(r"[-‐-―/\\._،,:٫٬]+")


def reference_key(number):
    text = str(number or "").translate(DIGITS)
    text = INVISIBLE.sub("", text)
    text = SEPARATORS.sub("/", text).strip("/")
    return text.upper()


def issuer_key(*, unit_id=None, party_id=None):
    """مفتاح جهة الإصدار: وحدة داخلية U:<id> أو جهة خارجية P:<id>."""
    if unit_id is not None:
        return f"U:{unit_id}"
    if party_id is not None:
        return f"P:{party_id}"
    return ""
