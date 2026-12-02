from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine

from .. import codes
from ..models import AttachmentPolicy
from ..models.files import SINGLETON
from ._refusal import deciding_block, require

POLICY_FIELDS = ("max_file_bytes", "max_pages", "accept_images")
NOT_CONFIGURED = "لم تضبط إدارة النظام حدود مرفقات الأرشيف بعد؛ لا يمكن رفع الملفات حتى تُضبط."


class PolicyNotConfigured(ValidationError):
    pass


# --- قراءة السياسة الفعّالة ---

def _positive(value):
    return isinstance(value, int) and not isinstance(value, bool) and value >= 1


def effective_attachment_policy():
    policy = AttachmentPolicy.objects.filter(key=SINGLETON).first()
    if policy is None or not _positive(policy.max_file_bytes) or not _positive(policy.max_pages):
        raise PolicyNotConfigured({"file": NOT_CONFIGURED})
    return policy


# --- تعديل السياسة ---

def _clean(max_file_bytes, max_pages, accept_images):
    errors = {}
    if not _positive(max_file_bytes):
        errors["max_file_bytes"] = "أقصى حجم للملف مطلوب: عدد صحيح موجب بالبايت."
    if not _positive(max_pages):
        errors["max_pages"] = "أقصى عدد صفحات مطلوب: عدد صحيح موجب."
    if not isinstance(accept_images, bool):
        errors["accept_images"] = "قيمة قبول الصور يجب أن تكون نعم أو لا."
    if errors:
        raise ValidationError(errors)


def _snapshot(policy):
    return {field: getattr(policy, field) for field in POLICY_FIELDS} if policy else None


def update_attachment_policy(*, actor, max_file_bytes, max_pages, accept_images=True, request=None):
    _clean(max_file_bytes, max_pages, accept_images)
    values = {"max_file_bytes": max_file_bytes, "max_pages": max_pages, "accept_images": accept_images}
    with deciding_block(actor, request):
        require(actor, codes.MANAGE_SETTINGS)
        policy = AttachmentPolicy.objects.select_for_update().filter(key=SINGLETON).first()
        old = _snapshot(policy)
        if policy is None:
            try:
                with transaction.atomic():
                    policy = AttachmentPolicy.objects.create(key=SINGLETON, **values)
            except IntegrityError:
                policy = AttachmentPolicy.objects.select_for_update().get(key=SINGLETON)
                old = _snapshot(policy)
        if old is not None:
            changed = [field for field in POLICY_FIELDS if old[field] != values[field]]
            if not changed:
                return policy
            for field in changed:
                setattr(policy, field, values[field])
            policy.full_clean()
            policy.save(update_fields=[*changed, "updated_at"])
        record_event(AuditLog.Action.CREATE if old is None else AuditLog.Action.UPDATE, actor=actor, target=policy,
                     request=request, changes={
                         "event": "attachment_policy_saved",
                         "changed": {field: {"old": old[field] if old else None, "new": values[field]}
                                     for field in POLICY_FIELDS if not old or old[field] != values[field]},
                     })
    return policy


# --- قراءة السياسة ---

READERS = (codes.MANAGE_SETTINGS, codes.ADD_FILE, codes.REPLACE_FILE)


def read_attachment_policy(*, actor, request=None):
    if not set(READERS) & set(engine.held_codes(actor)):
        with deciding_block(actor, request):
            require(actor, codes.MANAGE_SETTINGS)
    return effective_attachment_policy()
