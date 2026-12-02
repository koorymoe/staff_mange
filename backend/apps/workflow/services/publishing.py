from django.core.exceptions import ValidationError
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from ..codes import PUBLISH_DEFINITION
from ..models import DefinitionStatus, WorkflowDefinition
from ..validation import validate_definition
from ._refusal import atomic_deciding, require


def _lock_family(code, subject_type):
    return list(
        WorkflowDefinition.objects.select_for_update().filter(code=code, subject_type=subject_type).order_by("pk")
    )


def _record(actor, definition, old, new, request):
    record_event(
        AuditLog.Action.UPDATE, actor=actor, target=definition, request=request,
        changes={"status": {"old": old, "new": new}, "workflow": definition.code, "version": definition.version},
    )


def publish_definition(*, definition, actor, request=None):
    with atomic_deciding(actor, request):
        identity = WorkflowDefinition.objects.filter(pk=definition.pk).values("code", "subject_type").first()
        if identity is None:
            raise ValidationError(_("This workflow definition no longer exists."))
        family = _lock_family(identity["code"], identity["subject_type"])
        target = next((row for row in family if row.pk == definition.pk), None)
        if target is None:
            raise ValidationError(_("This workflow definition changed meanwhile; try again."))

        require(actor, PUBLISH_DEFINITION, target)

        if target.status != DefinitionStatus.DRAFT:
            raise ValidationError(_("Only a draft can be published; this version is %(status)s.")
                                  % {"status": target.get_status_display()})
        if any(row.status != DefinitionStatus.DRAFT and row.version > target.version for row in family):
            raise ValidationError(_("A later version of this workflow is already published."))
        validate_definition(target)

        now = timezone.now()
        for previous in (row for row in family if row.status == DefinitionStatus.ACTIVE):
            previous.status = DefinitionStatus.ARCHIVED
            previous.save(update_fields=["status", "updated_at"])
            _record(actor, previous, DefinitionStatus.ACTIVE, DefinitionStatus.ARCHIVED, request)
        target.status, target.activated_at = DefinitionStatus.ACTIVE, now
        target.save(update_fields=["status", "activated_at", "updated_at"])
        _record(actor, target, DefinitionStatus.DRAFT, DefinitionStatus.ACTIVE, request)
        return target
