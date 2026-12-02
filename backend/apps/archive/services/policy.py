"""محدودية الاطلاع، والطباعة المسجّلة، وسياسة الاحتفاظ والإتلاف النظامي.

- الكتاب «محدود الاطلاع» لا يراه إلا منشئه ومسجّله وأطراف إحالاته ومن في قائمة الاطلاع، حتى من يملك العرض. تغييره لمن يملك
  archive.restrict_letter.
- الطباعة تحتاج archive.print_letter فوق العرض، وتُسجَّل في سجل الكتاب، وتحمل نسختها اسم الطابع ووقت الطباعة.
- قاعدة الاحتفاظ الأدق تغلب. الإتلاف لا يكون إلا لكتاب مؤرشف انتهت مدته وقاعدته «إتلاف» أو «مراجعة»، لمن يملك
  archive.dispose_letter، مع سند ورقم محضر. يُحذف محتوى المرفقات من التخزين ويبقى السجل والبصمات ومحضر الإتلاف.
"""

import datetime
import logging

from django.contrib.auth import get_user_model
from django.core.exceptions import ValidationError
from django.db.models import Q
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .. import codes
from ..models import ArchiveEvent, ArchiveFile, ArchiveLetter, Disposal, LetterAccess, RetentionRule
from ._refusal import deciding_block

logger = logging.getLogger(__name__)

NOT_ARCHIVED = "لا يُتلف إلا كتاب مؤرشف."
NOT_DUE = "لم تنتهِ مدة حفظ هذا الكتاب بعد، أو قاعدته «حفظ دائم»."
ALREADY = "أُتلف هذا الكتاب من قبل."
REASON = "سند الإتلاف ورقم المحضر مطلوبان."
HELD = "على الكتاب تجميد قانوني (قضية أو تدقيق)؛ لا يُتلف حتى يُرفع."
OPEN_CASE = "للكتاب إحالات مفتوحة."


def _letters():
    from . import letters

    return letters


def restriction_q(actor):
    """شرط على الكتب: غير المحدودة، أو المحدودة التي الشخص من المسموح لهم."""
    if getattr(actor, "is_superuser", False):
        return Q()
    if not getattr(actor, "is_authenticated", False):
        return Q(restricted=False)
    from .referrals import participant_q

    allowed = ArchiveLetter.objects.filter(
        Q(created_by=actor) | Q(registered_by=actor) | Q(access_list__user=actor) | participant_q(actor)
    ).values("pk")
    return Q(restricted=False) | Q(pk__in=allowed)


# --- محدودية الاطلاع ---

def set_restricted(*, actor, letter, restricted, request=None):
    letters = _letters()
    with deciding_block(actor, request):
        locked = letters.lock_visible(actor, letter.pk)
        letters._require(actor, codes.RESTRICT_LETTER, locked)
        if locked.restricted == restricted:
            return locked
        locked.restricted = restricted
        locked.save(update_fields=["restricted", "updated_at"])
        ArchiveEvent.objects.create(letter=locked, kind=ArchiveEvent.Kind.RESTRICTED, actor=actor, details={"restricted": restricted})
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request,
                     changes={"event": "letter_restricted", "restricted": restricted})
    return locked


def _name(user):
    profile = getattr(user, "profile", None)
    return getattr(profile, "name", "") or user.get_username()


def change_access(*, actor, letter, user, allow, request=None):
    letters = _letters()
    from . import confidentiality

    with deciding_block(actor, request):
        locked = letters.lock_visible(actor, letter.pk)
        letters._require(actor, codes.RESTRICT_LETTER, locked)
        exists = LetterAccess.objects.filter(letter=locked, user=user)
        if allow:
            if exists.exists():
                return locked
            if not user.is_active:
                raise ValidationError({"user": "الحساب غير فعّال."})
            if not confidentiality.may_view_level(user, locked.confidentiality, locked):
                raise ValidationError({"user": "الشخص لا يملك الاطلاع على درجة سرية هذا الكتاب."})
            LetterAccess.objects.create(letter=locked, user=user, granted_by=actor)
        else:
            if not exists.exists():
                return locked
            exists.delete()
        ArchiveEvent.objects.create(letter=locked, kind=ArchiveEvent.Kind.ACCESS, actor=actor,
                                    details={"user": _name(user), "allow": allow})
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request,
                     changes={"event": "letter_access", "user": user.pk, "allow": allow})
    return locked


def access_list(actor, letter_id):
    letter = _letters().get_visible(actor, letter_id)
    return LetterAccess.objects.filter(letter=letter).select_related("user__profile", "granted_by__profile").order_by("created_at")


# --- التجميد القانوني ---

def set_hold(*, actor, letter, hold, reason="", request=None):
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": "السبب مطلوب (رقم القضية أو التدقيق)."})
    letters = _letters()
    with deciding_block(actor, request):
        locked = letters.lock_visible(actor, letter.pk)
        letters._require(actor, codes.HOLD_LETTER, locked)
        if locked.disposed_at:
            raise ValidationError({"detail": ALREADY})
        if locked.legal_hold == hold:
            return locked
        locked.legal_hold, locked.hold_reason = hold, reason if hold else ""
        locked.save(update_fields=["legal_hold", "hold_reason", "updated_at"])
        ArchiveEvent.objects.create(letter=locked, kind=ArchiveEvent.Kind.HOLD, actor=actor, details={"hold": hold, "reason": reason})
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request,
                     changes={"event": "letter_hold", "hold": hold, "reason": reason})
    return locked


# --- الطباعة ---

def print_letter(*, actor, letter, request=None):
    letters = _letters()
    with deciding_block(actor, request):
        found = letters.get_visible(actor, letter.pk)
        letters._require_reading(actor, codes.VIEW_LETTER, found)
        letters._require(actor, codes.PRINT_LETTER, found)
        ArchiveEvent.objects.create(letter=found, kind=ArchiveEvent.Kind.PRINTED, actor=actor)
        record_event(AuditLog.Action.READ, actor=actor, target=found, request=request, changes={"event": "letter_printed"})
    return found, {"by": _name(actor), "at": timezone.now().isoformat(), "body": render_body(found)}


FIELDS = ("number", "date", "party", "subject", "signatory", "signatory_title")


def render_body(letter):
    """يملأ حقول القالب من بيانات الكتاب. الرقم والتاريخ يظهران بعد التسجيل فقط."""
    if not letter.body:
        return ""
    values = {
        "number": letter.registry_number or "……", "date": (letter.letter_date or timezone.localdate()).strftime("%Y/%m/%d"),
        "party": getattr(letter.party, "name_ar", "") or "……", "subject": letter.subject,
        "signatory": _name(letter.signatory) if letter.signatory_id else "……", "signatory_title": letter.signatory_title or "",
    }
    from .rich_text import fill

    return fill(letter.body, {key: values[key] for key in FIELDS})


# --- الاحتفاظ ---

def rule_for(letter, rules=None):
    rules = rules if rules is not None else list(RetentionRule.objects.filter(is_active=True))

    def fits(rule):
        return rule.category_id in (None, letter.category_id) and rule.letter_type_id in (None, letter.letter_type_id)

    matching = [rule for rule in rules if fits(rule)]
    matching.sort(key=lambda rule: (rule.category_id is None and rule.letter_type_id is None,
                                    rule.category_id is None, rule.letter_type_id is None))
    return matching[0] if matching else None


def base_date(letter):
    return letter.letter_date or (timezone.localtime(letter.registered_at).date() if letter.registered_at else None)


def retention_until(letter, rule=None):
    rule = rule if rule is not None else rule_for(letter)
    start = base_date(letter)
    if rule is None or rule.action == RetentionRule.Action.PERMANENT or not rule.years or start is None:
        return None
    try:
        return start.replace(year=start.year + rule.years)
    except ValueError:  # 29 شباط
        return start.replace(year=start.year + rule.years, day=28)


def due_for_disposal(actor, today=None):
    """الكتب المؤرشفة التي انتهت مدة حفظها وقاعدتها إتلاف أو مراجعة، مما يراه الشخص."""
    today = today or timezone.localdate()
    rules = list(RetentionRule.objects.filter(is_active=True))
    if not rules:
        return []
    rows = _letters().visible_letters(actor).filter(state=ArchiveLetter.State.ARCHIVED, disposed_at__isnull=True, legal_hold=False)
    found = []
    for letter in rows.select_related("category", "letter_type", "party").order_by("letter_date", "pk")[:2000]:
        rule = rule_for(letter, rules)
        until = retention_until(letter, rule)
        if until and until <= today and rule.action in (RetentionRule.Action.DESTROY, RetentionRule.Action.REVIEW):
            found.append((letter, rule, until))
    return found


def dispose(*, actor, letter, reason, reference, request=None):
    reason, reference = (reason or "").strip(), (reference or "").strip()
    if not reason or not reference:
        raise ValidationError({"reason": REASON})
    letters = _letters()
    purge = []
    with deciding_block(actor, request):
        locked = letters.lock_visible(actor, letter.pk)
        letters._require(actor, codes.DISPOSE_LETTER, locked)
        if locked.disposed_at:
            raise ValidationError({"detail": ALREADY})
        if locked.legal_hold:
            raise ValidationError({"detail": HELD})
        if locked.state != ArchiveLetter.State.ARCHIVED:
            raise ValidationError({"detail": NOT_ARCHIVED})
        if locked.referrals.filter(status__in=["PENDING", "ACKNOWLEDGED"]).exists():
            raise ValidationError({"detail": OPEN_CASE})
        rule = rule_for(locked)
        until = retention_until(locked, rule)
        if not until or until > timezone.localdate() or rule.action == RetentionRule.Action.PERMANENT:
            raise ValidationError({"detail": NOT_DUE})
        now = timezone.now()
        records = list(ArchiveFile.objects.filter(letter=locked, purged_at__isnull=True).order_by("pk"))
        Disposal.objects.create(letter=locked, rule=rule, reason=reason, reference=reference, disposed_by=actor, files=[
            {"id": row.pk, "name": row.original_name, "sha256": row.sha256, "size": row.size} for row in records])
        for row in records:
            purge.append(row.file.name)
            row.purged_at, row.text = now, ""
            row.save(update_fields=["purged_at", "text", "updated_at"])
        locked.disposed_at, locked.search_text = now, ""
        locked.save(update_fields=["disposed_at", "search_text", "updated_at"])
        ArchiveEvent.objects.create(letter=locked, kind=ArchiveEvent.Kind.DISPOSED, actor=actor, details={
            "reference": reference, "reason": reason, "rule": rule.name, "files": len(records)})
        record_event(AuditLog.Action.SOFT_DELETE, actor=actor, target=locked, request=request, changes={
            "event": "letter_disposed", "reference": reference, "files": [row.pk for row in records]})
        from django.db import transaction

        # حذف المحتوى من التخزين بعد نجاح المعاملة فقط.
        transaction.on_commit(lambda: _purge(purge))
    return locked


def _purge(names):
    storage = ArchiveFile._meta.get_field("file").storage
    for name in names:
        try:
            if name and storage.exists(name):
                storage.delete(name)
        except OSError:
            logger.warning("Archive disposal could not remove a stored file.")


__all__ = ["datetime", "get_user_model"]
