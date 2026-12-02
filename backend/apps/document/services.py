import logging
from contextlib import contextmanager
from contextvars import ContextVar

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import transaction
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.audit.models import AuditLog
from apps.profile.models import Profile
from apps.audit.services import record_event
from apps.authorization import engine

from . import codes
from .models import Document, DocumentType

logger = logging.getLogger(__name__)

EDITABLE_FIELDS = ("document_number", "issue_date", "expiry_date", "issuing_authority", "file")


def record_lookup_save(*, instance, is_create, actor=None, request=None):
    record_event(
        AuditLog.Action.CREATE if is_create else AuditLog.Action.UPDATE,
        actor=actor,
        target=instance,
        request=request,
    )


class _Refusal(Exception):
    def __init__(self, decision, resource):
        super().__init__(decision.reason)
        self.decision, self.resource = decision, resource


def _require(actor, code, resource):
    decision = engine.authorize(actor, code, resource, lock=True)
    if not decision:
        raise _Refusal(decision, resource)
    return decision


_deciding = ContextVar("document_deciding", default=False)


@contextmanager
def deciding_block(actor, request):
    if _deciding.get():
        with transaction.atomic():
            yield
        return
    token = _deciding.set(True)
    try:
        with transaction.atomic():
            yield
    except _Refusal as refusal:
        resource = refusal.resource if getattr(refusal.resource, "pk", None) else None
        engine.deny(actor, refusal.decision, resource=resource, request=request)
    finally:
        _deciding.reset(token)


OWN_DOCUMENT = "OWN_DOCUMENT"


def _refuse_own(actor, code, locked):
    actor_pk = getattr(actor, "pk", None)
    if actor_pk is not None and Profile.objects.filter(user_id=actor_pk, pk=locked.profile_id).exists():
        raise _Refusal(engine.Decision(False, code, OWN_DOCUMENT), locked)


class FileMissing(Exception):
    pass


def visible_documents(actor, queryset=None):
    if queryset is None:
        queryset = Document.objects.all()
    return engine.scope_queryset(actor, codes.VIEW, queryset)


def open_file(*, document, actor, request):
    with deciding_block(actor, request):
        locked = Document.objects.select_for_update().get(pk=document.pk)
        _require(actor, codes.VIEW, locked)
        name = locked.file.name
        if not name or not locked.file.storage.exists(name):
            raise FileMissing(locked.pk)
        record_event(AuditLog.Action.READ, actor=actor, target=locked, request=request, changes={"file": name})
    return locked.file.storage.open(name, "rb"), locked


def _locked(document):
    return Document.objects.select_for_update().get(pk=document.pk)


def _discard_stored(file):
    if file and file.name and file._committed:
        file.storage.delete(file.name)


def _remove_stored_file(document_id, storage, name, *, operation):
    try:
        storage.delete(name)
    except Exception:
        logger.exception(
            "Document %s: %s was saved, but file %s could not be removed from storage.", document_id, operation, name
        )


def create_document(*, profile, document_type, file, actor, request, document_number="",
                     issue_date=None, expiry_date=None, issuing_authority=""):
    document = Document(
        profile=profile,
        document_type=document_type,
        file=file,
        document_number=document_number,
        issue_date=issue_date,
        expiry_date=expiry_date,
        issuing_authority=issuing_authority,
    )
    try:
        with deciding_block(actor, request):
            _require(actor, codes.ADD, document)
            if not DocumentType.objects.filter(pk=document_type.pk, is_active=True).exists():
                raise ValidationError({"document_type": _("An inactive document type cannot be used for a new document.")})
            document.full_clean()
            document.save()
            record_event(AuditLog.Action.CREATE, actor=actor, target=document, request=request)
    except Exception:
        _discard_stored(document.file)
        raise
    return document


def update_document(*, document, actor, request, **fields):
    not_editable = sorted(set(fields) - set(EDITABLE_FIELDS))
    if not_editable:
        raise ValueError(f"These fields are not edited through update_document(): {', '.join(not_editable)}.")

    locked, new_file_stored = None, False
    try:
        with deciding_block(actor, request):
            locked = _locked(document)
            _require(actor, codes.CHANGE, locked)
            if locked.verification_status != Document.VerificationStatus.PENDING:
                raise ValueError("Cannot edit a document that has already been reviewed.")
            old_file = locked.file
            old_name = old_file.name
            changes = {}
            for field, value in fields.items():
                old = getattr(locked, field)
                if old != value:
                    changes[field] = {"old": str(old) if old else None, "new": str(value) if value else None}
                setattr(locked, field, value)
            locked.full_clean()
            locked.save()
            new_file_stored = old_name != locked.file.name
            record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request, changes=changes or None)
            if old_name and old_name != locked.file.name:
                document_id, storage = locked.pk, old_file.storage
                transaction.on_commit(
                    lambda: _remove_stored_file(document_id, storage, old_name, operation="replace_file")
                )
    except Exception:
        if new_file_stored:
            _discard_stored(locked.file)
        raise
    return locked


def _review(*, document, status, actor, request, note):
    code = codes.VERIFY if status == Document.VerificationStatus.VERIFIED else codes.REJECT
    with deciding_block(actor, request):
        locked = _locked(document)
        _require(actor, code, locked)
        _refuse_own(actor, code, locked)
        old_status = locked.verification_status
        if old_status != Document.VerificationStatus.PENDING:
            raise ValidationError(_("This document has already been reviewed."), code="already_reviewed")
        locked.verification_status = status
        locked.verified_by = actor
        locked.verified_at = timezone.now()
        locked.verification_note = note
        locked.full_clean()
        locked.save(update_fields=["verification_status", "verified_by", "verified_at", "verification_note", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE, actor=actor, target=locked, request=request,
            changes={"verification_status": {"old": old_status, "new": status}},
        )
    return locked


def verify_document(*, document, actor, request, note=""):
    return _review(document=document, status=Document.VerificationStatus.VERIFIED, actor=actor, request=request, note=note)


def reject_document(*, document, actor, request, note=""):
    return _review(document=document, status=Document.VerificationStatus.REJECTED, actor=actor, request=request, note=note)


def _set_active(*, document, active, audit_action, actor, request):
    with deciding_block(actor, request):
        locked = _locked(document)
        _require(actor, codes.RESTORE if active else codes.ARCHIVE, locked)
        if locked.is_active == active:
            if active:
                raise ValidationError(_("This document is already active."), code="already_active")
            raise ValidationError(_("This document is already archived."), code="already_archived")
        locked.is_active = active
        locked.full_clean()
        locked.save(update_fields=["is_active", "updated_at"])
        record_event(audit_action, actor=actor, target=locked, request=request)
    return locked


def archive_document(*, document, actor, request):
    return _set_active(document=document, active=False, audit_action=AuditLog.Action.SOFT_DELETE, actor=actor, request=request)


def restore_document(*, document, actor, request):
    return _set_active(document=document, active=True, audit_action=AuditLog.Action.RESTORE, actor=actor, request=request)


def delete_document(*, document, actor, request):
    if actor is None or not (actor.is_active and actor.is_superuser):
        raise PermissionDenied(_("Only an active superuser can permanently delete documents."))
    with transaction.atomic():
        locked = _locked(document)
        document_id, stored = locked.pk, locked.file
        record_event(
            AuditLog.Action.DELETE, actor=actor, target=locked, request=request,
            changes={
                "profile": locked.profile_id,
                "document_type": locked.document_type_id,
                "verification_status": locked.verification_status,
                "is_active": locked.is_active,
            },
        )
        locked.delete()
        if stored.name:
            name, storage = stored.name, stored.storage
            transaction.on_commit(lambda: _remove_stored_file(document_id, storage, name, operation="delete"))
