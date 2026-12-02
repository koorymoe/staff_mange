"""البحث والإحصاءات والتصدير. كل الحساب في القاعدة (تجميعات)، وعلى النطاق المسموح فقط.

- أساس التاريخ: تاريخ النشاط الفعلي start_date، لا تاريخ إنشاء السجل.
- «من/إلى» شاملتان للطرفين؛ السنة والشهر من start_date.
- عدد الموظفين = موظفون متميزون (COUNT DISTINCT user)، لا عدد سجلات المشاركة.
- الإحصاءات للنشاطات المسجَّلة فقط (الملغى مستبعد).
"""

import datetime

from django.db.models import Count, Q, Sum
from django.db.models.functions import ExtractMonth, ExtractYear
from django.utils import timezone

from apps.organisation.models import OrganisationUnit, UnitMembership

from . import access
from .codes import VIEW_REPORTS
from .models import Activity, ActivityParticipant


def subtree(unit_id):
    ids, frontier = {unit_id}, [unit_id]
    while frontier:
        frontier = list(OrganisationUnit.objects.filter(parent_id__in=frontier).values_list("pk", flat=True))
        ids.update(frontier)
    return ids


def current_units(user_ids):
    """وحدات انتماء كل موظف اليوم (لتصفية اختيار المشاركين بالوحدة)."""
    today = timezone.localdate()
    found = {}
    for user_id, unit_id in UnitMembership.objects.filter(
        Q(end_date__isnull=True) | Q(end_date__gte=today), profile__user_id__in=user_ids, is_active=True, start_date__lte=today,
    ).values_list("profile__user_id", "organisation_unit_id"):
        found.setdefault(user_id, []).append(unit_id)
    return found


def _date(value):
    try:
        return datetime.date.fromisoformat((value or "").strip())
    except ValueError:
        return None


def _int(value):
    value = (value or "").strip()
    return int(value) if value.isdigit() else None


def unit_filter(params):
    """وحدة المشارك يوم النشاط، ومعها ما تحتها (افتراضياً) — للكلية تشمل أقسامها."""
    unit = _int(params.get("unit"))
    if unit is None:
        return None
    return subtree(unit) if params.get("subunits", "true") != "false" else {unit}


def _person_text(text):
    return (Q(user__profile__display_name__icontains=text) | Q(user__username__icontains=text)
            | Q(user__employee_number__icontains=text))


def search(rows, params, reach=None):
    """reach: شرط المشاركات التي يصل إليها المستخدم (access.reach_q). البحث بالموظف أو الوحدة أو نوع المشاركة
    يطابق هذه المشاركات فقط، فلا يكشف وجود موظف خارج النطاق في نشاط."""

    def matching(condition):
        shares = ActivityParticipant.objects.filter(condition)
        if reach is not None:
            shares = shares.filter(reach)
        return shares.values("activity_id")

    text = (params.get("q") or "").strip()
    if text:
        rows = rows.filter(Q(title__icontains=text) | Q(description__icontains=text) | Q(location__icontains=text)
                           | Q(organizer__icontains=text) | Q(pk__in=matching(_person_text(text))))
    employee = (params.get("employee") or "").strip()
    if employee.isdigit():
        rows = rows.filter(pk__in=matching(Q(user_id=int(employee))))
    elif employee:
        rows = rows.filter(pk__in=matching(_person_text(employee)))
    kind = _int(params.get("type"))
    if kind is not None:
        rows = rows.filter(activity_type_id=kind)
    role = (params.get("role") or "").strip()
    if role:
        rows = rows.filter(pk__in=matching(Q(role=role)))
    units = unit_filter(params)
    if units is not None:
        rows = rows.filter(pk__in=matching(Q(unit_at_activity_id__in=units)))
    organizing = _int(params.get("organizing_unit"))
    if organizing is not None:
        rows = rows.filter(organizing_unit_id__in=subtree(organizing))
    year = _int(params.get("year"))
    if year is not None:
        rows = rows.filter(start_date__year=year)
    month = _int(params.get("month"))
    if month is not None and 1 <= month <= 12:
        rows = rows.filter(start_date__month=month)
    start, end = _date(params.get("from")), _date(params.get("to"))
    if start:
        rows = rows.filter(start_date__gte=start)
    if end:
        rows = rows.filter(start_date__lte=end)
    # للتقويم فقط: كل نشاط تتقاطع أيامه مع الفترة (الممتد بين شهرين يظهر في الشهرين). التقارير تبقى على تاريخ البداية.
    span_start, span_end = _date(params.get("span_from")), _date(params.get("span_to"))
    if span_start:
        rows = rows.filter(Q(end_date__gte=span_start) | Q(end_date__isnull=True, start_date__gte=span_start))
    if span_end:
        rows = rows.filter(start_date__lte=span_end)
    if params.get("no_attachment") == "true":
        rows = rows.filter(attachments__isnull=True)
    state = (params.get("state") or "").strip()
    if state in Activity.State.values:
        rows = rows.filter(state=state)
    return rows


def _participants(rows, params, actor=None, code=VIEW_REPORTS):
    """المشاركات المحسوبة: في النشاطات المختارة، ومقيّدة بالوحدة والموظف إن اختيرا.

    صاحب النطاق المحدود لا يُحسب له ولا يُسمّى من هو خارج نطاقه، ولو شارك في نشاط مسجَّل في وحدته:
    يُحسب المشارك إن كان اليوم ضمن نطاقه، أو كانت وحدته يوم النشاط ضمن نطاقه."""
    shares = ActivityParticipant.objects.filter(activity__in=rows.values("pk"))
    if actor is not None:
        shares = access.reachable(actor, code, shares)
    units = unit_filter(params)
    if units is not None:
        shares = shares.filter(unit_at_activity_id__in=units)
    employee = (params.get("employee") or "").strip()
    if employee.isdigit():
        shares = shares.filter(user_id=int(employee))
    return shares


def report_rows(actor, params):
    rows = access.visible(actor, VIEW_REPORTS).filter(state=Activity.State.ACTIVE)
    # span_* للتقويم فقط؛ التقارير على تاريخ البداية دائماً.
    params = {key: value for key, value in params.items() if key not in ("state", "span_from", "span_to")}
    return search(rows, params, access.reach_q(actor, VIEW_REPORTS))


def _named(row_id, names):
    name = names.get(row_id)
    return {"id": row_id, "name_ar": name[0] if name else None, "name_en": name[1] if name else None,
            "parent": name[2] if name else None}


def report(actor, params):
    rows = report_rows(actor, params)
    ids = rows.order_by().values("pk")
    base = Activity.objects.filter(pk__in=ids)
    shares = _participants(rows, params, actor)
    totals = base.aggregate(activities=Count("pk"), hours=Sum("hours"))
    unit_rows = list(shares.values("unit_at_activity_id").annotate(
        activities=Count("activity_id", distinct=True), employees=Count("user_id", distinct=True)).order_by("-activities"))
    organizing_rows = list(base.values("organizing_unit_id").annotate(activities=Count("pk")).order_by("-activities"))
    unit_ids = {row["unit_at_activity_id"] for row in unit_rows} | {row["organizing_unit_id"] for row in organizing_rows}
    names = {pk: (ar, en, parent) for pk, ar, en, parent in
             OrganisationUnit.objects.filter(pk__in=unit_ids - {None}).values_list("pk", "name_ar", "name_en", "parent_id")}
    return {
        "totals": {
            "activities": totals["activities"],
            "participations": shares.count(),
            "employees": shares.values("user_id").distinct().count(),
            "hours": float(totals["hours"] or 0),
            "without_evidence": base.filter(attachments__isnull=True).count(),
        },
        "by_type": _by_type(base, shares),
        "by_year": list(base.annotate(year=ExtractYear("start_date")).values("year").annotate(activities=Count("pk")).order_by("year")),
        "by_month": list(base.annotate(year=ExtractYear("start_date"), month=ExtractMonth("start_date"))
                         .values("year", "month").annotate(activities=Count("pk")).order_by("year", "month")),
        "by_role": list(shares.values("role").annotate(participations=Count("pk"), employees=Count("user_id", distinct=True))
                        .order_by("-participations")),
        "by_unit": [{**_named(row["unit_at_activity_id"], names), "activities": row["activities"], "employees": row["employees"]}
                    for row in unit_rows],
        "by_organizing_unit": [{**_named(row["organizing_unit_id"], names), "activities": row["activities"]} for row in organizing_rows],
        "top_employees": [
            {"id": row["user_id"], "name": row["user__profile__display_name"] or row["user__username"],
             "employee_number": row["user__employee_number"], "activities": row["activities"]}
            for row in shares.values("user_id", "user__profile__display_name", "user__username", "user__employee_number")
            .annotate(activities=Count("activity_id", distinct=True)).order_by("-activities", "user_id")[:10]
        ],
        "years": sorted({year for year in access.visible(actor, VIEW_REPORTS).filter(state=Activity.State.ACTIVE)
                         .annotate(year=ExtractYear("start_date")).values_list("year", flat=True)}),
    }


def _by_type(base, shares):
    """النشاطات من الأساس، والموظفون المتميزون من المشاركات المحسوبة نفسها (فتطابق الإجمالي والنطاق)."""
    employees = dict(shares.values("activity__activity_type_id").annotate(n=Count("user_id", distinct=True))
                     .values_list("activity__activity_type_id", "n"))
    rows = base.values("activity_type_id", "activity_type__name_ar", "activity_type__name_en").annotate(
        activities=Count("pk", distinct=True)).order_by("-activities")
    return [{"id": row["activity_type_id"], "name_ar": row["activity_type__name_ar"], "name_en": row["activity_type__name_en"],
             "activities": row["activities"], "employees": employees.get(row["activity_type_id"], 0)} for row in rows]


# --- التصدير ---

DETAIL_HEADERS = ["رقم النشاط", "العنوان", "النوع", "تاريخ النشاط", "تاريخ الانتهاء", "الأيام", "الساعات", "المكان",
                  "الجهة المنظِّمة", "الوحدة المسجِّلة", "الموظف", "الرقم الوظيفي", "نوع المشاركة", "الوحدة يوم النشاط",
                  "المرفقات", "تاريخ التسجيل"]


def _name(user):
    profile = getattr(user, "profile", None)
    return (profile.name if profile else "") or user.username


def export_detail(actor, params):
    """صف لكل مشاركة، بالفلاتر نفسها."""
    rows = report_rows(actor, params).annotate(files=Count("attachments", distinct=True))
    files = dict(rows.values_list("pk", "files"))
    shares = _participants(rows, params, actor).select_related(
        "activity__activity_type", "activity__organizing_unit", "user__profile", "unit_at_activity",
    ).order_by("-activity__start_date", "activity_id", "pk")
    for share in shares.iterator(chunk_size=500):
        item = share.activity
        yield [item.pk, item.title, item.activity_type.name_ar, item.start_date.isoformat(),
               item.end_date.isoformat() if item.end_date else "", item.days, item.hours if item.hours is not None else "",
               item.location, item.organizer, item.organizing_unit.name_ar or item.organizing_unit.name_en,
               _name(share.user), share.user.employee_number or "", share.get_role_display(),
               (share.unit_at_activity.name_ar or share.unit_at_activity.name_en) if share.unit_at_activity else "",
               files.get(item.pk, 0), item.created_at.date().isoformat()]


def export_summary(actor, params):
    """تقرير إحصائي: الإجماليات ثم التوزيعات، صفوفاً (القسم، البند، العدد، الموظفون)."""
    data = report(actor, params)
    totals = data["totals"]
    yield ["القسم", "البند", "النشاطات", "الموظفون"]
    yield ["الإجمالي", "النشاطات", totals["activities"], totals["employees"]]
    yield ["الإجمالي", "المشاركات", totals["participations"], ""]
    yield ["الإجمالي", "الساعات", totals["hours"], ""]
    yield ["الإجمالي", "بلا مستند إثبات", totals["without_evidence"], ""]
    for row in data["by_type"]:
        yield ["حسب النوع", row["name_ar"] or row["name_en"], row["activities"], row["employees"]]
    for row in data["by_year"]:
        yield ["حسب السنة", row["year"], row["activities"], ""]
    for row in data["by_month"]:
        yield ["حسب الشهر", f"{row['year']}-{row['month']:02d}", row["activities"], ""]
    for row in data["by_unit"]:
        yield ["حسب وحدة الموظف", row["name_ar"] or row["name_en"] or "بلا وحدة", row["activities"], row["employees"]]
    for row in data["by_organizing_unit"]:
        yield ["حسب الوحدة المسجِّلة", row["name_ar"] or row["name_en"], row["activities"], ""]
    roles = dict(ActivityParticipant.Role.choices)
    for row in data["by_role"]:
        yield ["حسب نوع المشاركة", roles.get(row["role"], row["role"]), row["participations"], row["employees"]]


# --- سجل الموظف ---

def person(actor, user_id, code, reachable_ids=None):
    """نشاطات موظف داخل نطاقك، مع إحصاء سنوي (المسجَّلة فقط)."""
    rows = access.visible(actor, code).filter(participants__user_id=user_id).distinct()
    if reachable_ids is not None and not access.everyone(actor, code) and not _in_scope_today(actor, code, user_id):
        rows = rows.filter(pk__in=reachable_ids)
    active = Activity.objects.filter(pk__in=rows.filter(state=Activity.State.ACTIVE).values("pk"))
    yearly = list(active.annotate(year=ExtractYear("start_date")).values("year")
                  .annotate(activities=Count("pk"), hours=Sum("hours")).order_by("-year"))
    for row in yearly:
        row["hours"] = float(row["hours"] or 0)
    return rows, yearly


def _in_scope_today(actor, code, user_id):
    from django.contrib.auth import get_user_model

    from apps.hr import access as hr_access

    user = get_user_model().objects.filter(pk=user_id).first()
    return user is not None and hr_access.may(actor, code, user)
