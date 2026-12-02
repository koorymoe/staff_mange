"""تتبّع الكتاب الوارد من وروده إلى إغلاقه: الإحالة إلى شخص أو وحدة، والاستلام، والإجابة، والرد، والإغلاق.

- الإحالة الأولى من سجل الأرشيف تحتاج archive.refer_letter على الكتاب. المستلم يحيل إلى غيره دون رمز إضافي،
  فالإحالة إليه هي ما يخوّله، وكذلك الاستلام والإجابة.
- الإحالة إلى وحدة يستلمها رئيسها الحالي (شاغل منصبها القيادي الوحيد، الوكيل قبل الأصيل)، فتنتقل مع تغيّر الشاغل.
- المستلم يرى الكتاب ومرفقاته ما دام طرفاً في إحالة عليه، ضمن درجة السرية التي يملكها.
- الإغلاق وإصدار الرد وإعادة الفتح لمن يملك archive.refer_letter.
- كل خطوة تُسجَّل في سجل أحداث الكتاب (لا يُعدَّل ولا يُحذف) وفي سجل التدقيق.
"""

from django.contrib.auth import get_user_model
from django.core.exceptions import ObjectDoesNotExist, ValidationError
from django.db import transaction
from django.db.models import Q
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.organisation.models import OrganisationUnit, Position, PositionAssignment

from .. import codes
from ..models import ArchiveEvent, ArchiveLetter, ArchiveReferral, Direction
from . import confidentiality
from ._refusal import Refusal, deciding_block

Status = ArchiveReferral.Status

NOT_INCOMING = "التتبّع للكتب الواردة المسجّلة فقط."
CLOSED_CASE = "المعاملة مغلقة؛ أعد فتحها أولاً."
ARCHIVED = "الكتاب مؤرشف؛ استرجعه أولاً."
ONE_RECIPIENT = "اختر شخصاً أو وحدة، واحداً فقط."
NO_HEAD = "للوحدة المختارة منصب قيادي غير محدد أو بلا شاغل؛ أحِل إلى شخص بعينه."
SELF = "لا تُحال المعاملة إليك نفسك."
INSTRUCTION_REQUIRED = "التوجيه مطلوب."
ANSWER_REQUIRED = "نص الإجابة مطلوب."
REASON_REQUIRED = "السبب مطلوب."
PAST_DUE = "موعد الإنجاز لا يكون في الماضي."
NOT_OPEN = "الإحالة لم تعد مفتوحة."
NOT_RECIPIENT = "هذه الإحالة ليست موجهة إليك."
CANNOT_VIEW = "المُحال إليه لا يملك الاطلاع على درجة سرية هذا الكتاب."
INACTIVE_USER = "الحساب المختار غير فعّال."
OPEN_REFERRALS = "للمعاملة إحالات مفتوحة؛ انتظر إجابتها أو اسحبها قبل الإغلاق."
NOT_CLOSED = "المعاملة ليست مغلقة."
REPLY_INVALID = "كتاب الرد يجب أن يكون صادراً مسجّلاً."
INACTIVE_UNIT = "الوحدة المختارة غير فعّالة."


class ReferralNotFound(ObjectDoesNotExist):
    pass


# --- رئاسة الوحدات (من الهيكل التنظيمي مباشرة؛ لا اعتماد على تطبيقات أخرى) ---

def _current(as_of):
    return Q(is_active=True, start_date__lte=as_of) & (Q(end_date__isnull=True) | Q(end_date__gte=as_of))


def _holders(position_id, unit_id, as_of):
    rows = list(PositionAssignment.objects.filter(_current(as_of), position_id=position_id, organisation_unit_id=unit_id)
                .select_related("profile"))
    acting = [row for row in rows if row.assignment_type == PositionAssignment.Type.ACTING]
    return acting or rows


def unit_heads(unit):
    """شاغلو منصب رئاسة الوحدة الآن. فارغ إن لم يكن للوحدة منصب قيادي فعّال واحد."""
    heads = list(Position.objects.filter(unit_id=unit.pk, is_leadership=True, is_active=True).order_by("pk")[:2])
    if len(heads) != 1:
        return []
    ids = [holder.profile.user_id for holder in _holders(heads[0].pk, unit.pk, timezone.localdate())]
    return list(get_user_model().objects.filter(pk__in=ids, is_active=True))


def headed_units(actor):
    """الوحدات التي يرأسها الشخص الآن."""
    if not getattr(actor, "is_authenticated", False):
        return []
    today = timezone.localdate()
    held = PositionAssignment.objects.filter(_current(today), profile__user=actor, position__is_leadership=True,
                                             position__is_active=True).values_list("position_id", "organisation_unit_id")
    units = []
    for position_id, unit_id in held:
        unit = OrganisationUnit(pk=unit_id)
        if any(user.pk == actor.pk for user in unit_heads(unit)) and position_id:
            units.append(unit_id)
    return units


def addressed_q(actor, prefix=""):
    """الإحالات الموجهة إلى الشخص: باسمه، أو إلى وحدة يرأسها."""
    return Q(**{f"{prefix}to_user": actor}) | Q(**{f"{prefix}to_unit__in": headed_units(actor)})


def participant_q(actor):
    """الكتب التي الشخص طرف في إحالاتها (مُحيلاً أو مُحالاً إليه): يراها ومرفقاتها."""
    if not getattr(actor, "is_authenticated", False):
        return Q(pk__in=[])
    rows = ArchiveReferral.objects.filter(addressed_q(actor) | Q(from_user=actor))
    return Q(pk__in=rows.values("letter_id"))


def is_participant(actor, letter):
    return ArchiveLetter.objects.filter(participant_q(actor), pk=letter.pk).exists()


def is_recipient(actor, referral):
    if referral.to_user_id is not None:
        return referral.to_user_id == getattr(actor, "pk", None)
    return referral.to_unit_id in headed_units(actor)


def recipients(referral):
    if referral.to_user_id is not None:
        return [referral.to_user]
    return unit_heads(referral.to_unit)


# --- أدوات ---

def _visible(actor, pk):
    from . import letters

    return letters.lock_visible(actor, pk)


def _require(actor, code, letter):
    from . import letters

    letters._require(actor, code, letter)


def _event(letter, kind, actor, **details):
    ArchiveEvent.objects.create(letter=letter, kind=kind, actor=actor, details=details)


def _audit(event, actor, target, request, **changes):
    record_event(AuditLog.Action.UPDATE, actor=actor, target=target, request=request, changes={"event": event, **changes})


def _trackable(letter):
    if letter.direction != Direction.INCOMING or letter.state == ArchiveLetter.State.DRAFT:
        raise ValidationError({"detail": NOT_INCOMING})
    if letter.state == ArchiveLetter.State.ARCHIVED:
        raise ValidationError({"detail": ARCHIVED})
    if letter.tracking == "CLOSED":
        raise ValidationError({"detail": CLOSED_CASE})


def sync(letter):
    """يحسب مسار المعاملة من إحالاتها. المغلقة تبقى مغلقة حتى تُعاد فتحها صراحة."""
    if letter.direction != Direction.INCOMING or letter.state == ArchiveLetter.State.DRAFT or letter.tracking == "CLOSED":
        return letter
    statuses = set(letter.referrals.values_list("status", flat=True))
    if Status.ACKNOWLEDGED in statuses:
        state = "IN_PROGRESS"
    elif Status.PENDING in statuses:
        state = "REFERRED"
    elif Status.ANSWERED in statuses or letter.reply_letter_id:
        state = "ANSWERED"
    else:
        state = "NEW"
    if letter.tracking != state:
        letter.tracking = state
        letter.save(update_fields=["tracking", "updated_at"])
    return letter


def _label(user):
    profile = getattr(user, "profile", None)
    return (getattr(profile, "name", "") or user.get_username()) if user else ""


def _unit_label(unit):
    return (getattr(unit, "name_ar", None) or getattr(unit, "name_en", None) or str(unit)) if unit else ""


def _notify(users, *, title, body, key, sender):
    """إشعار نظام بعد نجاح المعاملة. الاستثناء الوحيد من استقلال الأرشيف: apps.notifications."""
    ids = sorted({user.pk for user in users if user is not None and user.pk != getattr(sender, "pk", None)})
    if not ids:
        return

    def send():
        from apps.notifications.services import notify_system

        notify_system(recipients=ids, title=title, body=body, event_key=key, sender=sender)

    transaction.on_commit(send)


def _locked_referral(actor, referral_id):
    referral = ArchiveReferral.objects.select_for_update().filter(pk=referral_id).first()
    if referral is None:
        raise ReferralNotFound(referral_id)
    from . import letters

    if not letters.visible_letters(actor).filter(pk=referral.letter_id).exists():
        raise ReferralNotFound(referral_id)
    return referral


# --- الإحالة ---

def refer(*, actor, letter, instruction, to_user=None, to_unit=None, due_date=None, parent=None, request=None):
    instruction = (instruction or "").strip()
    if not instruction:
        raise ValidationError({"instruction": INSTRUCTION_REQUIRED})
    if (to_user is None) == (to_unit is None):
        raise ValidationError({"to": ONE_RECIPIENT})
    if due_date and due_date < timezone.localdate():
        raise ValidationError({"due_date": PAST_DUE})
    with deciding_block(actor, request):
        if parent is not None:
            parent = _locked_referral(actor, parent.pk)
            if parent.status not in ArchiveReferral.OPEN:
                raise ValidationError({"detail": NOT_OPEN})
            if not is_recipient(actor, parent):
                raise ValidationError({"detail": NOT_RECIPIENT})
            locked = ArchiveLetter.objects.select_for_update().get(pk=parent.letter_id)
        else:
            locked = _visible(actor, letter.pk)
            _require(actor, codes.REFER_LETTER, locked)
        _trackable(locked)
        if due_date is None and locked.due_date and locked.due_date >= timezone.localdate():
            due_date = locked.due_date  # الإحالة بلا موعد ترث موعد المعاملة
        if to_user is not None:
            if not to_user.is_active:
                raise ValidationError({"to_user": INACTIVE_USER})
            if to_user.pk == actor.pk:
                raise ValidationError({"to_user": SELF})
            people = [to_user]
        else:
            if not to_unit.is_active:
                raise ValidationError({"to_unit": INACTIVE_UNIT})
            people = unit_heads(to_unit)
            if not people:
                raise ValidationError({"to_unit": NO_HEAD})
            if all(person.pk == actor.pk for person in people):
                raise ValidationError({"to_unit": SELF})
        if not all(confidentiality.may_view_level(person, locked.confidentiality, locked) for person in people):
            raise ValidationError({"to": CANNOT_VIEW})
        referral = ArchiveReferral.objects.create(
            letter=locked, parent=parent, from_user=actor, to_user=to_user, to_unit=to_unit,
            instruction=instruction, due_date=due_date,
        )
        if parent is not None:
            parent.status, parent.closed_at = Status.FORWARDED, timezone.now()
            if parent.acknowledged_at is None:
                parent.acknowledged_at, parent.acknowledged_by = parent.closed_at, actor
            parent.save(update_fields=["status", "closed_at", "acknowledged_at", "acknowledged_by", "updated_at"])
        _event(locked, ArchiveEvent.Kind.REFERRED, actor, referral=referral.pk, parent=getattr(parent, "pk", None),
               to_user=_label(to_user) if to_user else None, to_unit=_unit_label(to_unit) if to_unit else None,
               instruction=instruction, due_date=due_date.isoformat() if due_date else None)
        _audit("letter_referred", actor, locked, request, referral=referral.pk, to_user=getattr(to_user, "pk", None),
               to_unit=getattr(to_unit, "pk", None), parent=getattr(parent, "pk", None))
        sync(locked)
        _notify(people, title=f"كتاب محال إليك: {locked.registry_number}", body=f"{locked.subject}\n{instruction}",
                key=f"archive:referral:{referral.pk}:new", sender=actor)
    return referral


def acknowledge(*, actor, referral, request=None):
    with deciding_block(actor, request):
        referral = _locked_referral(actor, referral.pk)
        if not is_recipient(actor, referral):
            raise ValidationError({"detail": NOT_RECIPIENT})
        if referral.status == Status.ACKNOWLEDGED:
            return referral
        if referral.status != Status.PENDING:
            raise ValidationError({"detail": NOT_OPEN})
        letter = ArchiveLetter.objects.select_for_update().get(pk=referral.letter_id)
        referral.status, referral.acknowledged_by, referral.acknowledged_at = Status.ACKNOWLEDGED, actor, timezone.now()
        referral.save(update_fields=["status", "acknowledged_by", "acknowledged_at", "updated_at"])
        _event(letter, ArchiveEvent.Kind.ACKNOWLEDGED, actor, referral=referral.pk)
        _audit("referral_acknowledged", actor, letter, request, referral=referral.pk)
        sync(letter)
    return referral


def answer(*, actor, referral, text, request=None):
    text = (text or "").strip()
    if not text:
        raise ValidationError({"answer": ANSWER_REQUIRED})
    with deciding_block(actor, request):
        referral = _locked_referral(actor, referral.pk)
        if not is_recipient(actor, referral):
            raise ValidationError({"detail": NOT_RECIPIENT})
        if referral.status not in ArchiveReferral.OPEN:
            raise ValidationError({"detail": NOT_OPEN})
        letter = ArchiveLetter.objects.select_for_update().get(pk=referral.letter_id)
        now = timezone.now()
        if referral.acknowledged_at is None:
            referral.acknowledged_by, referral.acknowledged_at = actor, now
        referral.status, referral.answer, referral.answered_by, referral.answered_at, referral.closed_at = (
            Status.ANSWERED, text, actor, now, now)
        referral.save(update_fields=["status", "answer", "answered_by", "answered_at", "closed_at", "acknowledged_by",
                                     "acknowledged_at", "updated_at"])
        _event(letter, ArchiveEvent.Kind.ANSWERED, actor, referral=referral.pk, answer=text,
               files=list(referral.files.values_list("pk", flat=True)))
        _audit("referral_answered", actor, letter, request, referral=referral.pk)
        sync(letter)
        # الإجابة تصل إلى كل من أحال في السلسلة.
        chain, step = [], referral
        while step is not None:
            chain.append(step.from_user)
            step = step.parent
        _notify(chain, title=f"أُجيبت الإحالة: {letter.registry_number}", body=f"{letter.subject}\n{text}",
                key=f"archive:referral:{referral.pk}:answered", sender=actor)
    return referral


def withdraw(*, actor, referral, reason, request=None):
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": REASON_REQUIRED})
    with deciding_block(actor, request):
        referral = _locked_referral(actor, referral.pk)
        letter = ArchiveLetter.objects.select_for_update().get(pk=referral.letter_id)
        if referral.from_user_id != actor.pk:
            _require(actor, codes.REFER_LETTER, letter)
        if referral.status not in ArchiveReferral.OPEN:
            raise ValidationError({"detail": NOT_OPEN})
        referral.status, referral.closed_at = Status.WITHDRAWN, timezone.now()
        referral.save(update_fields=["status", "closed_at", "updated_at"])
        _event(letter, ArchiveEvent.Kind.WITHDRAWN, actor, referral=referral.pk, reason=reason)
        _audit("referral_withdrawn", actor, letter, request, referral=referral.pk)
        people = recipients(referral)
        sync(letter)
        _notify(people, title=f"سُحبت إحالة: {letter.registry_number}", body=reason,
                key=f"archive:referral:{referral.pk}:withdrawn", sender=actor)
    return referral


# --- الرد والإغلاق ---

def link_reply(*, actor, letter, reply, request=None):
    with deciding_block(actor, request):
        locked = _visible(actor, letter.pk)
        _require(actor, codes.REFER_LETTER, locked)
        _trackable(locked)
        from . import letters

        reply = letters.visible_letters(actor).filter(pk=reply.pk).first()
        if reply is None or reply.direction != Direction.OUTGOING or reply.state == ArchiveLetter.State.DRAFT:
            raise ValidationError({"reply": REPLY_INVALID})
        if locked.reply_letter_id == reply.pk:
            return locked
        locked.reply_letter = reply
        locked.save(update_fields=["reply_letter", "updated_at"])
        from ..models import LetterLink

        # الرد جزء من سلسلة الكتاب أيضاً.
        if not LetterLink.objects.filter(Q(source=locked, target=reply) | Q(source=reply, target=locked)).exists():
            LetterLink.objects.create(source=locked, target=reply, kind=LetterLink.Kind.REPLY, created_by=actor)
        _event(locked, ArchiveEvent.Kind.REPLIED, actor, reply=reply.pk, registry_number=reply.registry_number)
        _audit("letter_replied", actor, locked, request, reply=reply.pk)
        sync(locked)
    return locked


def close(*, actor, letter, note="", request=None):
    with deciding_block(actor, request):
        locked = _visible(actor, letter.pk)
        _require(actor, codes.REFER_LETTER, locked)
        _trackable(locked)
        if locked.referrals.filter(status__in=ArchiveReferral.OPEN).exists():
            raise ValidationError({"detail": OPEN_REFERRALS})
        locked.tracking, locked.tracking_closed_at, locked.tracking_closed_by = "CLOSED", timezone.now(), actor
        locked.save(update_fields=["tracking", "tracking_closed_at", "tracking_closed_by", "updated_at"])
        _event(locked, ArchiveEvent.Kind.CLOSED, actor, note=(note or "").strip())
        _audit("letter_tracking_closed", actor, locked, request)
    return locked


def reopen(*, actor, letter, reason, request=None):
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": REASON_REQUIRED})
    with deciding_block(actor, request):
        locked = _visible(actor, letter.pk)
        _require(actor, codes.REFER_LETTER, locked)
        if locked.tracking != "CLOSED":
            raise ValidationError({"detail": NOT_CLOSED})
        if locked.state == ArchiveLetter.State.ARCHIVED:
            raise ValidationError({"detail": ARCHIVED})
        locked.tracking, locked.tracking_closed_at, locked.tracking_closed_by = "NEW", None, None
        locked.save(update_fields=["tracking", "tracking_closed_at", "tracking_closed_by", "updated_at"])
        _event(locked, ArchiveEvent.Kind.REOPENED, actor, reason=reason)
        _audit("letter_tracking_reopened", actor, locked, request, reason=reason)
        sync(locked)
    return locked


# --- القراءة ---

def letter_referrals(actor, letter_id):
    from . import letters

    letter = letters.get_visible(actor, letter_id)
    return ArchiveReferral.objects.filter(letter=letter).select_related(
        "from_user__profile", "to_user__profile", "to_unit", "acknowledged_by__profile", "answered_by__profile",
    ).prefetch_related("files").order_by("created_at", "pk")


def inbox(actor, box="mine"):
    """mine: الموجهة إليّ والمفتوحة؛ sent: ما أحلتُه؛ done: ما أنجزته أو أُغلق عندي."""
    from . import letters

    rows = ArchiveReferral.objects.filter(letter__in=letters.visible_letters(actor))
    if box == "sent":
        rows = rows.filter(from_user=actor)
    elif box == "done":
        rows = rows.filter(addressed_q(actor)).exclude(status__in=ArchiveReferral.OPEN)
    else:
        rows = rows.filter(addressed_q(actor), status__in=ArchiveReferral.OPEN)
    return rows.select_related("letter", "from_user__profile", "to_user__profile", "to_unit").order_by(
        "due_date", "-created_at", "pk") if box == "mine" else rows.select_related(
        "letter", "from_user__profile", "to_user__profile", "to_unit").order_by("-created_at", "pk")


def waiting_count(actor):
    return inbox(actor, "mine").count()


def overdue(referral, today=None):
    today = today or timezone.localdate()
    return bool(referral.due_date and referral.status in ArchiveReferral.OPEN and referral.due_date < today)


def require_refer(actor, letter):
    """للعرض فقط: هل يملك الشخص الإحالة الأولى على الكتاب."""
    if getattr(actor, "is_superuser", False):
        return True
    return engine.authorize(actor, codes.REFER_LETTER, letter).allowed and confidentiality.may_view_level(
        actor, letter.confidentiality, letter)


__all__ = ["Refusal"]
