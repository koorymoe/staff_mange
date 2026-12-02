"""احتساب مدة الإجازة بحسب النوع والتقويم.

- أيام: كل يوم بين التاريخين، يُستبعد منه ما يقرر النوع استبعاده (العطلة الأسبوعية، العطل الرسمية).
- نصف يوم: 0.5 ليوم واحد، إن سمح النوع، ولا يقع على يوم مستبعد.
- ساعات: عدد الساعات المطلوب ليوم واحد، بوحدة الساعات.
- إذا طلب النوع استبعاد العطلة الأسبوعية ولا أسبوع عمل معتمد ساري: يُرفض الاحتساب (لا افتراض للجمعة أو السبت).
"""

import datetime
from decimal import Decimal

from django.core.exceptions import ValidationError

from .models import Holiday, LeaveRequest, LeaveType, WorkWeek

HALF = Decimal("0.5")
NO_WORKWEEK = "أسبوع العمل (العطلة الأسبوعية) غير معتمد بعد؛ لا تُحتسب مدة هذا النوع حتى يُعتمد."


def weekend_on(day):
    week = WorkWeek.objects.filter(effective_from__lte=day).order_by("-effective_from", "-pk").first()
    return None if week is None else {int(value) for value in week.weekend_days}


def holidays_between(start, end):
    return set(Holiday.objects.filter(is_active=True, date__gte=start, date__lte=end).values_list("date", flat=True))


def excluded_days(leave_type, start, end):
    """الأيام المستبعدة بين التاريخين بحسب النوع. ValidationError إن احتاج النوع أسبوع عمل غير معتمد."""
    excluded = set()
    if leave_type.excludes_holidays:
        excluded |= holidays_between(start, end)
    if leave_type.excludes_weekends:
        day = start
        cache = {}
        while day <= end:
            weekend = cache.setdefault(day, weekend_on(day))
            if weekend is None:
                raise ValidationError({"start_date": NO_WORKWEEK})
            if day.weekday() in weekend:
                excluded.add(day)
            day += datetime.timedelta(days=1)
    return excluded


def duration(leave_type: LeaveType, start, end, *, part=LeaveRequest.Part.FULL, hours=None):
    if start is None or end is None or end < start:
        raise ValidationError({"end_date": "تاريخ النهاية لا يسبق البداية."})
    if leave_type.unit == LeaveType.Unit.HOUR:
        if start != end:
            raise ValidationError({"end_date": "الإجازة الساعية ليوم واحد."})
        if hours is None or Decimal(hours) <= 0:
            raise ValidationError({"hours": "عدد الساعات مطلوب."})
        if start in excluded_days(leave_type, start, end):
            raise ValidationError({"start_date": "اليوم المختار عطلة."})
        return Decimal(hours).quantize(Decimal("0.01"))
    if hours is not None:
        raise ValidationError({"hours": "هذا النوع بالأيام لا بالساعات."})
    if part != LeaveRequest.Part.FULL:
        if not leave_type.allows_half_day:
            raise ValidationError({"part": "هذا النوع لا يسمح بنصف يوم."})
        if start != end:
            raise ValidationError({"part": "نصف اليوم ليوم واحد."})
        if start in excluded_days(leave_type, start, end):
            raise ValidationError({"start_date": "اليوم المختار عطلة."})
        return HALF
    total = (end - start).days + 1
    count = Decimal(total - len(excluded_days(leave_type, start, end)))
    if count <= 0:
        raise ValidationError({"start_date": "كل أيام الفترة عطل؛ لا مدة تُحتسب."})
    return count
