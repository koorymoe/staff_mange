"""الرصيد: مجموع حركات سجل لا يُعدَّل، لكل موظف ونوع رصيد وسنة.

  الرصيد الدفتري = افتتاحي + استحقاق + ترحيل وارد + تصحيح − انتهاء − ترحيل صادر − خصم
  المحجوز        = حجوزات − ما حُرّر منها (عند الرفض أو السحب أو التحويل إلى خصم)
  المتاح          = الدفتري − المحجوز

لا قيمة افتراضية: إن لم توجد أي حركة لم يُعتمد للموظف رصيد بعد (configured=False)، والواجهة تقول ذلك صراحة.
كل عملية تغيّر الرصيد تأخذ قفلاً على (الموظف، نوع الرصيد) طوال معاملة القاعدة، فلا يتجاوز طلبان متزامنان المتاح.
منح الاستحقاق وإغلاق السنة إجراءان صريحان من المخوّل بقاعدة معتمدة، لا يجريان تلقائياً.
"""

import datetime
from decimal import Decimal

from django.core.exceptions import ValidationError
from django.db import connection, transaction
from django.db.models import Sum
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from . import rules
from .models import LeaveProfile, LedgerEntry, RuleKey, YearClose

ZERO = Decimal("0")
Kind = LedgerEntry.Kind
LOCK_NAMESPACE = 31407
PERSON_LOCK_NAMESPACE = 31408  # تسلسل التحقق والإنشاء لطلبات الموظف الواحد (كل الأنواع)
POSITIVE = (Kind.OPENING, Kind.ACCRUAL, Kind.CARRYOVER, Kind.ADJUST)


def lock(user_id, balance_type_id):
    """قفل معاملة على (الموظف، نوع الرصيد): يتسلسل به الحجز والخصم والتصحيح."""
    with connection.cursor() as cursor:
        cursor.execute("SELECT pg_advisory_xact_lock(%s, %s)", [LOCK_NAMESPACE, (int(user_id) * 1000003 + int(balance_type_id)) % 2147483647])


def lock_person(user_id):
    """قفل معاملة في PostgreSQL على الموظف نفسه (لا يحتاج صفاً موجوداً، ويعمل بين عدة عمّال وعمليات).
    يُؤخذ قبل التحقق من التداخل والحد السنوي ويبقى حتى نهاية المعاملة. ترتيب الأقفال: الموظف ثم الرصيد، دائماً."""
    with connection.cursor() as cursor:
        cursor.execute("SELECT pg_advisory_xact_lock(%s, %s)", [PERSON_LOCK_NAMESPACE, int(user_id) % 2147483647])


def is_closed(user, balance_type, year):
    return YearClose.objects.filter(user=user, leave_type=balance_type, year=year).exists()


def _refuse_closed(user, balance_type, year):
    if is_closed(user, balance_type, year):
        raise ValidationError({"start_date": "سنة الرصيد %d مغلقة لهذا النوع؛ لا يُحجز عليها ولا يُضاف إليها إلا بتصحيح إداري موثّق." % year})


def summary(user, balance_type, year):
    rows = dict(LedgerEntry.objects.filter(user=user, leave_type=balance_type, year=year)
                .values_list("kind").annotate(total=Sum("amount")).values_list("kind", "total"))
    get = lambda kind: rows.get(kind) or ZERO  # noqa: E731
    booked = sum((get(kind) for kind in POSITIVE), ZERO) + get(Kind.EXPIRY) + get(Kind.CARRY_OUT) + get(Kind.DEDUCT)
    reserved = -(get(Kind.RESERVE) + get(Kind.RELEASE))  # الحجز سالب والتحرير موجب
    return {
        "year": year, "configured": bool(rows),
        "opening": get(Kind.OPENING), "accrual": get(Kind.ACCRUAL), "carryover": get(Kind.CARRYOVER),
        "adjust": get(Kind.ADJUST), "expired": -get(Kind.EXPIRY), "carried_out": -get(Kind.CARRY_OUT), "used": -get(Kind.DEDUCT),
        "booked": booked, "reserved": reserved, "available": booked - reserved,
    }


def _entry(**data):
    return LedgerEntry.objects.create(**data)


# --- حجز وخصم الطلبات (من خدمات الطلب داخل معاملتها) ---

def reserve(request_row, balance_type, actor):
    year = request_row.start_date.year
    lock(request_row.requester.user_id, balance_type.pk)
    _refuse_closed(request_row.requester.user, balance_type, year)
    state = summary(request_row.requester.user, balance_type, year)
    if not state["configured"]:
        raise ValidationError({"leave_type": "لم يُعتمد لك رصيد من هذا النوع لسنة %d بعد؛ راجع مسؤول الإجازات." % year})
    if state["available"] < request_row.amount:
        raise ValidationError({"leave_type": "الرصيد المتاح (%s) لا يكفي للمدة المطلوبة (%s)." % (state["available"], request_row.amount)})
    return _entry(user=request_row.requester.user, leave_type=balance_type, year=year, kind=Kind.RESERVE,
                  amount=-request_row.amount, request=request_row, round=request_row.round, created_by=actor)


def release(request_row, balance_type, actor, note=""):
    """يحرّر حجز الدورة الحالية إن وُجد ولم يُحرَّر."""
    reserved = LedgerEntry.objects.filter(request=request_row, round=request_row.round, kind=Kind.RESERVE).first()
    if reserved is None or LedgerEntry.objects.filter(request=request_row, round=request_row.round, kind=Kind.RELEASE).exists():
        return None
    lock(request_row.requester.user_id, balance_type.pk)
    return _entry(user=reserved.user, leave_type=balance_type, year=reserved.year, kind=Kind.RELEASE, amount=-reserved.amount,
                  request=request_row, round=request_row.round, note=note, created_by=actor)


def commit(request_row, balance_type, actor):
    """الموافقة النهائية: يُحرَّر الحجز ويُثبَّت الخصم مرة واحدة (قيد فريد يمنع التكرار)."""
    if LedgerEntry.objects.filter(request=request_row, kind=Kind.DEDUCT).exists():
        return None
    release(request_row, balance_type, actor, note="تحويل الحجز إلى خصم")
    lock(request_row.requester.user_id, balance_type.pk)
    return _entry(user=request_row.requester.user, leave_type=balance_type, year=request_row.start_date.year, kind=Kind.DEDUCT,
                  amount=-request_row.amount, request=request_row, round=request_row.round, created_by=actor)


# --- إجراءات المخوّل ---

def _manual(kind, *, actor, user, balance_type, year, amount, reference, note="", rule=None, request=None):
    reference = (reference or "").strip()
    if kind in (Kind.OPENING, Kind.ADJUST) and not reference:
        raise ValidationError({"reference": "سند الإدخال (رقم الكتاب أو القرار) مطلوب."})
    amount = Decimal(str(amount))
    if amount == 0:
        raise ValidationError({"amount": "القيمة لا تكون صفراً."})
    if kind == Kind.OPENING and amount < 0:
        raise ValidationError({"amount": "الرصيد الافتتاحي لا يكون سالباً."})
    if not balance_type.has_balance:
        raise ValidationError({"leave_type": "هذا النوع بلا رصيد."})
    with transaction.atomic():
        lock(user.pk, balance_type.pk)
        if kind in (Kind.OPENING, Kind.ACCRUAL, Kind.CARRYOVER):
            _refuse_closed(user, balance_type, year)
        if kind in (Kind.OPENING, Kind.ACCRUAL, Kind.CARRYOVER, Kind.EXPIRY, Kind.CARRY_OUT) and \
                LedgerEntry.objects.filter(user=user, leave_type=balance_type, year=year, kind=kind).exists():
            raise ValidationError({"year": "سُجّل %s لهذا الموظف والنوع والسنة من قبل؛ استخدم التصحيح الإداري." % Kind(kind).label})
        entry = _entry(user=user, leave_type=balance_type, year=year, kind=kind, amount=amount, rule=rule,
                       reference=reference, note=(note or "").strip(), created_by=actor)
        record_event(AuditLog.Action.CREATE, actor=actor, target=entry, request=request, changes={
            "event": "leave_balance", "kind": kind, "user": user.pk, "leave_type": balance_type.code, "year": year,
            "amount": str(amount), "reference": reference, "rule": getattr(rule, "pk", None)})
    return entry


def set_opening(*, actor, user, balance_type, year, amount, reference, note="", request=None):
    return _manual(Kind.OPENING, actor=actor, user=user, balance_type=balance_type, year=year, amount=amount,
                   reference=reference, note=note, request=request)


def adjust(*, actor, user, balance_type, year, amount, reference, note, request=None):
    if not (note or "").strip():
        raise ValidationError({"note": "سبب التصحيح مطلوب."})
    return _manual(Kind.ADJUST, actor=actor, user=user, balance_type=balance_type, year=year, amount=amount,
                   reference=reference, note=note, request=request)


def entitlement(user, balance_type, year):
    """الاستحقاق السنوي وفق القواعد المعتمدة. يعيد (المقدار، القاعدة) أو يرفض بسبب واضح. لا تخمين."""
    profile = LeaveProfile.objects.filter(user=user).first()
    if profile is None or profile.user_type_id is None or profile.service_start is None:
        raise ValidationError({"user": "بيانات خدمة الموظف (الفئة وتاريخ بدء الخدمة) غير معتمدة بعد."})
    start_of_year, end_of_year = datetime.date(year, 1, 1), datetime.date(year, 12, 31)
    if profile.service_start > end_of_year:
        raise ValidationError({"user": "بدأت خدمة الموظف بعد هذه السنة."})
    day = max(start_of_year, profile.service_start)
    rule = rules.resolve(balance_type, RuleKey.ANNUAL_ENTITLEMENT, profile.user_type, day)
    if rule is None:
        raise ValidationError({"leave_type": "لا قاعدة استحقاق سنوي معتمدة لهذه الفئة في هذا التاريخ."})
    minimum = rules.resolve(balance_type, RuleKey.MIN_SERVICE_MONTHS, profile.user_type, day)
    if minimum is not None:
        months = (end_of_year.year - profile.service_start.year) * 12 + end_of_year.month - profile.service_start.month
        if months < minimum.value:
            raise ValidationError({"user": "لم يكمل الموظف مدة الخدمة المطلوبة للاستحقاق (%s شهراً)." % minimum.value})
    amount = rule.value
    if profile.service_start > start_of_year:
        prorate = rules.resolve(balance_type, RuleKey.PRORATE_FIRST_YEAR, profile.user_type, day)
        if prorate is None:
            raise ValidationError({"user": "التعيين خلال السنة، ولا قاعدة معتمدة لتناسب الاستحقاق في سنة التعيين."})
        if prorate.value:
            days = (end_of_year - profile.service_start).days + 1
            total = (end_of_year - start_of_year).days + 1
            amount = (rule.value * Decimal(days) / Decimal(total)).quantize(Decimal("0.01"))
    return amount, rule


def grant_annual(*, actor, balance_type, year, users, request=None):
    """يمنح الاستحقاق السنوي لمجموعة موظفين؛ يعيد ما مُنح وما رُفض مع سببه (لا يتوقف عند أول رفض)."""
    granted, refused = [], []
    for user in users:
        try:
            amount, rule = entitlement(user, balance_type, year)
            if amount <= 0:
                raise ValidationError({"user": "المقدار المحتسب صفر."})
            entry = _manual(Kind.ACCRUAL, actor=actor, user=user, balance_type=balance_type, year=year, amount=amount,
                            reference=rule.reference_number or "قاعدة تشغيلية #%d" % rule.pk, rule=rule, request=request)
            granted.append({"user": user.pk, "amount": str(entry.amount)})
        except ValidationError as error:
            refused.append({"user": user.pk, "reason": "; ".join(sum(error.message_dict.values(), []))})
    return granted, refused


def close_year(*, actor, balance_type, year, users, request=None):
    """إقفال سنة الرصيد بقاعدة الترحيل المعتمدة فقط (بلا قاعدة: يُرفض، ولا افتراض لانتهاء المرحَّل لاحقاً).

    لكل موظف معاملة مستقلة ذرّية: قفل الرصيد ← رفض إن كانت مغلقة أو عليها حجز معلّق ← ترحيل صادر (سالب في السنة
    المغلقة) وترحيل وارد (موجب في السنة التالية) وانتهاء ما يزيد على الحد ← سجل إقفال فريد يربط الحركات. أي فشل يعيد
    حركات هذا الموظف كلها. التكرار والتزامن آمنان: القفل والقيد الفريد على (الموظف، النوع، السنة).
    الحركات القديمة لا تُعدَّل ولا تُحذف.
    """
    done, refused = [], []
    end_of_year = datetime.date(year, 12, 31)
    for user in users:
        try:
            profile = LeaveProfile.objects.filter(user=user).first()
            rule = rules.resolve(balance_type, RuleKey.MAX_CARRYOVER, getattr(profile, "user_type", None), end_of_year)
            if rule is None:
                raise ValidationError({"leave_type": "لا قاعدة ترحيل معتمدة لهذه الفئة."})
            with transaction.atomic():
                lock(user.pk, balance_type.pk)
                if is_closed(user, balance_type, year):
                    raise ValidationError({"year": "أُقفلت هذه السنة لهذا الموظف من قبل."})
                if is_closed(user, balance_type, year + 1):
                    raise ValidationError({"year": "السنة التالية مغلقة؛ لا يُرحَّل إليها."})
                state = summary(user, balance_type, year)
                if not state["configured"]:
                    raise ValidationError({"user": "لا رصيد مُعدّ لهذه السنة."})
                if state["reserved"] > 0:
                    raise ValidationError({"user": "له طلبات معلّقة على رصيد هذه السنة؛ تُحسم أولاً."})
                remaining = max(state["available"], ZERO)
                carried = min(remaining, rule.value)
                lost = remaining - carried
                ref = rule.reference_number or "قاعدة تشغيلية #%d" % rule.pk
                common = {"user": user, "leave_type": balance_type, "rule": rule, "reference": ref, "created_by": actor}
                out = into = expiry = None
                if carried > 0:
                    out = _entry(year=year, kind=Kind.CARRY_OUT, amount=-carried, note="ترحيل إلى %d" % (year + 1), **common)
                    into = _entry(year=year + 1, kind=Kind.CARRYOVER, amount=carried, note="ترحيل من %d" % year, **common)
                if lost > 0:
                    expiry = _entry(year=year, kind=Kind.EXPIRY, amount=-lost, note="ما يزيد على حد الترحيل", **common)
                closing = YearClose.objects.create(user=user, leave_type=balance_type, year=year, rule=rule, available=state["available"],
                                                   carried=carried, expired=lost, carry_out=out, carry_in=into, expiry=expiry,
                                                   created_by=actor)
                record_event(AuditLog.Action.CREATE, actor=actor, target=closing, request=request, changes={
                    "event": "leave_year_closed", "user": user.pk, "leave_type": balance_type.code, "year": year,
                    "available": str(state["available"]), "carried": str(carried), "expired": str(lost), "rule": rule.pk})
            done.append({"user": user.pk, "carried": str(carried), "expired": str(lost)})
        except ValidationError as error:
            refused.append({"user": user.pk, "reason": "; ".join(sum(error.message_dict.values(), []))})
    return done, refused


def history(user, balance_type, year):
    return LedgerEntry.objects.filter(user=user, leave_type=balance_type, year=year).select_related("request", "rule")


def today_year():
    return timezone.localdate().year
