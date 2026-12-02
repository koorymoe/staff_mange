"""مواعيد المعاملات والتذكير والتنبيه والتصعيد.

- موعد المعاملة يُقترح عند تسجيل الوارد من الإعدادات (عاجل، ثم وزارة، ثم الافتراضي)، ويعدّله من يملك refer_letter.
- الإحالة بلا موعد ترث موعد المعاملة.
- التذكير قبل الموعد ويوم الاستحقاق والتأخير يصل إلى المُحال إليه، والتأخير يصل أيضاً إلى المُحيل (حسب الإعدادات).
- التصعيد إلى رئيس الوحدة الأعلى: يدوياً لمن يملك archive.escalate_referral، وتلقائياً فقط إن فعّله المسؤول.
- كل تنبيه له مفتاح فريد، فتشغيل الجدولة مرتين لا يكرره.
"""

import datetime

from django.contrib.auth import get_user_model
from django.core.exceptions import ValidationError
from django.db import transaction
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.organisation.models import OrganisationUnit, UnitMembership

from .. import codes
from ..models import ArchiveEvent, ArchiveLetter, ArchiveReferral, TrackingSettings
from ._refusal import deciding_block
from .referrals import _notify, _require, _trackable, _visible, unit_heads

SETTINGS_FIELDS = ("default_days", "ministry_days", "urgent_days", "remind_days_before", "notify_on_due_day",
                   "notify_referrer_when_late", "escalation_enabled", "escalate_after_days")
PAST_DUE = "الموعد لا يكون في الماضي."
NO_TARGET = "لا يوجد مسؤول أعلى بشاغل محدد لهذه الإحالة."
NOT_OPEN = "الإحالة لم تعد مفتوحة."
ALREADY = "رُفعت هذه الإحالة من قبل."


def default_due(letter, settings=None):
    settings = settings or TrackingSettings.current()
    base = timezone.localdate()
    party_kind = getattr(letter.party, "kind", None)
    days = (settings.urgent_days if letter.urgent and settings.urgent_days else None) \
        or (settings.ministry_days if party_kind == "MINISTRY" and settings.ministry_days else None) \
        or settings.default_days
    return base + datetime.timedelta(days=days) if days else None


def set_deadline(*, actor, letter, due_date, urgent, request=None):
    if due_date and due_date < timezone.localdate():
        raise ValidationError({"due_date": PAST_DUE})
    with deciding_block(actor, request):
        locked = _visible(actor, letter.pk)
        _require(actor, codes.REFER_LETTER, locked)
        _trackable(locked)
        if (locked.due_date, locked.urgent) == (due_date, urgent):
            return locked
        before = locked.due_date
        locked.due_date, locked.urgent = due_date, urgent
        locked.save(update_fields=["due_date", "urgent", "updated_at"])
        ArchiveEvent.objects.create(letter=locked, kind=ArchiveEvent.Kind.DEADLINE, actor=actor, details={
            "old": before.isoformat() if before else None, "new": due_date.isoformat() if due_date else None, "urgent": urgent,
        })
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request,
                     changes={"event": "letter_deadline", "due_date": str(due_date), "urgent": urgent})
    return locked


# --- المسؤول الأعلى ---

def _units_of(user):
    today = timezone.localdate()
    return list(UnitMembership.objects.filter(profile__user=user, is_active=True, start_date__lte=today)
                .exclude(end_date__lt=today).values_list("organisation_unit_id", flat=True))


def escalation_target(referral):
    """رئيس أقرب وحدة أعلى له شاغل غير المُحال إليه: من وحدة الإحالة، أو من وحدة الشخص المُحال إليه."""
    recipients = {referral.to_user_id} if referral.to_user_id else {user.pk for user in unit_heads(referral.to_unit)}
    if referral.to_unit_id:
        start = [referral.to_unit.parent_id]
    else:
        start = _units_of(referral.to_user) or [getattr(referral.letter, "owning_unit_id", None)]
    for unit_id in start:
        seen = set()
        while unit_id and unit_id not in seen:
            seen.add(unit_id)
            unit = OrganisationUnit.objects.filter(pk=unit_id).first()
            if unit is None:
                break
            heads = [user for user in unit_heads(unit) if user.pk not in recipients]
            if heads:
                return heads
            unit_id = unit.parent_id
    return []


def _escalate(referral, *, actor, automatic, request=None, sender=None):
    letter = ArchiveLetter.objects.select_for_update().get(pk=referral.letter_id)
    targets = escalation_target(referral)
    if not targets:
        raise ValidationError({"detail": NO_TARGET})
    now = timezone.now()
    referral.escalated_at, referral.escalated_to = now, targets[0]
    referral.save(update_fields=["escalated_at", "escalated_to", "updated_at"])
    ArchiveEvent.objects.create(letter=letter, kind=ArchiveEvent.Kind.ESCALATED, actor=None if automatic else actor, details={
        "referral": referral.pk, "to": [getattr(getattr(user, "profile", None), "name", "") or user.get_username() for user in targets],
        "automatic": automatic,
    })
    record_event(AuditLog.Action.UPDATE, actor=actor, target=letter, request=request,
                 changes={"event": "referral_escalated", "referral": referral.pk, "automatic": automatic})
    whom = referral.to_user or referral.to_unit
    _notify(targets, title=f"تصعيد: إحالة متأخرة على الكتاب {letter.registry_number}",
            body=f"{letter.subject}\nالمُحال إليه: {whom}\nالموعد: {referral.due_date or '—'}",
            key=f"archive:referral:{referral.pk}:escalated", sender=sender or actor)
    return referral


def escalate(*, actor, referral, request=None):
    with deciding_block(actor, request):
        from .referrals import _locked_referral

        referral = _locked_referral(actor, referral.pk)
        letter = ArchiveLetter.objects.get(pk=referral.letter_id)
        _require(actor, codes.ESCALATE_REFERRAL, letter)
        if referral.status not in ArchiveReferral.OPEN:
            raise ValidationError({"detail": NOT_OPEN})
        if referral.escalated_at:
            raise ValidationError({"detail": ALREADY})
        return _escalate(referral, actor=actor, automatic=False, request=request)


# --- الجدولة اليومية ---

def remind(today=None, *, sender=None):
    """يعيد عدد التنبيهات المرسلة. آمن للتكرار."""
    from core.system_actor import system_actor

    today = today or timezone.localdate()
    system = system_actor("archive reminders")
    settings = TrackingSettings.current()
    sent = 0
    rows = ArchiveReferral.objects.filter(status__in=ArchiveReferral.OPEN, due_date__isnull=False).select_related(
        "letter", "to_user", "to_unit", "from_user")
    for row in rows:
        left = (row.due_date - today).days
        people = [row.to_user] if row.to_user_id else unit_heads(row.to_unit)
        title, key, also = None, None, []
        if left > 0 and left == settings.remind_days_before:
            title, key = f"تذكير: موعد إحالة الكتاب {row.letter.registry_number} بعد {left} يوم", f"remind:{row.due_date}"
        elif left == 0 and settings.notify_on_due_day:
            title, key = f"اليوم موعد إحالة الكتاب {row.letter.registry_number}", "due"
        elif left < 0:
            title, key = f"إحالة متأخرة: الكتاب {row.letter.registry_number}", "late"
            if settings.notify_referrer_when_late:
                also = [row.from_user]
        if title:
            with transaction.atomic():
                # مرسل الإشعار هو المُحيل (حساب حقيقي)، والتذكير يصل حتى لو كان هو المستلم.
                _deliver(people + also, title=title, body=row.letter.subject, key=f"archive:referral:{row.pk}:{key}",
                         sender=sender or row.from_user)
            sent += 1
        if (left < 0 and settings.escalation_enabled and -left >= settings.escalate_after_days and not row.escalated_at):
            try:
                with transaction.atomic():
                    locked = ArchiveReferral.objects.select_for_update().get(pk=row.pk)
                    if not locked.escalated_at and locked.status in ArchiveReferral.OPEN:
                        _escalate(locked, actor=system, automatic=True, sender=sender or row.from_user)
                        sent += 1
            except ValidationError:
                continue
    return sent


def _deliver(users, *, title, body, key, sender):
    """التذكير المجدول يصل حتى لو كان المرسل هو المستلم (لا مرسل بشري)."""
    from apps.notifications.services import notify_system

    ids = sorted({user.pk for user in users if user is not None})
    if ids:
        transaction.on_commit(lambda: notify_system(recipients=ids, title=title, body=body, event_key=key, sender=sender))


# --- الإعدادات ---

def save_settings(*, actor, values, request=None):
    with deciding_block(actor, request):
        from ._refusal import require

        require(actor, codes.MANAGE_SETTINGS)
        settings = TrackingSettings.objects.select_for_update().get_or_create(key="default")[0]
        changed = {field: values[field] for field in SETTINGS_FIELDS if field in values and getattr(settings, field) != values[field]}
        for field, value in changed.items():
            setattr(settings, field, value)
        if changed:
            settings.full_clean()
            settings.save()
            record_event(AuditLog.Action.UPDATE, actor=actor, target=settings, request=request,
                         changes={"event": "tracking_settings", **{key: str(value) for key, value in changed.items()}})
    return settings


__all__ = ["get_user_model"]
