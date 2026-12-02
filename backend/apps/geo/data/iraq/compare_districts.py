"""يقارن قائمة الأقضية الرسمية (districts_2026_list.txt) مع قاعدة البيانات، ويطبع الناقص والزائد وما يطابق نواحي.

تشغيل: python manage.py shell < apps/geo/data/iraq/compare_districts.py
"""

import json
import re
from pathlib import Path

from apps.geo.models import AdministrativeDivision


def norm(text):
    text = re.sub(r"[ً-ْـ]", "", text.strip())
    text = text.translate(str.maketrans({"أ": "ا", "إ": "ا", "آ": "ا", "ة": "ه", "ى": "ي", "گ": "ك", "ژ": "ز", "ک": "ك", "ی": "ي"}))
    text = re.sub(r"^ال", "", text)
    text = re.sub(r"\s+ال", " ", text)
    return text.replace(" ", "")


ALIASES = {norm(k): norm(v) for k, v in {
    "عانة": "عنه", "أبي الخصيب": "ابي الخصيب", "الديوانية": "الديوانيه", "الحلة": "الحله", "بعقوبة": "بعقوبه",
}.items()}

path = Path("apps/geo/data/iraq/districts_2026_list.txt")
result = []
for line in path.read_text(encoding="utf-8").splitlines():
    if not line.strip():
        continue
    governorate_name, names = line.split("|")
    wanted = [name.strip() for name in names.split("،") if name.strip()]
    governorate = next((row for row in AdministrativeDivision.objects.filter(division_type__code="governorate")
                        if norm(row.name_ar) == norm(governorate_name)), None)
    if governorate is None:
        result.append({"governorate": governorate_name, "error": "المحافظة غير موجودة"})
        continue
    districts = list(governorate.children.filter(division_type__code="district"))
    subdistricts = list(AdministrativeDivision.objects.filter(parent__in=districts, division_type__code="subdistrict").select_related("parent"))
    have = {norm(row.name_ar): row for row in districts}
    found, missing, as_sub = [], [], []
    for name in wanted:
        key = ALIASES.get(norm(name), norm(name))
        if key in have:
            found.append({"name": name, "db": have[key].name_ar, "code": have[key].code})
            continue
        sub = next((row for row in subdistricts if norm(row.name_ar) == key or norm(row.name_ar) == "مركز" + key), None)
        if sub:
            as_sub.append({"name": name, "subdistrict": sub.name_ar, "code": sub.code, "under": sub.parent.name_ar})
        else:
            missing.append(name)
    matched = {item["code"] for item in found}
    extra = [{"name": row.name_ar, "code": row.code} for row in districts if row.code not in matched]
    result.append({"governorate": governorate.name_ar, "code": governorate.code, "found": len(found),
                   "missing": missing, "as_subdistrict": as_sub, "extra_in_db": extra})
print(json.dumps(result, ensure_ascii=False, indent=1))
