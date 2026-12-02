"""لوحة الإجازات: من في إجازة (اليوم / هذا الأسبوع / هذا الشهر)، إحصاءات، وإجمالي كل موظف منذ تعيينه.

النطاق من الصلاحيات نفسها:
- من يملك leaves.view_request (أو superuser مع وجود الرمز): موظفو نطاقه (لوحة الفريق).
- غيره: لوحة شخصية لطلباته فقط.
الخصوصية: النوع الحساس باسم عام في القوائم لغير المخوّل، ولا يدخل الإحصاءات حسب النوع ولا الإجماليات إلا لمن يرى تفاصيله.
للقراءة فقط.
"""

import calendar as _calendar
import datetime
from decimal import Decimal

from django.contrib.auth import get_user_model
from django.db.models import Count, Q, Sum
from django.utils import timezone

from . import access, balance, codes, privacy, reach, services
from .models import LeaveProfile, LeaveRequest, LeaveType

User = get_user_model()
Status = LeaveRequest.Status
PERIODS = ("today", "week", "month")
MAX_ROWS = 300
MAX_ROUTING_CHECKS = 30


def window(period, today):
    if period == "week":
        return today, today + datetime.timedelta(days=6)
    if period == "month":
        return today.replace(day=1), today.replace(day=_calendar.monthrange(today.year, today.month)[1])
    return today, today


def _num(value):
    value = value or Decimal("0")
    return str(value.normalize()) if value == value.to_integral() else str(value)


def build(actor, params):
    today = timezone.localdate()
    period = params.get("period") if params.get("period") in PERIODS else "today"
    start, end = window(period, today)
    team = access.holds(actor, codes.VIEW_REQUEST)
    people = User.objects.filter(access.people_q(actor, codes.VIEW_REQUEST)) if team else User.objects.filter(pk=actor.pk)
    base = LeaveRequest.objects.filter(requester__user__in=people.values("pk"), is_active=True)
    units = []
    if team:
        units = list(base.values_list("organisation_unit_id", "organisation_unit__name_ar").distinct().order_by("organisation_unit__name_ar"))
        if (params.get("unit") or "").isdigit():
            base = base.filter(organisation_unit_id=int(params["unit"]))
    seen = Q(leave_type__sensitive=False) | Q(requester__user__in=User.objects.filter(access.sensitive_people_q(actor)).values("pk"))
    rows = base.select_related("leave_type", "requester__user__profile", "organisation_unit")

    on_leave = list(rows.filter(status=Status.APPROVED, start_date__lte=end, end_date__gte=start).order_by("start_date", "pk")[:MAX_ROWS])
    totals = _since_appointment(actor, {row.requester.user_id for row in on_leave}, seen)
    month_start, month_end = window("month", today)

    stats = {
        "on_leave_today": rows.filter(status=Status.APPROVED, start_date__lte=today, end_date__gte=today)
        .values("requester").distinct().count(),
        "back_tomorrow": rows.filter(status=Status.APPROVED, end_date=today).values("requester").distinct().count(),
        "starting_week": rows.filter(status=Status.APPROVED, start_date__gt=today,
                                     start_date__lte=today + datetime.timedelta(days=7)).count(),
        "pending": rows.filter(status=Status.PENDING).count(),
        "month_requests": rows.filter(seen, status=Status.APPROVED, start_date__lte=month_end, end_date__gte=month_start).count(),
        "month_days": _num(rows.filter(seen, status=Status.APPROVED, leave_type__unit=LeaveType.Unit.DAY,
                                       start_date__gte=month_start, start_date__lte=month_end).aggregate(t=Sum("amount"))["t"]),
    }

    by_type = [{"name": row["leave_type__name_ar"], "unit": row["leave_type__unit"], "requests": row["n"], "amount": _num(row["a"])}
               for row in rows.filter(seen, status=Status.APPROVED, start_date__year=today.year)
               .values("leave_type__name_ar", "leave_type__unit").annotate(n=Count("pk"), a=Sum("amount")).order_by("-n")[:8]]

    upcoming = [_row(actor, row, today) for row in rows.filter(status=Status.APPROVED, start_date__gt=end)
                .order_by("start_date", "pk")[:8]]
    pending = []
    attention = 0
    for index, row in enumerate(rows.filter(status=Status.PENDING).order_by("created_at", "pk")[:12]):
        item = _row(actor, row, today)
        if team and index < MAX_ROUTING_CHECKS:
            item["routing"] = reach.routing_state(services.instance_of(row))
            attention += item["routing"] not in (None, reach.ROUTINE)
        pending.append(item)
    stats["needs_attention"] = attention

    data = {
        "calendar": _month_calendar(actor, rows, today),
        "mode": "team" if team else "personal", "period": period, "from": start, "to": end, "today": today,
        "units": [{"id": pk, "name": name} for pk, name in units],
        "stats": stats, "by_type": by_type, "upcoming": upcoming, "pending": pending,
        "on_leave": [{**_row(actor, row, today), "since_appointment": totals.get(row.requester.user_id)} for row in on_leave],
    }
    if not team:
        data["me"] = _personal(actor, today)
    return data


def _month_calendar(actor, rows, today):
    """لكل يوم من الشهر الحالي: عدد المجازين وأسماء أول خمسة (النوع الحساس باسم عام). للتخطيط وتجنب تزاحم الإجازات."""
    first, last = window("month", today)
    days = {first + datetime.timedelta(days=offset): [] for offset in range((last - first).days + 1)}
    approved = rows.filter(status=Status.APPROVED, start_date__lte=last, end_date__gte=first).order_by("start_date", "pk")[:MAX_ROWS]
    for row in approved:
        current = max(row.start_date, first)
        while current <= min(row.end_date, last):
            days[current].append(row.requester.name)
            current += datetime.timedelta(days=1)
    return [{"date": day, "count": len(names), "names": names[:5], "weekday": day.weekday()} for day, names in days.items()]


def matches(row, query):
    text = (query or "").strip().lower()
    return not text or any(text in str(value).lower() for value in (row["person"]["name"], row["unit"], row["leave_type"]))


def export(actor, params):
    """ملف Excel لما تعرضه اللوحة (نفس النطاق والخصوصية): من في إجازة، والمعلّقة، والقادمة، وملخص."""
    from . import xlsx

    data = build(actor, params)
    query = params.get("q") or ""
    unit_name = {"DAY": "يوم", "HOUR": "ساعة"}
    period_name = {"today": "اليوم", "week": "هذا الأسبوع", "month": "هذا الشهر"}[data["period"]]
    on_leave = [row for row in data["on_leave"] if matches(row, query)]
    title = f"الإجازات — {period_name} ({data['from']} → {data['to']})"

    def since(row):
        info = row.get("since_appointment") or {}
        return [info.get("requests"), info.get("days"), str(info.get("since") or "")]

    sheets = [(
        "في إجازة", title,
        ["الموظف", "الوحدة", "نوع الإجازة", "من", "إلى", "المدة", "الوحدة الزمنية", "المتبقي (يوم)",
         "عدد الإجازات منذ التعيين", "أيامها منذ التعيين", "تاريخ المباشرة"],
        [[row["person"]["name"], row["unit"], row["leave_type"], str(row["start_date"]), str(row["end_date"]), row["amount"],
          unit_name[row["kind_unit"]], row["days_left"], *since(row)] for row in on_leave],
        [22, 20, 18, 12, 12, 8, 10, 12, 18, 16, 14],
    )]
    if data["mode"] == "team":
        state = {"routine": "اعتيادي", "needs_intervention": "يحتاج تدخّلاً", "no_actor": "متعذّر المعالجة", "blocked": "متوقف"}
        sheets.append(("بانتظار القرار", "طلبات بانتظار القرار", ["الموظف", "الوحدة", "نوع الإجازة", "من", "إلى", "المدة", "حالة التوجيه"],
                       [[row["person"]["name"], row["unit"], row["leave_type"], str(row["start_date"]), str(row["end_date"]), row["amount"],
                         state.get(row.get("routing"), "")] for row in data["pending"]], [22, 20, 18, 12, 12, 8, 16]))
        sheets.append(("قادمة", "إجازات قادمة", ["الموظف", "الوحدة", "نوع الإجازة", "من", "إلى", "المدة"],
                       [[row["person"]["name"], row["unit"], row["leave_type"], str(row["start_date"]), str(row["end_date"]), row["amount"]]
                        for row in data["upcoming"]], [22, 20, 18, 12, 12, 8]))
    stats = data["stats"]
    sheets.append(("ملخص", f"ملخص — {data['today']}", ["البند", "القيمة"], [
        ["في إجازة اليوم", stats["on_leave_today"]], ["يعودون غداً", stats["back_tomorrow"]],
        ["تبدأ خلال 7 أيام", stats["starting_week"]], ["بانتظار القرار", stats["pending"]],
        ["تحتاج انتباهاً", stats["needs_attention"]], ["إجازات هذا الشهر", stats["month_requests"]],
        ["أيام إجازة هذا الشهر", float(stats["month_days"])],
        *[[f"هذه السنة: {row['name']}", row["requests"]] for row in data["by_type"]],
    ], [30, 14]))
    return xlsx.workbook(sheets), f"leaves-{data['period']}-{data['today']}.xlsx"


def _row(actor, row, today):
    visible = access.sees_sensitive(actor, row)
    left = (row.end_date - today).days + 1 if row.start_date <= today <= row.end_date else None
    state = "now" if left else ("upcoming" if row.start_date > today else "past")
    return {
        "id": row.pk, "person": {"id": row.requester.user_id, "name": row.requester.name},
        "unit": row.organisation_unit.name_ar or row.organisation_unit.name_en,
        "leave_type": privacy.type_label(row.leave_type, visible), "kind_unit": row.leave_type.unit,
        "start_date": row.start_date, "end_date": row.end_date, "amount": _num(row.amount), "status": row.status,
        "days_left": left, "state": state,
    }


def _since_appointment(actor, user_ids, seen):
    """عدد الإجازات الموافق عليها ومجموع أيامها منذ تاريخ المباشرة (من ملف الإجازة)؛ بلا تاريخ مباشرة: منذ البداية."""
    if not user_ids:
        return {}
    starts = dict(LeaveProfile.objects.filter(user_id__in=user_ids).values_list("user_id", "service_start"))
    out = {}
    for user_id in user_ids:
        rows = LeaveRequest.objects.filter(seen, requester__user_id=user_id, status=Status.APPROVED)
        since = starts.get(user_id)
        if since:
            rows = rows.filter(start_date__gte=since)
        agg = rows.aggregate(n=Count("pk"), d=Sum("amount", filter=Q(leave_type__unit=LeaveType.Unit.DAY)),
                             h=Sum("amount", filter=Q(leave_type__unit=LeaveType.Unit.HOUR)))
        out[user_id] = {"since": since, "requests": agg["n"], "days": _num(agg["d"]), "hours": _num(agg["h"])}
    return out


def _personal(actor, today):
    profile = LeaveProfile.objects.filter(user=actor).first()
    mine = LeaveRequest.objects.filter(requester__user=actor, is_active=True)
    upcoming = mine.filter(status=Status.APPROVED, start_date__gte=today).order_by("start_date").first()
    balances = []
    for kind in LeaveType.objects.filter(is_active=True, has_balance=True):
        state = balance.summary(actor, kind, today.year)
        if state["configured"]:
            balances.append({"name": kind.name_ar, "unit": kind.unit, "available": _num(state["available"]), "used": _num(state["used"])})
    since = profile.service_start if profile else None
    approved = mine.filter(status=Status.APPROVED, **({"start_date__gte": since} if since else {}))
    return {
        "balances": balances, "since": since,
        "approved_since": approved.count(),
        "days_since": _num(approved.filter(leave_type__unit=LeaveType.Unit.DAY).aggregate(t=Sum("amount"))["t"]),
        "next": None if upcoming is None else {"id": upcoming.pk, "start_date": upcoming.start_date, "end_date": upcoming.end_date,
                                               "leave_type": upcoming.leave_type.name_ar},
        "pending": mine.filter(status=Status.PENDING).count(),
    }
