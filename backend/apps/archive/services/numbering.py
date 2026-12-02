from django.core.exceptions import ValidationError
from django.db import transaction
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .. import codes
from ..models import ArchiveLetter, Direction, NumberingPolicy, NumberingSequence
from ._refusal import deciding_block, require

POLICY_FIELDS = ("parts", "prefix", "separator", "padding", "start_at", "reset", "year_source", "entry_mode")
MAX_SKIPS = 10_000


class NoPolicy(LookupError):
    pass


# --- قراءة السياسة ---

def current_policy(direction, *, lock=False):
    queryset = NumberingPolicy.objects.filter(direction=direction, is_current=True)
    policy = (queryset.select_for_update() if lock else queryset).first()
    if policy is None:
        raise NoPolicy(f"لا توجد سياسة ترقيم حالية للاتجاه {direction}.")
    return policy


def _year(policy, *, registered_on, letter_date):
    if policy.year_source == NumberingPolicy.YearSource.LETTER_DATE:
        if letter_date is None:
            raise ValidationError({"letter_date": "سياسة الترقيم تأخذ السنة من تاريخ الكتاب؛ أدخل تاريخ الكتاب."})
        return letter_date.year
    return registered_on.year


def _start(policy, sequence_value):
    return max(sequence_value or policy.start_at, policy.start_at)


def preview(direction, *, registered_on=None, letter_date=None, policy=None):
    policy = policy or current_policy(direction)
    registered_on = registered_on or timezone.localdate()
    year = _year(policy, registered_on=registered_on, letter_date=letter_date)
    stored = NumberingSequence.objects.filter(direction=direction, period=policy.period_for(year)).first()
    return policy.render(year=year, value=_start(policy, stored.next_value if stored else None))


# --- إصدار الرقم ---

def issue(direction, *, registered_on=None, letter_date=None):
    if not transaction.get_connection().in_atomic_block:
        raise RuntimeError("إصدار رقم التسجيل يجب أن يكون داخل معاملة الكتاب نفسها.")
    policy = current_policy(direction, lock=True)
    registered_on = registered_on or timezone.localdate()
    year = _year(policy, registered_on=registered_on, letter_date=letter_date)
    period = policy.period_for(year)
    NumberingSequence.objects.bulk_create(
        [NumberingSequence(direction=direction, period=period, next_value=policy.start_at)], ignore_conflicts=True,
    )
    sequence = NumberingSequence.objects.select_for_update().get(direction=direction, period=period)
    value = _start(policy, sequence.next_value)
    for _ in range(MAX_SKIPS):
        number = policy.render(year=year, value=value)
        if not ArchiveLetter.objects.filter(direction=direction, registry_number=number).exists():
            break
        value += 1
    else:
        raise ValidationError("تعذّر إيجاد رقم غير مستخدم؛ راجع سياسة الترقيم.")
    sequence.next_value = value + 1
    sequence.save(update_fields=["next_value", "updated_at"])
    return number, policy


# --- نشر نسخة جديدة من السياسة ---

def _snapshot(policy):
    return {field: getattr(policy, field) for field in POLICY_FIELDS} if policy else None


def publish_policy(*, actor, direction, request=None, **fields):
    if direction not in Direction.values:
        raise ValidationError({"direction": "اتجاه غير معروف."})
    unknown = set(fields) - set(POLICY_FIELDS)
    if unknown:
        raise ValidationError({"detail": f"حقول غير مدعومة: {', '.join(sorted(unknown))}"})
    with deciding_block(actor, request):
        require(actor, codes.MANAGE_SETTINGS)
        previous = NumberingPolicy.objects.select_for_update().filter(direction=direction, is_current=True).first()
        values = {**(_snapshot(previous) or {}), **fields}
        latest = NumberingPolicy.objects.filter(direction=direction).order_by("-version").first()
        policy = NumberingPolicy(direction=direction, version=(latest.version + 1) if latest else 1,
                                 created_by=actor, **values)
        policy.full_clean(exclude=["is_current"])
        if previous is not None:
            previous.is_current, previous.retired_at = False, timezone.now()
            previous.save(update_fields=["is_current", "retired_at", "updated_at"])
        policy.save()
        old, new = _snapshot(previous), _snapshot(policy)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=policy, request=request, changes={
            "event": "numbering_policy_published",
            "direction": direction,
            "version": policy.version,
            "changed": {key: {"old": old.get(key) if old else None, "new": new[key]}
                        for key in POLICY_FIELDS if not old or old.get(key) != new[key]},
        })
    return policy


# --- قراءة السياسات ---

def policy_history(*, actor, request=None):
    with deciding_block(actor, request):
        require(actor, codes.MANAGE_SETTINGS)
    return NumberingPolicy.objects.order_by("direction", "-version")
