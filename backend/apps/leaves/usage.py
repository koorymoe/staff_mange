"""متابعة الرصيد غير المستخدم: فحص الفترات المنتهية، والتنبيه، وقرار المسؤول (تعويض مالي أو إبقاء).

لا قيمة ثابتة هنا: طول الفترة ووحدتها والحد المطلوب ومن يُشعَر كلها في UsagePolicy يحددها مسؤول الإجازات.
"""

import calendar as pycal
import datetime
from decimal import Decimal

from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.db.models import Q, Sum
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from . import balance
from .models import LeaveProfile, LeaveRequest, UsageAlert, UsagePolicy

Unit = UsagePolicy.Unit


def _add_months(day, months):
    month = day.month - 1 + months
    year, month = day.year + month // 12, month % 12 + 1
    return datetime.date(year, month, min(day.day, pycal.monthrange(year, month)[1]))


def shift(day, policy, k):
    n = policy.period_count * k
    if policy.period_unit == Unit.DAY:
        return day + datetime.timedelta(days=n)
    if policy.period_unit == Unit.WEEK:
        return day + datetime.timedelta(weeks=n)
    return _add_months(day, n * (12 if policy.period_unit == Unit.YEAR else 1))


def last_closed_period(policy, today):
    """آخر فترة انتهت قبل اليوم (البداية، النهاية)، أو None إن لم تنتهِ أي فترة بعد."""
    k = 0
    while shift(policy.starts_on, policy, k + 1) <= today and k < 100000:
        k += 1
    if k == 0:
        return None
    return shift(policy.starts_on, policy, k - 1), shift(policy.starts_on, policy, k) - datetime.timedelta(days=1)


def used_in(user, leave_type, start, end):
    # يُحتسب النوع نفسه وكل نوع يخصم من رصيده (مثل الساعية من رصيد الاعتيادية)
    total = LeaveRequest.objects.filter(Q(leave_type=leave_type) | Q(leave_type__balance_from=leave_type), requester__user=user,
                                        status=LeaveRequest.Status.APPROVED,
                                        start_date__gte=start, start_date__lte=end).aggregate(t=Sum("amount"))["t"]
    return total or Decimal("0")


def _people(policy, start):
    rows = LeaveProfile.objects.filter(user__is_active=True, user_type__in=policy.leave_type.user_types.all()).select_related("user")
    return [row.user for row in rows if row.service_start is None or row.service_start <= start]


def expected_for(policy, user, start):
    """الحد المطلوب لهذا الموظف: ثابت، أو نسبة من استحقاقه السنوي المعتمد. None = لا استحقاق معتمد له (لا تنبيه)."""
    if policy.min_basis != UsagePolicy.Basis.ENTITLEMENT:
        return policy.min_usage
    try:
        amount, _ = balance.entitlement(user, policy.leave_type.balance_type, start.year)
    except ValidationError:
        return None
    return (amount * policy.min_usage / Decimal(100) * policy.period_count).quantize(Decimal("0.01"))


def check(today=None):
    """يُشغَّل دورياً (آمن للتكرار): تنبيه واحد لكل موظف لم يبلغ الحد في آخر فترة منتهية، ويُشعَر هو ومن حُدِّد."""
    from apps.notifications.services import notify_system

    today = today or timezone.localdate()
    created = 0
    for policy in UsagePolicy.objects.filter(is_active=True, leave_type__is_active=True).select_related("leave_type"):
        period = last_closed_period(policy, today)
        if period is None:
            continue
        start, end = period
        watchers = list(policy.notify_users.filter(is_active=True).values_list("pk", flat=True))
        for user in _people(policy, start):
            expected = expected_for(policy, user, start)
            used = used_in(user, policy.leave_type, start, end)
            if expected is None or expected <= 0 or used >= expected:
                continue
            try:
                with transaction.atomic():
                    alert = UsageAlert.objects.create(policy=policy, user=user, period_start=start, period_end=end,
                                                      used=used, expected=expected)
            except IntegrityError:
                continue  # نُبِّه عن هذه الفترة سابقاً
            created += 1
            line = f"{policy.leave_type.name_ar}: من {start} إلى {end} استُخدم {used} من {expected} المطلوبة."
            profile = getattr(user, "profile", None)
            name = getattr(profile, "name", "") or user.get_username()
            if policy.notify_employee:
                notify_system(recipients=[user.pk], title="لم تستخدم رصيد إجازاتك المطلوب", body=line,
                              event_key=f"leaves:usage:{alert.pk}:employee", sender=user)
            others = [pk for pk in watchers if pk != user.pk]
            if others:
                notify_system(recipients=others, title="موظف لم يستخدم رصيد إجازاته — يحتاج قرارك",
                              body=f"{name}\n{line}\nالقرار من «إعدادات الإجازات ← متابعة الرصيد».",
                              event_key=f"leaves:usage:{alert.pk}:managers", sender=user)
    return created


def decide(*, actor, alert, decision, amount=None, money=None, reference="", note="", request=None):
    """تعويض مالي: يُسجَّل المبلغ، وإن كان للنوع رصيد وحُددت مدة تُخصم منه بحركة تصحيح موثّقة. إبقاء: لا يتغيّر الرصيد."""
    reference, note = (reference or "").strip(), (note or "").strip()
    if decision not in (UsageAlert.Decision.COMPENSATE, UsageAlert.Decision.KEEP):
        raise ValidationError({"decision": "اختر تعويضاً مالياً أو إبقاء الرصيد."})
    with transaction.atomic():
        row = UsageAlert.objects.select_for_update().select_related("policy__leave_type", "user").get(pk=alert.pk)
        if row.decision != UsageAlert.Decision.PENDING:
            raise ValidationError({"detail": "اتُّخذ القرار سابقاً."})
        if decision == UsageAlert.Decision.COMPENSATE:
            if (money is not None and money < 0) or (amount is not None and amount <= 0):
                raise ValidationError({"amount": "قيم غير صالحة."})
            if not reference:
                raise ValidationError({"reference": "رقم الكتاب أو الأمر مطلوب للتعويض."})
            kind = row.policy.leave_type.balance_type
            if amount and kind.has_balance:
                balance.lock(row.user_id, kind.pk)
                available = balance.summary(row.user, kind, row.period_end.year)["available"]
                if amount > available:
                    raise ValidationError({"amount": "المدة المعوَّضة (%s) أكبر من الرصيد المتاح (%s)." % (amount, available)})
                row.ledger = balance.adjust(actor=actor, user=row.user, balance_type=kind, year=row.period_end.year,
                                            amount=-amount, reference=reference,
                                            note=note or "تعويض مالي عن رصيد غير مستخدم", request=request)
            row.compensated_amount, row.money = amount, money
        row.decision, row.reference, row.note = decision, reference, note
        row.decided_by, row.decided_at = actor, timezone.now()
        row.save()
        record_event(AuditLog.Action.UPDATE, actor=actor, target=row, request=request, changes={
            "event": "leave_usage_decided", "decision": decision, "amount": str(amount) if amount else None,
            "money": str(money) if money is not None else None, "reference": reference})
    return row
