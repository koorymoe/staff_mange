"""مؤشرات التكليفات للإدارة. كل الحساب في القاعدة، وعلى النطاق المسموح فقط، والمهام الشخصية خارجها.

قواعد الإنصاف (مقصودة):
- لا ترتيب ولا درجة ولا «تقييم» لأحد: المؤشرات تشغيلية، تُعرض مع حجم العمل ونوعه ومدده معاً.
- كل نسبة تُعرض مع مقامها (من كم مهمة)، فلا تُقارن نسبة من 3 مهام بنسبة من 30 كأنهما سواء.
- التأخير يُقاس بالموعد المحتسب (يراعي سياسة استثناء التوقف).
"""

import datetime

from django.db.models import Avg, Count, DurationField, ExpressionWrapper, F, Q, Sum
from django.db.models.functions import TruncMonth
from django.utils import timezone

from .models import Assignment, AssignmentEvent, AssignmentMember

S = Assignment.Status


def _days(value):
    """مدة (timedelta) ← أيام بكسر عشري واحد."""
    if value is None:
        return None
    return round(value.total_seconds() / 86400, 1)


def _rate(part, whole):
    return round(part * 100 / whole) if whole else None


def report(rows, today=None, period="month", periods=6):
    today = today or timezone.localdate()
    rows = Assignment.objects.filter(pk__in=rows.values("pk")).exclude(kind=Assignment.Kind.PERSONAL).exclude(status=S.DRAFT)
    done = rows.filter(status=S.DONE)
    dated = done.filter(effective_due__isnull=False)
    on_time = dated.filter(completed_at__date__lte=F("effective_due")).count()
    late_done = dated.filter(completed_at__date__gt=F("effective_due"))
    overdue = rows.filter(status__in=Assignment.OPEN, effective_due__lt=today)
    duration = ExpressionWrapper(F("completed_at") - F("assigned_at"), output_field=DurationField())
    returned_ids = AssignmentEvent.objects.filter(assignment__in=rows, kind=AssignmentEvent.Kind.RETURNED).values("assignment_id")

    # متوسط التأخير بالأيام: للمفتوحة المتأخرة حتى اليوم، وللمنجزة متأخرة حتى إنجازها.
    open_delays = [(today - due).days for due in overdue.values_list("effective_due", flat=True)]
    done_delays = [(timezone.localtime(at).date() - due).days for at, due in late_done.values_list("completed_at", "effective_due")]

    totals = {
        "all": rows.count(),
        "open": rows.filter(status__in=Assignment.OPEN).count(),
        "done": done.count(),
        "cancelled": rows.filter(status=S.CANCELLED).count(),
        "with_deadline": dated.count(),
        "done_on_time": on_time,
        "done_late": late_done.count(),
        "on_time_rate": _rate(on_time, dated.count()),
        "late_rate": _rate(late_done.count(), dated.count()),
        "avg_duration_days": _days(done.filter(assigned_at__isnull=False).aggregate(value=Avg(duration))["value"]),
        "overdue": overdue.count(),
        "avg_open_delay_days": round(sum(open_delays) / len(open_delays), 1) if open_delays else None,
        "avg_done_delay_days": round(sum(done_delays) / len(done_delays), 1) if done_delays else None,
        "returned": rows.filter(pk__in=returned_ids).count(),
        "return_events": AssignmentEvent.objects.filter(assignment__in=rows, kind=AssignmentEvent.Kind.RETURNED).count(),
    }

    return {
        "totals": totals,
        "by_status": list(rows.values("status").annotate(count=Count("pk")).order_by("status")),
        "by_priority": list(rows.values("priority").annotate(count=Count("pk")).order_by("priority")),
        "by_assigner": _by_assigner(rows, today),
        "by_unit": _by_unit(rows, today, duration),
        "open_by_owner": _open_by_owner(rows, today),
        "stage_delays": _stage_delays(rows, today),
        "periods": _periods(rows, today, period, periods),
    }


def _summary(qs, today):
    """حجم العمل ونوعه ومدده لمجموعة: لا رقم واحد يختصرها."""
    dated = qs.filter(status=S.DONE, effective_due__isnull=False)
    on_time = dated.filter(completed_at__date__lte=F("effective_due")).count()
    return {
        "count": qs.count(),
        "open": qs.filter(status__in=Assignment.OPEN).count(),
        "done": qs.filter(status=S.DONE).count(),
        "overdue": qs.filter(status__in=Assignment.OPEN, effective_due__lt=today).count(),
        "on_time_rate": _rate(on_time, dated.count()),
        "rated_of": dated.count(),
        "hours": float(qs.aggregate(value=Sum("estimated_hours"))["value"] or 0),
        "urgent": qs.filter(priority__in=["HIGH", "URGENT"]).count(),
        "staged": qs.filter(subtasks__isnull=False).distinct().count(),
    }


def _by_assigner(rows, today):
    """الجهة المكلِّفة: من أصدر المهام، ولأي وحدات."""
    result = []
    for row in rows.values("created_by_id", "created_by__display_name", "created_by__user__username").annotate(n=Count("pk")).order_by("-n")[:20]:
        qs = rows.filter(created_by_id=row["created_by_id"])
        result.append({"id": row["created_by_id"], "name": row["created_by__display_name"] or row["created_by__user__username"],
                       **_summary(qs, today), "units": qs.values("unit_id").distinct().count()})
    return result


def _by_unit(rows, today, duration):
    """الوحدة المنفّذة (المالكة أو المكلَّفة): الحجم والنوع والمدد معاً."""
    result = []
    for row in rows.values("unit_id", "unit__name_ar", "unit__name_en").annotate(n=Count("pk")).order_by("-n")[:30]:
        qs = rows.filter(unit_id=row["unit_id"])
        avg = qs.filter(status=S.DONE, assigned_at__isnull=False).aggregate(value=Avg(duration))["value"]
        result.append({"id": row["unit_id"], "name_ar": row["unit__name_ar"], "name_en": row["unit__name_en"], **_summary(qs, today),
                       "avg_duration_days": _days(avg)})
    return result


def _open_by_owner(rows, today):
    """المفتوحة حسب المسؤول الرئيسي، مع حجمها ونوعها: عدد، وساعات متوقعة، وعاجلة، ومرحلية، ومتأخرة."""
    open_rows = rows.filter(status__in=Assignment.OPEN)
    leads = AssignmentMember.objects.filter(assignment__in=open_rows, is_lead=True)
    result = []
    for row in leads.values("user_id", "user__profile__display_name", "user__username").annotate(n=Count("assignment_id")).order_by("-n")[:30]:
        qs = open_rows.filter(members__user_id=row["user_id"], members__is_lead=True)
        result.append({
            "id": row["user_id"], "name": row["user__profile__display_name"] or row["user__username"],
            "open": qs.count(), "overdue": qs.filter(effective_due__lt=today).count(),
            "on_hold": qs.filter(status=S.ON_HOLD).count(), "in_review": qs.filter(status=S.IN_REVIEW).count(),
            "hours": float(qs.aggregate(value=Sum("estimated_hours"))["value"] or 0),
            "urgent": qs.filter(priority__in=["HIGH", "URGENT"]).count(),
            "staged": qs.filter(subtasks__isnull=False).distinct().count(),
            "types": list(qs.values("assignment_type__name_ar").annotate(count=Count("pk")).order_by("-count")[:4]),
        })
    return result


def _stage_delays(rows, today):
    """المراحل التي يتكرر عندها التأخير: بعنوان المرحلة، كم مرة تأخرت من كم مرة وردت."""
    stages = Assignment.objects.filter(parent__in=rows, stage_order__isnull=False).exclude(status=S.CANCELLED)
    late = Q(status__in=Assignment.OPEN, effective_due__lt=today) | Q(status=S.DONE, completed_at__date__gt=F("effective_due"))
    result = []
    for row in stages.values("title").annotate(total=Count("pk"), late=Count("pk", filter=late)).filter(late__gt=0).order_by("-late", "-total")[:15]:
        result.append({"title": row["title"], "total": row["total"], "late": row["late"], "rate": _rate(row["late"], row["total"])})
    return result


PERIODS = {"month": (1, 6), "half": (6, 4), "year": (12, 3)}  # طول الفترة بالأشهر، وعدد الفترات المعروضة


def _bucket(day, months):
    """بداية الفترة التي يقع فيها التاريخ: الشهر نفسه، أو بداية النصف (كانون الثاني/تموز)، أو بداية السنة."""
    return day.replace(month=((day.month - 1) // months) * months + 1, day=1)


def _periods(rows, today, period, count=None):
    """مقارنة الوحدات عبر الفترات (شهر، 6 أشهر، سنة) بتاريخ الإسناد: العدد، والمنجز، ونسبة الإنجاز في الموعد بمقامها."""
    months, default = PERIODS.get(period, PERIODS["month"])
    count = default if period != "month" or count is None else count
    start = _bucket(today, months)
    for _ in range((count - 1) * months):
        start = (start - datetime.timedelta(days=1)).replace(day=1)
    start = _bucket(start, months)
    scoped = rows.filter(assigned_at__date__gte=start)
    late = Q(status=S.DONE, effective_due__isnull=False, completed_at__date__gt=F("effective_due"))
    on_time = Q(status=S.DONE, effective_due__isnull=False, completed_at__date__lte=F("effective_due"))
    data = (scoped.annotate(month=TruncMonth("assigned_at")).values("month", "unit_id", "unit__name_ar", "unit__name_en")
            .annotate(count=Count("pk"), done=Count("pk", filter=Q(status=S.DONE)), on_time=Count("pk", filter=on_time),
                      late=Count("pk", filter=late))
            .order_by("month", "unit_id"))
    units, labels = {}, set()
    for row in data:
        label = _bucket(row["month"].date(), months).isoformat()
        labels.add(label)
        unit = units.setdefault(row["unit_id"], {"id": row["unit_id"], "name_ar": row["unit__name_ar"], "name_en": row["unit__name_en"],
                                                  "values": {}, "_raw": {}})
        raw = unit["_raw"].setdefault(label, {"count": 0, "done": 0, "on_time": 0, "late": 0})
        for key in raw:
            raw[key] += row[key]
    for unit in units.values():
        for label, raw in unit.pop("_raw").items():
            rated = raw["on_time"] + raw["late"]
            unit["values"][label] = {"count": raw["count"], "done": raw["done"], "on_time_rate": _rate(raw["on_time"], rated), "rated_of": rated}
    return {"period": period if period in PERIODS else "month", "labels": sorted(labels), "units": list(units.values())[:12]}
