from django.core.exceptions import ValidationError
from django.utils.translation import gettext_lazy as _

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from ..codes import MANAGE_DEFINITION
from ..models import WorkflowDefinition, WorkflowStep, WorkflowTransition, WorkflowTransitionCondition
from ._refusal import atomic_deciding, require


MODELS = (WorkflowDefinition, WorkflowStep, WorkflowTransition, WorkflowTransitionCondition)
UNTRACKED = {"id", "created_at", "updated_at"}


def _fields(model):
    return [field for field in model._meta.concrete_fields if field.name not in UNTRACKED]


def _values(instance):
    return {field.name: getattr(instance, field.attname) for field in _fields(type(instance))}


def _definition_id(instance):
    if isinstance(instance, WorkflowDefinition):
        return instance.pk
    if isinstance(instance, WorkflowTransition):
        return getattr(instance.from_step, "definition_id", None) if instance.from_step_id else None
    if isinstance(instance, WorkflowTransitionCondition):
        return instance.transition.definition_id if instance.transition_id else None
    return instance.definition_id


def _lock(instance, actor):
    if type(instance) not in MODELS:
        raise TypeError(f"Not a workflow definition model: {type(instance).__name__}")
    definition_id = _definition_id(instance)
    definition = None
    if definition_id is not None:
        definition = WorkflowDefinition.objects.select_for_update().filter(pk=definition_id).first()
        if definition is None:
            raise ValidationError(_("This workflow definition no longer exists."))
    require(actor, MANAGE_DEFINITION, definition or instance)
    return definition


def save_part(*, instance, actor, request=None):
    with atomic_deciding(actor, request):
        _lock(instance, actor)
        stored = None
        if instance.pk is not None:
            stored = type(instance).objects.filter(pk=instance.pk).first()
            if stored is None:
                raise ValidationError(_("This record no longer exists."))
        instance.full_clean()
        instance.save()
        after = _values(instance)
        if stored is None:
            record_event(AuditLog.Action.CREATE, actor=actor, target=instance, request=request, changes=after)
        else:
            before = _values(stored)
            changes = {name: {"old": before[name], "new": value} for name, value in after.items() if before[name] != value}
            record_event(AuditLog.Action.UPDATE, actor=actor, target=instance, request=request, changes=changes or None)
        return instance


def delete_part(*, instance, actor, request=None):
    with atomic_deciding(actor, request):
        _lock(instance, actor)
        stored = type(instance).objects.filter(pk=instance.pk).first()
        if stored is None:
            raise ValidationError(_("This record no longer exists."))
        record_event(AuditLog.Action.DELETE, actor=actor, target=stored, request=request, changes=_values(stored))
        stored.delete()
