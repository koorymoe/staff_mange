"""تقارير حجز القاعات للإدارة: حسب الشهر، والقاعة (ونسبة إشغالها)، والوحدة.

- يرى المستخدم القاعات التي تغطيها صلاحية halls.view_reports عنده فقط.
- الحجز يُحسب في شهر تاريخه (date) وحالته الحالية.
- الإشغال = ساعات المواعيد المؤكدة في الفترة ÷ ساعات الدوام المتاحة (أيام الدوام × ساعاته، من الإعدادات).
"""

import calendar
import datetime

from django.conf import settings
from django.core.exceptions import ValidationError
from django.db.models import Count, Q
from django.utils import timezone

from apps.authorization import engine

from .codes import VIEW_REPORTS
from .models import Hall, HallBooking, HallBookingSlot

MAX_MONTHS = 24
Status = HallBooking.Status


def _month(value, field):
    try:
        year, month = (int(part) for part in (value or "").split("-"))
        return datetime.date(year, month, 1)
    except (TypeError, ValueError) as broken:
        raise ValidationError({field: "اكتب الشهر هكذا: 2026-11."}) from broken


def period(start, end):
    """(أول يوم، آخر يوم، قائمة الأشهر) من «YYYY-MM». الافتراضي: الشهر الحالي."""
    today = timezone.localdate().replace(day=1)
    first = _month(start, "from") if start else today
    last_month = _month(end, "to") if end else first
    if last_month < first:
        raise ValidationError({"to": "نهاية الفترة بعد بدايتها."})
    months, cursor = [], first
    while cursor <= last_month:
        months.append(cursor)
        cursor = (cursor + datetime.timedelta(days=32)).replace(day=1)
    if len(months) > MAX_MONTHS:
        raise ValidationError({"to": f"الفترة {MAX_MONTHS} شهراً على الأكثر."})
    last = last_month.replace(day=calendar.monthrange(last_month.year, last_month.month)[1])
    return first, last, months


def available_hours(first, last):
    """ساعات الدوام في الفترة لقاعة واحدة."""
    days = sum(1 for offset in range((last - first).days + 1)
               if (first + datetime.timedelta(days=offset)).weekday() in settings.HALL_WORKDAYS)
    return days * settings.HALL_WORKDAY_HOURS


def build(actor, start=None, end=None):
    first, last, months = period(start, end)
    halls = list(engine.scope_queryset(actor, VIEW_REPORTS, Hall.objects.all()).order_by("name_ar", "pk"))
    bookings = HallBooking.objects.filter(hall__in=halls, date__gte=first, date__lte=last)
    by_status = {status: Count("pk", filter=Q(status=status)) for status in Status.values}

    monthly = {(row["date__year"], row["date__month"]): row for row in
               bookings.values("date__year", "date__month").annotate(total=Count("pk"), **by_status)}
    month_rows = []
    for month in months:
        row = monthly.get((month.year, month.month), {})
        month_rows.append({"month": f"{month:%Y-%m}", "bookings": row.get("total", 0),
                           **{status.lower(): row.get(status, 0) for status in Status.values}})

    zone = timezone.get_current_timezone()
    starts = timezone.make_aware(datetime.datetime.combine(first, datetime.time.min), zone)
    ends = timezone.make_aware(datetime.datetime.combine(last + datetime.timedelta(days=1), datetime.time.min), zone)
    booked = {}
    for slot in HallBookingSlot.objects.filter(hall__in=halls, holds=True, booking__status=Status.APPROVED,
                                               starts_at__gte=starts, starts_at__lt=ends).only("hall_id", "starts_at", "ends_at"):
        booked[slot.hall_id] = booked.get(slot.hall_id, 0) + (slot.ends_at - slot.starts_at).total_seconds() / 3600
    counts = dict(bookings.values_list("hall").annotate(total=Count("pk")))
    capacity = available_hours(first, last)
    hall_rows = [{"id": hall.pk, "name_ar": hall.name_ar, "number": hall.number, "bookings": counts.get(hall.pk, 0),
                  "booked_hours": round(booked.get(hall.pk, 0), 2), "available_hours": capacity,
                  "occupancy": round(booked.get(hall.pk, 0) / capacity, 3) if capacity else 0} for hall in halls]
    hall_rows.sort(key=lambda row: (-row["bookings"], row["name_ar"]))

    unit_rows = [{"id": row["organisation_unit"], "name_ar": row["organisation_unit__name_ar"], "bookings": row["total"]}
                 for row in bookings.values("organisation_unit", "organisation_unit__name_ar").annotate(total=Count("pk"))
                 .order_by("-total", "organisation_unit__name_ar")]
    totals = bookings.aggregate(bookings=Count("pk"), **{status.lower(): count for status, count in by_status.items()})
    return {"from": f"{first:%Y-%m}", "to": f"{months[-1]:%Y-%m}", "months": month_rows, "halls": hall_rows,
            "units": unit_rows, "totals": totals,
            "workday": {"hours": settings.HALL_WORKDAY_HOURS, "days": list(settings.HALL_WORKDAYS)}}


def export(report):
    """التقرير ملف Excel بأوراق: الأشهر، القاعات، الوحدات."""
    from apps.leaves.xlsx import workbook

    labels = {"approved": "مؤكد", "pending": "بانتظار الموافقة", "rejected": "مرفوض", "cancelled": "ملغى"}
    period_text = f"{report['from']} — {report['to']}"
    return workbook([
        ("الأشهر", f"حجوزات القاعات حسب الشهر ({period_text})", ["الشهر", "الحجوزات", *labels.values()],
         [[row["month"], row["bookings"], *[row[key] for key in labels]] for row in report["months"]], [12, 12, 12, 18, 12, 12]),
        ("القاعات", f"استخدام القاعات وإشغالها ({period_text})",
         ["القاعة", "الرقم", "الحجوزات", "ساعات مؤكدة", "ساعات الدوام", "نسبة الإشغال %"],
         [[row["name_ar"], row["number"], row["bookings"], row["booked_hours"], row["available_hours"], round(row["occupancy"] * 100, 1)]
          for row in report["halls"]], [28, 10, 12, 14, 14, 16]),
        ("الوحدات", f"أكثر الوحدات طلباً ({period_text})", ["الوحدة", "الحجوزات"],
         [[row["name_ar"], row["bookings"]] for row in report["units"]], [32, 12]),
    ])
