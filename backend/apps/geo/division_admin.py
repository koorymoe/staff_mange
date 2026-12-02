"""إدارة التقسيمات الإدارية من الواجهة: إضافة، تعديل، تعطيل، نقل، واستيراد ملف بمعاينة الفرق.

يعتمد على الحقول الموجودة (parent، is_active، code، division_type) وعلى upsert_administrative_division
نفسها التي يستخدمها أمر الاستيراد، فلا جداول ولا مسارات بيانات مكررة.
"""

import csv
import io
import re
import zipfile
from xml.etree import ElementTree

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .models import AdministrativeDivision, CountryAdministrativeLevel
from .services import upsert_administrative_division

MANAGE_DIVISIONS = "geo.manage_divisions"
MAX_IMPORT_BYTES = 2 * 1024 * 1024
MAX_IMPORT_ROWS = 5000
CODE_LETTERS = {0: "G", 1: "Q", 2: "N"}


# --- الصلاحية: مدير النظام دائماً، أو من يملك geo.manage_divisions ---

def can_manage(actor):
    if not (actor and actor.is_authenticated and actor.is_active):
        return False
    if actor.is_superuser:
        return True
    from apps.authorization import engine

    return MANAGE_DIVISIONS in set(engine.held_codes(actor))


def require_manager(actor):
    if not can_manage(actor):
        raise PermissionDenied("إدارة التقسيمات الإدارية لمدير النظام أو لمن يملك صلاحيتها.")


# --- العمق والنوع والرمز ---

def depth_of(division):
    depth, node = 0, division.parent
    while node is not None:
        depth += 1
        node = node.parent
    return depth


def level_type(country, depth):
    level = CountryAdministrativeLevel.objects.select_related("division_type").filter(country=country, depth=depth).first()
    if level is None:
        raise ValidationError({"parent": "لا يوجد مستوى إداري تحت هذا التقسيم في هذه الدولة."})
    return level.division_type


def next_code(country, parent, depth):
    siblings = AdministrativeDivision.objects.filter(country=country, parent=parent).values_list("code", flat=True)
    prefix = (parent.code if parent else country.code) + CODE_LETTERS.get(depth, "L")
    numbers = [int(match.group(1)) for code in siblings if (match := re.fullmatch(re.escape(prefix) + r"(\d+)", code))]
    return f"{prefix}{(max(numbers, default=0) + 1):02d}"


def _snapshot(division):
    return {"code": division.code, "name_ar": division.name_ar, "name_en": division.name_en, "parent": division.parent_id,
            "is_active": division.is_active, "type": getattr(division.division_type, "code", None)}


def _audit(actor, division, action, event, request=None, **extra):
    record_event(action, actor=actor, target=division, request=request,
                 changes={"event": event, "division": _snapshot(division), **extra})


# --- الإضافة والتعديل والتعطيل والنقل ---

def create_division(*, actor, country, parent=None, name_ar, name_en="", code="", request=None):
    require_manager(actor)
    if parent is not None and parent.country_id != country.pk:
        raise ValidationError({"parent": "التقسيم الأعلى لا يتبع هذه الدولة."})
    if parent is not None and not parent.is_active:
        raise ValidationError({"parent": "لا يُضاف تحت تقسيم معطّل."})
    depth = depth_of(parent) + 1 if parent else 0
    with transaction.atomic():
        code = (code or "").strip() or next_code(country, parent, depth)
        if AdministrativeDivision.objects.filter(country=country, parent=parent, code=code).exists():
            raise ValidationError({"code": "الرمز مستخدم تحت هذا التقسيم."})
        if AdministrativeDivision.objects.filter(country=country, parent=parent, name_ar=name_ar.strip()).exists():
            raise ValidationError({"name_ar": "يوجد تقسيم بهذا الاسم في المكان نفسه."})
        division, _ = upsert_administrative_division(country=country, parent=parent, code=code, name_ar=name_ar.strip(),
                                                     name_en=(name_en or name_ar).strip(), division_type=level_type(country, depth))
        _audit(actor, division, AuditLog.Action.CREATE, "division_created", request)
    return division


def update_division(*, actor, division, name_ar=None, name_en=None, request=None):
    require_manager(actor)
    with transaction.atomic():
        before = _snapshot(division)
        if name_ar is not None:
            name = name_ar.strip()
            if AdministrativeDivision.objects.filter(country=division.country, parent=division.parent, name_ar=name).exclude(pk=division.pk).exists():
                raise ValidationError({"name_ar": "يوجد تقسيم بهذا الاسم في المكان نفسه."})
            division.name_ar = name
        if name_en is not None:
            division.name_en = name_en.strip()
        division.full_clean()
        division.save()
        _audit(actor, division, AuditLog.Action.UPDATE, "division_updated", request, before=before)
    return division


def descendants(division):
    found, layer = [], [division.pk]
    while layer:
        layer = list(AdministrativeDivision.objects.filter(parent_id__in=layer).values_list("pk", flat=True))
        found += layer
    return found


def set_active(*, actor, division, active, request=None):
    """التعطيل يشمل ما تحته حتى لا يبقى قضاء فعّال تحت محافظة معطّلة؛ التفعيل يخص التقسيم وحده ويشترط أن يكون أعلاه فعّالاً."""
    require_manager(actor)
    with transaction.atomic():
        if active and division.parent_id and not division.parent.is_active:
            raise ValidationError({"is_active": "فعّل التقسيم الأعلى أولاً."})
        affected = [division.pk] + ([] if active else descendants(division))
        AdministrativeDivision.objects.filter(pk__in=affected).update(is_active=active)
        division.refresh_from_db()
        _audit(actor, division, AuditLog.Action.RESTORE if active else AuditLog.Action.SOFT_DELETE,
               "division_activated" if active else "division_deactivated", request, affected=len(affected))
    return division, len(affected)


def move_division(*, actor, division, parent, request=None):
    """النقل يغيّر التبعية؛ وإن تغيّر العمق (ناحية صارت قضاءً) يتغيّر النوع، بشرط ألا يكون تحته تقسيمات."""
    require_manager(actor)
    if parent is not None and (parent.pk == division.pk or parent.pk in descendants(division)):
        raise ValidationError({"parent": "لا يُنقل التقسيم تحت نفسه أو تحت ما يتبعه."})
    if parent is not None and parent.country_id != division.country_id:
        raise ValidationError({"parent": "التقسيم الأعلى من دولة أخرى."})
    old_depth, new_depth = depth_of(division), (depth_of(parent) + 1 if parent else 0)
    if old_depth != new_depth and division.children.exists():
        raise ValidationError({"parent": "تغيير مستوى تقسيم تحته تقسيمات غير مسموح؛ انقل ما تحته أولاً."})
    with transaction.atomic():
        before = _snapshot(division)
        division.parent = parent
        division.division_type = level_type(division.country, new_depth)
        if AdministrativeDivision.objects.filter(country=division.country, parent=parent, code=division.code).exclude(pk=division.pk).exists():
            division.code = next_code(division.country, parent, new_depth)
        division.full_clean()
        division.save()
        _audit(actor, division, AuditLog.Action.UPDATE, "division_moved", request, before=before)
    return division


# --- الاستيراد: قراءة CSV أو XLSX، ثم معاينة الفرق، ثم تطبيق ذري ---

COLUMNS = {
    "code": ("code", "الرمز"), "name_ar": ("name_ar", "الاسم بالعربية", "الاسم"),
    "name_en": ("name_en", "الاسم بالإنجليزية"), "parent_code": ("parent_code", "رمز التقسيم الأعلى", "الأعلى"),
}


def _xlsx_rows(data):
    ns = {"m": "http://schemas.openxmlformats.org/spreadsheetml/2006/main"}
    try:
        with zipfile.ZipFile(io.BytesIO(data)) as book:
            shared = []
            if "xl/sharedStrings.xml" in book.namelist():
                for item in ElementTree.fromstring(book.read("xl/sharedStrings.xml")).findall("m:si", ns):
                    shared.append("".join(text.text or "" for text in item.iter(f"{{{ns['m']}}}t")))
            sheet = next(name for name in sorted(book.namelist()) if name.startswith("xl/worksheets/sheet"))
            rows = []
            for row in ElementTree.fromstring(book.read(sheet)).iter(f"{{{ns['m']}}}row"):
                cells = {}
                for cell in row.findall("m:c", ns):
                    ref = re.match(r"([A-Z]+)", cell.get("r", "A")).group(1)
                    column = 0
                    for letter in ref:
                        column = column * 26 + ord(letter) - 64
                    kind, value = cell.get("t"), cell.find("m:v", ns)
                    if kind == "inlineStr":
                        text = "".join(node.text or "" for node in cell.iter(f"{{{ns['m']}}}t"))
                    elif value is None:
                        text = ""
                    elif kind == "s":
                        text = shared[int(value.text)]
                    else:
                        text = value.text or ""
                    cells[column - 1] = text.strip()
                rows.append([cells.get(index, "") for index in range(max(cells, default=-1) + 1)])
            return rows
    except (zipfile.BadZipFile, StopIteration, ElementTree.ParseError, KeyError, ValueError, IndexError):
        raise ValidationError({"file": "تعذّرت قراءة ملف Excel؛ احفظه بصيغة xlsx أو CSV."})


def read_table(upload):
    if upload.size > MAX_IMPORT_BYTES:
        raise ValidationError({"file": "أقصى حجم للملف 2 ميغابايت."})
    data = upload.read()
    name = (upload.name or "").lower()
    if name.endswith(".xlsx"):
        rows = _xlsx_rows(data)
    elif name.endswith(".csv"):
        try:
            text = data.decode("utf-8-sig")
        except UnicodeDecodeError:
            raise ValidationError({"file": "احفظ ملف CSV بترميز UTF-8."})
        rows = [[cell.strip() for cell in row] for row in csv.reader(io.StringIO(text))]
    else:
        raise ValidationError({"file": "المقبول: CSV أو XLSX."})
    rows = [row for row in rows if any(row)]
    if not rows:
        raise ValidationError({"file": "الملف فارغ."})
    header = [cell.strip().lower() for cell in rows[0]]
    index = {}
    for key, aliases in COLUMNS.items():
        for alias in aliases:
            if alias.lower() in header:
                index[key] = header.index(alias.lower())
                break
    if "name_ar" not in index:
        raise ValidationError({"file": "عمود الاسم بالعربية (name_ar) مطلوب."})
    body = rows[1:]
    if len(body) > MAX_IMPORT_ROWS:
        raise ValidationError({"file": f"أقصى عدد صفوف {MAX_IMPORT_ROWS}."})
    return [{key: (row[col] if col < len(row) else "").strip() for key, col in index.items()} | {"line": number}
            for number, row in enumerate(body, start=2)]


def plan_import(country, rows):
    """يطابق كل صف بالرمز، وإن لم يوجد رمز فبالاسم تحت الأعلى نفسه؛ والأعلى يُعرف من parent_code (قد يكون صفاً جديداً في الملف)."""
    existing = {division.code: division for division in AdministrativeDivision.objects.filter(country=country).select_related("parent")}
    file_codes = {row["code"]: row for row in rows if row.get("code")}
    seen, plan = set(), {"new": [], "renamed": [], "unchanged": [], "errors": []}

    def depth_for(code, trail=()):
        if not code:
            return 0
        if code in trail:
            return None
        if code in existing:
            return depth_of(existing[code]) + 1
        if code in file_codes:
            parent_depth = depth_for(file_codes[code].get("parent_code", ""), (*trail, code))
            return None if parent_depth is None else parent_depth + 1
        return None

    for row in rows:
        line, code, parent_code = row["line"], row.get("code", ""), row.get("parent_code", "")
        name_ar, name_en = row.get("name_ar", ""), row.get("name_en", "")
        if not name_ar:
            plan["errors"].append({"line": line, "message": "الاسم بالعربية فارغ."})
            continue
        key = code or f"{parent_code}::{name_ar}"
        if key in seen:
            plan["errors"].append({"line": line, "message": f"صف مكرر: {code or name_ar}."})
            continue
        seen.add(key)
        if parent_code and parent_code not in existing and parent_code not in file_codes:
            plan["errors"].append({"line": line, "message": f"رمز التقسيم الأعلى غير معروف: {parent_code}."})
            continue
        depth = depth_for(parent_code) if parent_code else 0
        if depth is None or not CountryAdministrativeLevel.objects.filter(country=country, depth=depth).exists():
            plan["errors"].append({"line": line, "message": "لا يوجد مستوى إداري بهذا العمق."})
            continue
        current = existing.get(code) if code else next(
            (division for division in existing.values()
             if division.name_ar == name_ar and (division.parent.code if division.parent else "") == parent_code), None)
        item = {"line": line, "code": code or (current.code if current else ""), "name_ar": name_ar,
                "name_en": name_en or (current.name_en if current else name_ar), "parent_code": parent_code, "depth": depth}
        if current is None:
            plan["new"].append(item)
        elif (current.parent.code if current.parent else "") != parent_code:
            plan["errors"].append({"line": line, "message": f"{current.name_ar} موجود تحت تقسيم آخر؛ استخدم «نقل» من الشجرة."})
        elif current.name_ar != name_ar or (name_en and current.name_en != name_en):
            plan["renamed"].append({**item, "old_name_ar": current.name_ar, "old_name_en": current.name_en})
        else:
            plan["unchanged"].append(item)
    touched_parents = {row.get("parent_code", "") for row in rows}
    listed = {item["code"] for group in ("new", "renamed", "unchanged") for item in plan[group] if item["code"]}
    plan["missing"] = [
        {"code": division.code, "name_ar": division.name_ar}
        for division in existing.values()
        if division.is_active and (division.parent.code if division.parent else "") in touched_parents and division.code not in listed
    ]
    return plan


def apply_import(*, actor, country, rows, request=None):
    require_manager(actor)
    plan = plan_import(country, rows)
    if plan["errors"]:
        raise ValidationError({"file": [f"سطر {error['line']}: {error['message']}" for error in plan["errors"][:20]]})
    with transaction.atomic():
        for item in sorted(plan["new"] + plan["renamed"], key=lambda entry: entry["depth"]):
            parent = AdministrativeDivision.objects.get(country=country, code=item["parent_code"]) if item["parent_code"] else None
            code = item["code"] or next_code(country, parent, item["depth"])
            division, created = upsert_administrative_division(
                country=country, parent=parent, code=code, name_ar=item["name_ar"], name_en=item["name_en"],
                division_type=level_type(country, item["depth"]))
            _audit(actor, division, AuditLog.Action.CREATE if created else AuditLog.Action.UPDATE,
                   "division_imported", request)
        record_event(AuditLog.Action.UPDATE, actor=actor, request=request,
                     changes={"event": "divisions_import_applied", "country": country.code, "new": len(plan["new"]),
                              "renamed": len(plan["renamed"]), "unchanged": len(plan["unchanged"])})
    return plan
