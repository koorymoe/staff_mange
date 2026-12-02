"""خريطة إحصائية موحّدة لكل التطبيقات: كل مصدر يعطي صفوفاً (محافظة، قضاء، مؤشرات)، وهذا الملف يجمعها حسب المنطقة.

التطبيقات التي لا تحمل موقعاً تُوزَّع حسب سكن الشخص المرتبط (عنوان السكن في apps.profile). أعداد فقط، بلا أسماء أو عناوين.
"""

import datetime

from django.core.exceptions import ObjectDoesNotExist, PermissionDenied
from django.db.models import Q
from django.utils import timezone

from .models import AdministrativeDivision

GOVERNORATE, DISTRICT = "governorate", "district"


# --- من أي تقسيم إلى (محافظة، قضاء) بالصعود في الشجرة؛ الشجرة صغيرة فتُحمَّل مرة واحدة ---

def resolver():
    nodes = {row["pk"]: (row["parent_id"], row["division_type__code"])
             for row in AdministrativeDivision.objects.values("pk", "parent_id", "division_type__code")}

    def place(division_id):
        governorate = district = None
        node = division_id
        while node is not None and node in nodes:
            parent, kind = nodes[node]
            if kind == DISTRICT:
                district = node
            elif kind == GOVERNORATE:
                governorate = node
            node = parent
        return governorate, district
    return place


def residence(user_ids):
    from apps.profile.models import ProfileAddress

    place = resolver()
    return {user_id: place(division_id) for user_id, division_id in ProfileAddress.objects.filter(
        profile__user_id__in=list(user_ids), administrative_division__isnull=False).values_list("profile__user_id", "administrative_division_id")}


# --- التجميع: المحافظات أو أقضية محافظة واحدة، مع إجمالي المنطقة المختارة ---

def _place(division):
    return {"id": division.pk, "code": division.code, "name_ar": division.name_ar, "name_en": division.name_en}


def distribute(rows, metrics, governorate_id=None, district_id=None):
    blank = lambda: {key: 0 for key in metrics}  # noqa: E731

    def add(bucket, values):
        for key in metrics:
            bucket[key] += values.get(key, 0)

    scope = None
    if governorate_id is not None:
        scope = AdministrativeDivision.objects.filter(pk=governorate_id, division_type__code=GOVERNORATE).first()
        if scope is None:
            raise ObjectDoesNotExist("لا توجد محافظة بهذا المعرّف.")
    if district_id is not None and (scope is None or not scope.children.filter(pk=district_id).exists()):
        raise ObjectDoesNotExist("القضاء لا يتبع المحافظة المختارة.")

    totals, unplaced_all = blank(), blank()
    for row in rows:
        add(totals, row["values"])
        if row["governorate"] is None:
            add(unplaced_all, row["values"])

    if scope is None:
        regions = AdministrativeDivision.objects.filter(division_type__code=GOVERNORATE, is_active=True).order_by("name_ar")
        key, in_scope = "governorate", rows
    else:
        regions = scope.children.filter(division_type__code=DISTRICT, is_active=True).order_by("name_ar")
        key, in_scope = "district", [row for row in rows if row["governorate"] == scope.pk]

    counts = {region.pk: blank() for region in regions}
    unplaced, area = blank(), blank()
    for row in in_scope:
        add(counts[row[key]] if row[key] in counts else unplaced, row["values"])
        if district_id is None or row["district"] == district_id:
            add(area, row["values"])
    return {
        "level": key, "scope": _place(scope) if scope else None, "district": district_id, "metrics": list(metrics),
        "totals": totals, "area": area, "unplaced": unplaced, "unplaced_all": unplaced_all,
        "regions": [{**_place(region), **counts[region.pk]} for region in regions],
    }


# --- المصادر: لكل تطبيق صلاحيته ومؤشراته ---

def _holds(actor, *codes):
    if actor.is_superuser:
        return True
    from apps.authorization import engine

    return bool(set(codes) & set(engine.held_codes(actor)))


def _by_person(pairs, homes):
    """pairs: (user_id, values) → صفوف موزّعة حسب سكن الشخص."""
    rows = []
    for user_id, values in pairs:
        governorate, district = homes.get(user_id, (None, None))
        rows.append({"governorate": governorate, "district": district, "values": values})
    return rows


def users_source(actor):
    from apps.accounts.services.management import visible_users

    if not _holds(actor, "accounts.view_user"):
        raise PermissionDenied("عرض الحسابات يحتاج صلاحية accounts.view_user.")
    from apps.accounts.models import User

    accounts = User.objects.all() if actor.is_superuser else visible_users(actor)
    people = list(accounts.prefetch_related("user_types"))
    homes = residence(user.pk for user in people)
    pairs = []
    for user in people:
        kinds = {kind.code for kind in user.user_types.all()}
        pairs.append((user.pk, {"total": 1, "active": int(user.is_active), "inactive": int(not user.is_active),
                                "students": int("student" in kinds), "employees": int("employee" in kinds),
                                "teaching": int("teaching_staff" in kinds)}))
    return ["total", "active", "inactive", "students", "employees", "teaching"], _by_person(pairs, homes)


def institutions_source(actor):
    from apps.hr.models import Qualification
    from apps.institution.models import Institution

    place = resolver()
    graduates = {}
    for institution_id in Qualification.objects.filter(institution__isnull=False).values_list("institution_id", flat=True):
        graduates[institution_id] = graduates.get(institution_id, 0) + 1
    rows = []
    for item in Institution.objects.all().values("pk", "is_active", "administrative_division_id"):
        governorate, district = place(item["administrative_division_id"]) if item["administrative_division_id"] else (None, None)
        rows.append({"governorate": governorate, "district": district,
                     "values": {"total": 1, "active": int(item["is_active"]), "graduates": graduates.get(item["pk"], 0)}})
    return ["total", "active", "graduates"], rows


def archive_source(actor):
    from django.apps import apps

    # الأرشفة مستقلة لا يستوردها أحد؛ تُسأل عبر سجل التطبيقات.
    letters = apps.get_app_config("archive").letter_counts(actor)
    homes = residence({row["created_by_id"] for row in letters})
    pairs = [(row["created_by_id"], {"total": 1, "incoming": int(row["direction"] == "IN"), "outgoing": int(row["direction"] == "OUT"),
                                     "archived": int(row["state"] == "ARCHIVED")}) for row in letters]
    return ["total", "incoming", "outgoing", "archived"], _by_person(pairs, homes)


def notifications_source(actor):
    from apps.notifications.models import NotificationDelivery

    deliveries = NotificationDelivery.objects.all()
    if not actor.is_superuser:
        if not _holds(actor, "notifications.send_notification"):
            raise PermissionDenied("خريطة التبليغات لمن يرسل التبليغات.")
        deliveries = deliveries.filter(notification__sender=actor)
    rows = list(deliveries.values("recipient_id", "read_at", "acknowledged_at"))
    homes = residence({row["recipient_id"] for row in rows})
    pairs = [(row["recipient_id"], {"deliveries": 1, "read": int(row["read_at"] is not None),
                                    "unread": int(row["read_at"] is None), "acknowledged": int(row["acknowledged_at"] is not None)})
             for row in rows]
    return ["deliveries", "read", "unread", "acknowledged"], _by_person(pairs, homes)


def activity_source(actor):
    from apps.audit.models import AuditLog

    if not actor.is_superuser:
        raise PermissionDenied("خريطة سجل الحركة لمدير النظام.")
    since = timezone.now() - datetime.timedelta(days=30)
    rows = list(AuditLog.objects.filter(actor__isnull=False).values("actor_id", "action", "created_at"))
    homes = residence({row["actor_id"] for row in rows})
    changing = {"CREATE", "UPDATE", "SOFT_DELETE", "DELETE", "RESTORE"}
    pairs = [(row["actor_id"], {"events": 1, "logins": int(row["action"] == "LOGIN"), "changes": int(row["action"] in changing),
                                "last30": int(row["created_at"] >= since)}) for row in rows]
    return ["events", "logins", "changes", "last30"], _by_person(pairs, homes)


SOURCES = {
    "users": users_source, "institutions": institutions_source, "archive": archive_source,
    "notifications": notifications_source, "activity": activity_source,
}


def statistics(actor, source, governorate_id=None, district_id=None):
    if source not in SOURCES:
        raise ObjectDoesNotExist("مصدر غير معروف.")
    metrics, rows = SOURCES[source](actor)
    return {"source": source, **distribute(rows, metrics, governorate_id, district_id)}


__all__ = ["statistics", "SOURCES", "residence", "resolver", "Q"]
