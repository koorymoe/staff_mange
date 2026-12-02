from django.core.exceptions import ObjectDoesNotExist, PermissionDenied
from django.utils import timezone

from apps.geo.models import AdministrativeDivision

from . import codes
from .models import DISTRICT, EDUCATION_KINDS, GOVERNORATE, PersonalDocument, PersonalRecord, Qualification
from .services import holds, visible_staff

# --- الحقول التي يُعدّ الملف بها مكتملاً؛ لا تدخل فيها البيانات الصحية ---
COMPLETE_FIELDS = (
    "first_name_ar", "second_name_ar", "third_name_ar", "surname_ar",
    "mother_first_name_ar", "mother_second_name_ar", "birth_date", "birth_governorate",
)


def is_complete(record):
    return record is not None and all(getattr(record, field) not in (None, "") for field in COMPLETE_FIELDS)


def _blank():
    return {"total": 0, "employees": 0, "teaching": 0, "complete": 0, "incomplete": 0,
            "postgrad": 0, "no_degree": 0, "no_documents": 0, "expired": 0}


def _add(bucket, person):
    bucket["total"] += 1
    bucket["employees"] += person["employee"]
    bucket["teaching"] += person["teaching"]
    bucket["complete" if person["complete"] else "incomplete"] += 1
    bucket["postgrad"] += person["degree"] in ("phd", "master")
    bucket["no_degree"] += person["degree"] == "none"
    bucket["no_documents"] += not person["doc_kinds"]
    bucket["expired"] += person["expired"]


AGE_BANDS = (("under_30", 0, 29), ("30_39", 30, 39), ("40_49", 40, 49), ("50_59", 50, 59), ("60_plus", 60, 200))
DEGREE_ORDER = ("phd", "master", "higher_diploma", "bachelor", "diploma", "preparatory")


def _age_band(birth_date, today):
    if birth_date is None:
        return "unknown"
    age = today.year - birth_date.year - ((today.month, today.day) < (birth_date.month, birth_date.day))
    return next((key for key, low, high in AGE_BANDS if low <= age <= high), "unknown")


# --- مؤشرات إضافية للمنطقة المختارة: أعمار، أعلى شهادة، وثائق؛ أعداد فقط ---

def _insights(rows):
    ages = {key: 0 for key, *_ in AGE_BANDS} | {"unknown": 0}
    degrees = {key: 0 for key in DEGREE_ORDER} | {"none": 0}
    docs = {"national_id": 0, "residence_card": 0, "education_docs": 0, "expired": 0, "none": 0}
    for row in rows:
        ages[row["age"]] += 1
        degrees[row["degree"]] += 1
        kinds = row["doc_kinds"]
        docs["national_id"] += "national_id" in kinds
        docs["residence_card"] += "residence_card" in kinds
        docs["education_docs"] += bool(kinds & set(EDUCATION_KINDS))
        docs["expired"] += row["expired"]
        docs["none"] += not kinds
    total = len(rows)
    complete = sum(1 for row in rows if row["complete"])
    return {
        "people": total,
        "completion_rate": round(complete * 100 / total) if total else 0,
        "ages": ages,
        "degrees": degrees,
        "documents": docs,
    }


def _place(division):
    return {"id": division.pk, "code": division.code, "name_ar": division.name_ar, "name_en": division.name_en}


# --- توزيع الكادر حسب محافظة الميلاد، أو حسب أقضية محافظة واحدة؛ أعداد فقط بلا أسماء أو عناوين ---

BASES = ("residence", "birth")


def _residence(user_ids):
    """المحافظة والقضاء من عنوان السكن؛ العنوان يشير إلى أدق مستوى فنصعد منه."""
    from apps.profile.models import ProfileAddress

    places = {}
    rows = ProfileAddress.objects.filter(profile__user_id__in=user_ids, administrative_division__isnull=False).select_related(
        "administrative_division__division_type", "administrative_division__parent__division_type",
        "administrative_division__parent__parent__division_type")
    for address in rows:
        governorate = district = None
        node = address.administrative_division
        while node is not None:
            kind = getattr(node.division_type, "code", None)
            if kind == DISTRICT:
                district = node.pk
            elif kind == GOVERNORATE:
                governorate = node.pk
            node = node.parent
        places[address.profile.user_id] = (governorate, district)
    return places


def distribution(actor, governorate_id=None, district_id=None, basis="residence"):
    if not holds(actor, codes.VIEW_RECORD, codes.CHANGE_RECORD):
        raise PermissionDenied("ليس لديك صلاحية على ملفات الموارد البشرية.")

    scope = None
    if governorate_id is not None:
        scope = AdministrativeDivision.objects.filter(pk=governorate_id, division_type__code=GOVERNORATE).first()
        if scope is None:
            raise ObjectDoesNotExist("لا توجد محافظة بهذا المعرّف.")
    if district_id is not None and (scope is None or not scope.children.filter(pk=district_id).exists()):
        raise ObjectDoesNotExist("القضاء لا يتبع المحافظة المختارة.")

    today = timezone.localdate()
    # التوزيع على من تصل إليهم صلاحية الحساب فقط، بنطاقها.
    visible = visible_staff(actor)
    highest = {}
    for user_id, degree in Qualification.objects.filter(user__in=visible, status=Qualification.Status.GRADUATED).values_list("user_id", "degree"):
        if degree in DEGREE_ORDER and (user_id not in highest or DEGREE_ORDER.index(degree) < DEGREE_ORDER.index(highest[user_id])):
            highest[user_id] = degree
    doc_kinds, expired = {}, set()
    for user_id, kind, expiry in PersonalDocument.objects.filter(user__in=visible).values_list("user_id", "kind", "expiry_date"):
        doc_kinds.setdefault(user_id, set()).add(kind)
        if expiry is not None and expiry < today:
            expired.add(user_id)

    people = visible.prefetch_related("user_types")
    records = {record.user_id: record for record in PersonalRecord.objects.filter(user__in=people)}
    homes = _residence([user.pk for user in people]) if basis == "residence" else {}
    rows = []
    for user in people:
        kinds = {kind.code for kind in user.user_types.all()}
        record = records.get(user.pk)
        rows.append({
            "employee": int("employee" in kinds),
            "teaching": int("teaching_staff" in kinds),
            "complete": is_complete(record),
            "has_record": record is not None,
            "governorate": homes.get(user.pk, (None, None))[0] if basis == "residence" else getattr(record, "birth_governorate_id", None),
            "district": homes.get(user.pk, (None, None))[1] if basis == "residence" else getattr(record, "birth_district_id", None),
            "age": _age_band(getattr(record, "birth_date", None), today),
            "degree": highest.get(user.pk, "none"),
            "doc_kinds": doc_kinds.get(user.pk, set()),
            "expired": user.pk in expired,
        })

    totals = {**_blank(), "no_record": sum(1 for row in rows if not row["has_record"])}
    for row in rows:
        _add(totals, row)

    if scope is None:
        regions = AdministrativeDivision.objects.filter(division_type__code=GOVERNORATE, is_active=True).order_by("name_ar")
        key = "governorate"
        in_scope = rows
    else:
        regions = scope.children.filter(division_type__code=DISTRICT, is_active=True).order_by("name_ar")
        key = "district"
        in_scope = [row for row in rows if row["governorate"] == scope.pk]

    counts = {region.pk: _blank() for region in regions}
    unplaced = _blank()
    for row in in_scope:
        _add(counts[row[key]] if row[key] in counts else unplaced, row)

    focus = [row for row in in_scope if row["district"] == district_id] if district_id is not None else in_scope
    area = _blank()
    for row in focus:
        _add(area, row)

    return {
        "level": key,
        "basis": basis,
        "scope": _place(scope) if scope else None,
        "totals": totals,
        "area": area,
        "unplaced": unplaced,
        "district": district_id,
        "insights": _insights(focus),
        "regions": [{**_place(region), **counts[region.pk]} for region in regions],
    }
