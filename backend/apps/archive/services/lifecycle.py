from django.core.exceptions import ValidationError
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .. import codes
from ..models import ArchiveEvent, ArchiveLetter
from ..models.letter import RESTORABLE_STATES
from . import letters
from ._refusal import deciding_block

NOT_REGISTERED = "لا يُؤرشف إلا كتاب مسجّل."
NOT_ARCHIVED = "الكتاب ليس مؤرشفاً."
UNKNOWN_PREVIOUS = "الحالة السابقة للأرشفة غير معروفة؛ لا يمكن الاسترجاع بأمان."
REASON_REQUIRED = "سبب الاسترجاع مطلوب."
ARCHIVE_FIELDS = ["state", "archived_at", "archived_by", "archived_from_state", "updated_at"]


# --- الأرشفة ---

def archive_letter(*, actor, letter, request=None, note=""):
    with deciding_block(actor, request):
        locked = letters.lock_visible(actor, letter.pk)
        letters._require(actor, codes.ARCHIVE_LETTER, locked)
        if locked.state == ArchiveLetter.State.ARCHIVED:
            return locked
        if locked.state not in RESTORABLE_STATES:
            raise ValidationError({"detail": NOT_REGISTERED})
        previous = locked.state
        locked.state = ArchiveLetter.State.ARCHIVED
        locked.archived_from_state, locked.archived_at, locked.archived_by = previous, timezone.now(), actor
        locked.save(update_fields=ARCHIVE_FIELDS)
        ArchiveEvent.objects.create(letter=locked, kind=ArchiveEvent.Kind.ARCHIVED, actor=actor,
                                    details={"from_state": previous, "note": (note or "").strip()})
        record_event(AuditLog.Action.SOFT_DELETE, actor=actor, target=locked, request=request, changes={
            "event": "letter_archived", "from_state": previous, "registry_number": locked.registry_number,
        })
    return locked


# --- الاسترجاع ---

def restore_letter(*, actor, letter, reason, request=None):
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": REASON_REQUIRED})
    with deciding_block(actor, request):
        locked = letters.lock_visible(actor, letter.pk)
        letters._require(actor, codes.RESTORE_LETTER, locked)
        if locked.state != ArchiveLetter.State.ARCHIVED:
            raise ValidationError({"detail": NOT_ARCHIVED})
        if locked.disposed_at:
            raise ValidationError({"detail": "أُتلف هذا الكتاب نظامياً؛ لا يُسترجع."})
        previous = locked.archived_from_state
        if previous not in RESTORABLE_STATES:
            raise ValidationError({"detail": UNKNOWN_PREVIOUS})
        archived_at = locked.archived_at
        locked.state = previous
        locked.archived_from_state, locked.archived_at, locked.archived_by = None, None, None
        locked.save(update_fields=ARCHIVE_FIELDS)
        ArchiveEvent.objects.create(letter=locked, kind=ArchiveEvent.Kind.RESTORED, actor=actor, details={
            "to_state": previous, "archived_at": archived_at.isoformat(), "reason": reason,
        })
        record_event(AuditLog.Action.RESTORE, actor=actor, target=locked, request=request, changes={
            "event": "letter_restored", "to_state": previous, "registry_number": locked.registry_number,
        })
    return locked
