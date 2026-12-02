"""قواعد مشتركة للمؤسسات: الفعالية مع الجهة الأم، المحافظة، الاختيار حسب محافظة الدراسة، وفحص الأسماء.

تُستخدم في واجهات الإدارة والاختيار، وتُعاد استخدامها لاحقاً للتحقق عند حفظ الوثائق.
"""

from apps.geo.models import AdministrativeDivision

from .models import Institution, InstitutionAlias
from .normalize import normalize, similar

GOVERNORATE = "governorate"


def governorate_of_division():
    """دالة تعيد محافظة أي تقسيم إداري بالصعود في الشجرة (الشجرة صغيرة فتُحمَّل مرة)."""
    nodes = {row["pk"]: (row["parent_id"], row["division_type__code"])
             for row in AdministrativeDivision.objects.values("pk", "parent_id", "division_type__code")}

    def find(division_id):
        node = division_id
        while node is not None and node in nodes:
            parent, kind = nodes[node]
            if kind == GOVERNORATE:
                return node
            node = parent
        return None
    return find


def _rows():
    return {row["pk"]: row for row in Institution.objects.values(
        "pk", "parent_id", "is_active", "institution_type_id", "administrative_division_id")}


def effectively_active(rows=None):
    """المؤسسة فعّالة فعلاً إذا كانت فعّالة وكل الجهات الأعلى منها فعّالة."""
    rows = rows or _rows()
    result = {}

    def check(pk, seen=()):
        if pk in result:
            return result[pk]
        row = rows.get(pk)
        if row is None or not row["is_active"] or pk in seen:
            result[pk] = False
            return False
        result[pk] = row["parent_id"] is None or check(row["parent_id"], (*seen, pk))
        return result[pk]
    for pk in rows:
        check(pk)
    return {pk for pk, active in result.items() if active}


def study_sites(governorate_id, type_ids, rows=None):
    """المؤسسات (من الأنواع المطلوبة) التي يقع مقرها أو أحد فروعها/كلياتها الفعّالة في المحافظة.

    يعيد {معرّف المؤسسة: [معرّفات المواقع داخل المحافظة]}، والمؤسسة نفسها وكل موقع يجب أن يكونا فعّالين فعلاً.
    """
    rows = rows or _rows()
    active = effectively_active(rows)
    find = governorate_of_division()
    located = {pk for pk in active if rows[pk]["administrative_division_id"] and find(rows[pk]["administrative_division_id"]) == governorate_id}
    result = {}
    for site in located:
        node = site
        while node is not None:
            if node in active and rows[node]["institution_type_id"] in type_ids:
                result.setdefault(node, []).append(site)
            node = rows[node]["parent_id"] if node in rows else None
    return result


def matches_governorate(institution_id, governorate_id, type_ids):
    """التحقق في الباكند: هل تصلح هذه المؤسسة لمحافظة الدراسة هذه؟ (القاعدة نفسها التي تبني قائمة الاختيار)."""
    return institution_id in study_sites(governorate_id, set(type_ids))


# --- فحص الأسماء: تطابق مؤكد يُرفض، وتشابه يُحذَّر منه فقط ---

def name_conflicts(name, parent_id, exclude_pk=None):
    siblings = Institution.objects.filter(parent_id=parent_id)
    if exclude_pk:
        siblings = siblings.exclude(pk=exclude_pk)
    candidates = []
    for item in siblings.only("pk", "name_ar", "name_en"):
        candidates += [(item, item.name_ar, "name"), (item, item.name_en, "name_en")]
    for alias in InstitutionAlias.objects.filter(institution__in=siblings).select_related("institution"):
        candidates.append((alias.institution, alias.alias, "alias"))
    key = normalize(name)
    exact, close = {}, {}
    for item, text, source in candidates:
        if not text:
            continue
        if normalize(text) == key:
            exact.setdefault(item.pk, {"id": item.pk, "name_ar": item.name_ar, "matched": text, "source": source})
        elif similar(text, name):
            close.setdefault(item.pk, {"id": item.pk, "name_ar": item.name_ar, "matched": text, "source": source})
    for pk in exact:
        close.pop(pk, None)
    return list(exact.values()), list(close.values())
