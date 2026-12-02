import logging
from pathlib import Path

from django.core.exceptions import ObjectDoesNotExist, ValidationError
from django.db import IntegrityError

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .. import codes
from ..models import ArchiveEvent, ArchiveFile, ArchiveLetter
from . import letters
from ._refusal import deciding_block
from .inspection import check_size, inspect
from .settings import effective_attachment_policy

logger = logging.getLogger(__name__)

ARCHIVED = "الكتاب مؤرشف؛ مرفقاته لا تُعدَّل."
DUPLICATE = "هذا الملف مرفق بالكتاب نفسه مسبقاً."
SAME_CONTENT = "النسخة التصحيحية مطابقة للملف الحالي."
REASON_REQUIRED = "سبب الاستبدال مطلوب."
UPLOAD_REUSED = "معرّف الرفع مستخدم لعملية أخرى."
ALREADY_REPLACED = "هذا المرفق استُبدل مسبقاً؛ استبدل النسخة الحالية."


class AttachmentNotFound(ObjectDoesNotExist):
    pass


class StoredFileMissing(Exception):
    pass


# --- أدوات مشتركة ---

def _hide_unless_visible(actor, letter_id):
    if not letters.visible_letters(actor).filter(pk=letter_id).exists():
        raise AttachmentNotFound(letter_id)


def authorize_upload(*, actor, letter_id, code, request=None):
    _hide_unless_visible(actor, letter_id)
    with deciding_block(actor, request):
        letters._require(actor, code, ArchiveLetter.objects.get(pk=letter_id))


def visible_file(actor, file_id):
    record = ArchiveFile.objects.select_related("letter").filter(pk=file_id).first()
    if record is None:
        raise AttachmentNotFound(file_id)
    _hide_unless_visible(actor, record.letter_id)
    return record


def _preflight(actor, letter_id, code, upload, request):
    authorize_upload(actor=actor, letter_id=letter_id, code=code, request=request)
    policy = effective_attachment_policy()
    check_size(upload, policy)
    return inspect(upload, policy)


def _store(record, upload):
    record.file.save(upload.name, upload, save=False)
    return record.file.name


def _discard(name):
    if not name:
        return
    storage = ArchiveFile._meta.get_field("file").storage
    try:
        storage.delete(name)
    except OSError:
        logger.warning("Archive file could not be removed after a failed save.")


def _retry(upload_id, *, actor, letter_id, supersedes_id=None):
    existing = ArchiveFile.objects.filter(upload_id=upload_id).first()
    if existing is None:
        return None
    if (existing.uploaded_by_id, existing.letter_id, existing.supersedes_id) != (actor.pk, letter_id, supersedes_id):
        raise ValidationError({"upload_id": UPLOAD_REUSED})
    return existing


def _new_record(letter, upload, result, *, actor, upload_id, source, source_details, supersedes=None, reason=""):
    from .search import extract

    text, text_source = extract(upload, result.kind)
    return ArchiveFile(
        letter=letter, original_name=Path(upload.name).name[:255], size=result.size, content_type=result.kind,
        page_count=result.page_count, sha256=result.sha256, source=source, source_details=source_details or {},
        upload_id=upload_id, uploaded_by=actor, supersedes=supersedes, replace_reason=reason,
        text=text, text_source="PDF" if text else "",  # فارغ: بانتظار OCR في الخلفية
    )


def _save_with_file(record, upload, stored):
    stored.append(_store(record, upload))
    record.save()
    return record


def _rollback_files(stored):
    for name in stored:
        _discard(name)
    stored.clear()


# --- الإضافة ---

def _may_attach_answer(actor, referral):
    from .referrals import NOT_OPEN, NOT_RECIPIENT, is_recipient

    if not is_recipient(actor, referral):
        raise ValidationError({"detail": NOT_RECIPIENT})
    if referral.status not in referral.OPEN:
        raise ValidationError({"detail": NOT_OPEN})


def authorize_answer_upload(*, actor, referral):
    _hide_unless_visible(actor, referral.letter_id)
    _may_attach_answer(actor, referral)


def add_file(*, actor, letter, upload, upload_id, request=None, source=ArchiveFile.Source.UPLOAD,
             source_details=None, referral=None):
    """referral: مرفق إجابة يرفعه المُحال إليه، فتكفيه الإحالة المفتوحة بدل archive.add_file."""
    scanned = source == ArchiveFile.Source.SCAN
    if scanned and referral is not None:
        raise ValidationError({"source": "مرفق الإجابة يُرفع ملفاً، لا من محطة مسح."})
    if referral is None:
        if scanned:
            authorize_upload(actor=actor, letter_id=letter.pk, code=codes.USE_STATION, request=request)
        result = _preflight(actor, letter.pk, codes.ADD_FILE, upload, request)
    else:
        authorize_answer_upload(actor=actor, referral=referral)
        policy = effective_attachment_policy()
        check_size(upload, policy)
        result = inspect(upload, policy)
    stored = []
    try:
        with deciding_block(actor, request):
            locked = ArchiveLetter.objects.select_for_update().get(pk=letter.pk)
            _hide_unless_visible(actor, locked.pk)
            if referral is None:
                letters._require(actor, codes.ADD_FILE, locked)
                if scanned:
                    letters._require(actor, codes.USE_STATION, locked)
            else:
                _may_attach_answer(actor, referral)
            existing = _retry(upload_id, actor=actor, letter_id=letter.pk)
            if existing is not None:
                return existing
            if locked.state == ArchiveLetter.State.ARCHIVED:
                raise ValidationError({"detail": ARCHIVED})
            if locked.files.filter(is_current=True, sha256=result.sha256).exists():
                raise ValidationError({"file": DUPLICATE})
            record = _new_record(locked, upload, result, actor=actor, upload_id=upload_id, source=source,
                                 source_details=source_details)
            record.referral = referral
            record = _save_with_file(record, upload, stored)
            ArchiveEvent.objects.create(letter=locked, kind=ArchiveEvent.Kind.FILE_ADDED, actor=actor, details={
                "file": record.pk, "pages": record.page_count, "name": record.original_name,
                "referral": getattr(referral, "pk", None), "source": record.source})
            from .search import refresh

            refresh(locked)
            record_event(AuditLog.Action.CREATE, actor=actor, target=record, request=request, changes={
                "event": "file_added", "letter": locked.pk, "file": record.pk, "type": record.content_type,
                "pages": record.page_count, "size": record.size, "sha256": record.sha256, "source": record.source,
            })
    except IntegrityError:
        _rollback_files(stored)
        existing = _retry(upload_id, actor=actor, letter_id=letter.pk)
        if existing is not None:
            return existing
        raise ValidationError({"file": DUPLICATE})
    except BaseException:
        _rollback_files(stored)
        raise
    return record


# --- الاستبدال بنسخة تصحيحية ---

def replace_file(*, actor, attachment, upload, upload_id, reason, request=None,
                 source=ArchiveFile.Source.UPLOAD, source_details=None):
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": REASON_REQUIRED})
    scanned = source == ArchiveFile.Source.SCAN
    if scanned:
        authorize_upload(actor=actor, letter_id=attachment.letter_id, code=codes.USE_STATION, request=request)
    result = _preflight(actor, attachment.letter_id, codes.REPLACE_FILE, upload, request)
    stored = []
    try:
        with deciding_block(actor, request):
            locked = ArchiveLetter.objects.select_for_update().get(pk=attachment.letter_id)
            old = ArchiveFile.objects.select_for_update().get(pk=attachment.pk)
            _hide_unless_visible(actor, locked.pk)
            letters._require(actor, codes.REPLACE_FILE, locked)
            if scanned:
                letters._require(actor, codes.USE_STATION, locked)
            existing = _retry(upload_id, actor=actor, letter_id=attachment.letter_id, supersedes_id=attachment.pk)
            if existing is not None:
                return existing
            if locked.state == ArchiveLetter.State.ARCHIVED:
                raise ValidationError({"detail": ARCHIVED})
            if not old.is_current:
                raise ValidationError({"detail": ALREADY_REPLACED})
            if old.sha256 == result.sha256:
                raise ValidationError({"file": SAME_CONTENT})
            if locked.files.filter(is_current=True, sha256=result.sha256).exists():
                raise ValidationError({"file": DUPLICATE})
            old.is_current = False
            old.save(update_fields=["is_current", "updated_at"])
            record = _save_with_file(_new_record(locked, upload, result, actor=actor, upload_id=upload_id,
                                                 source=source, source_details=source_details, supersedes=old,
                                                 reason=reason), upload, stored)
            ArchiveEvent.objects.create(letter=locked, kind=ArchiveEvent.Kind.FILE_REPLACED, actor=actor,
                                        details={"old": old.pk, "new": record.pk, "reason": reason})
            from .search import refresh

            refresh(locked)
            record_event(AuditLog.Action.UPDATE, actor=actor, target=record, request=request, changes={
                "event": "file_replaced", "letter": locked.pk, "old_file": old.pk, "new_file": record.pk,
                "old_sha256": old.sha256, "new_sha256": record.sha256, "pages": record.page_count,
            })
    except IntegrityError:
        _rollback_files(stored)
        existing = _retry(upload_id, actor=actor, letter_id=attachment.letter_id, supersedes_id=attachment.pk)
        if existing is not None:
            return existing
        raise ValidationError({"detail": ALREADY_REPLACED})
    except BaseException:
        _rollback_files(stored)
        raise
    return record


# --- التنزيل ---

def open_file(*, actor, file_id, request=None):
    record = ArchiveFile.objects.select_related("letter").filter(pk=file_id).first()
    if record is None:
        raise AttachmentNotFound(file_id)
    _hide_unless_visible(actor, record.letter_id)
    letters.require_download(actor, record.letter, request)
    storage = record.file.storage
    if record.purged_at or not record.file.name or not storage.exists(record.file.name):
        raise StoredFileMissing(record.pk)
    handle = storage.open(record.file.name, "rb")
    try:
        ArchiveEvent.objects.create(letter=record.letter, kind=ArchiveEvent.Kind.DOWNLOADED, actor=actor,
                                    details={"file": record.pk, "name": record.original_name})
        record_event(AuditLog.Action.READ, actor=actor, target=record, request=request, changes={
            "event": "file_downloaded", "letter": record.letter_id, "file": record.pk,
        })
    except BaseException:
        handle.close()
        raise
    return handle, record


def current_files(actor, letter):
    _hide_unless_visible(actor, letter.pk)
    return letter.files.filter(is_current=True)


def letter_files(actor, letter_id, *, history=False):
    _hide_unless_visible(actor, letter_id)
    rows = ArchiveFile.objects.filter(letter_id=letter_id)
    return rows if history else rows.filter(is_current=True)
