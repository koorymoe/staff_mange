from django.core.exceptions import PermissionDenied, ValidationError
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from ..models import Policy, User
from . import policy

NOT_ALLOWED_MESSAGE = "إدارة السياسات مقصورة على مدير نظام فعّال."


def _require_manager(actor):
    if not User.objects.filter(pk=getattr(actor, "pk", None), is_active=True, is_superuser=True).exists():
        raise PermissionDenied(NOT_ALLOWED_MESSAGE)


def create_policy(*, actor, code, title, content, is_required=True, request=None):
    with transaction.atomic():
        _require_manager(actor)
        draft = policy.create_policy_draft(code=code, title=title, content=content, is_required=is_required)
        record_event(AuditLog.Action.CREATE, actor=actor, target=draft, request=request,
                     changes={"code": draft.code, "version": draft.version, "is_required": draft.is_required})
    return draft


def create_next_version(*, actor, code, request=None):
    with transaction.atomic():
        _require_manager(actor)
        draft = policy.create_next_draft(code)
        record_event(AuditLog.Action.CREATE, actor=actor, target=draft, request=request,
                     changes={"code": draft.code, "version": draft.version})
    return draft


def edit_draft(*, actor, draft, request=None, **fields):
    with transaction.atomic():
        _require_manager(actor)
        locked = Policy.objects.select_for_update().get(pk=draft.pk)
        if locked.published_at is not None:
            raise ValidationError("النسخة المنشورة لا تُعدَّل؛ أنشئ نسخة جديدة.", code="policy_published")
        changes = {}
        for name in ("title", "content", "is_required"):
            if name in fields and getattr(locked, name) != fields[name]:
                changes[name] = {"old": getattr(locked, name), "new": fields[name]} if name != "content" else "changed"
                setattr(locked, name, fields[name])
        if changes:
            locked.full_clean()
            locked.save(update_fields=[*[name for name in changes], "updated_at"])
            record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request, changes=changes)
    return locked


def publish(*, actor, draft, request=None):
    with transaction.atomic():
        _require_manager(actor)
        published = policy.publish_draft(draft)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=published, request=request,
                     changes={"event": "published", "code": published.code, "version": published.version})
    return published


def set_active(*, actor, code, active, request=None):
    with transaction.atomic():
        _require_manager(actor)
        if not Policy.objects.filter(code=code).exists():
            raise ValidationError("لا توجد سياسة بهذا الرمز.", code="policy_code_missing")
        policy.set_policy_active(code, active)
        latest = Policy.objects.filter(code=code).order_by("-version").first()
        record_event(AuditLog.Action.RESTORE if active else AuditLog.Action.SOFT_DELETE, actor=actor, target=latest,
                     request=request, changes={"code": code, "is_active": active})
    return latest
