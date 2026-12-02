"""إدارة تعريفات المسارات من الواجهة، فوق save_part / delete_part / publish_definition فقط.

كل كتابة جزءاً جزءاً تمرّ بـ save_part أو delete_part (الصلاحية، حماية المسودة، التدقيق). العمليات المركّبة
(نسخة جديدة، حذف مسودة كاملة) تقرّر الصلاحية أولاً خارج المعاملة — فيُحفظ سجل الرفض — ثم تكتب ذرّياً: كلها أو لا شيء.
"""

from django.core.exceptions import ValidationError
from django.db import transaction
from django.db.models import Max
from django.utils.translation import gettext_lazy as _

from apps.authorization import engine

from ..codes import MANAGE_DEFINITION, PUBLISH_DEFINITION
from ..models import DefinitionStatus, WorkflowDefinition, WorkflowStep, WorkflowTransition, WorkflowTransitionCondition
from ..subjects import check_registered
from .definitions import delete_part, save_part

STEP_FIELDS = ("code", "name_en", "name_ar", "step_type", "order", "assignment_strategy", "unit_id", "position_id", "due_days",
               "escalate_own", "position_kind_id")


def can_read(actor):
    """القراءة لمن يملك الإدارة أو النشر (أو المدير العام، عبر المحرك)."""
    probe = WorkflowDefinition()
    return bool(engine.authorize(actor, MANAGE_DEFINITION, probe) or engine.authorize(actor, PUBLISH_DEFINITION, probe))


def require_read(actor, request=None):
    if not can_read(actor):
        engine.require(actor, MANAGE_DEFINITION, WorkflowDefinition(), request=request)


def _family(code, subject_type):
    return WorkflowDefinition.objects.filter(code=code, subject_type=subject_type)


def create_definition(*, actor, code, subject_type, name_en, name_ar="", request=None):
    """تعريف جديد برمز جديد (النسخة 1). لرمز موجود: «نسخة جديدة» من نسخة سابقة."""
    check_registered(subject_type)
    if code and _family(code, subject_type).exists():
        raise ValidationError({"code": _("A workflow with this code already exists; make a new version of it instead.")})
    definition = WorkflowDefinition(code=code, subject_type=subject_type, version=1, name_en=name_en, name_ar=name_ar or None)
    return save_part(instance=definition, actor=actor, request=request)


def new_version(*, actor, source, request=None):
    """ينسخ نسخة منشورة أو مؤرشفة إلى مسودة برقم تالٍ، بخطواتها وانتقالاتها وشروطها، مرتبطة بها كسابقة."""
    engine.require(actor, MANAGE_DEFINITION, source, request=request)
    with transaction.atomic():
        source = WorkflowDefinition.objects.select_for_update().get(pk=source.pk)
        family = _family(source.code, source.subject_type).select_for_update()
        if source.status == DefinitionStatus.DRAFT:
            raise ValidationError(_("This version is still a draft; edit it directly."))
        if family.filter(status=DefinitionStatus.DRAFT).exists():
            raise ValidationError(_("A draft of this workflow already exists; edit it or delete it first."))
        number = (family.aggregate(top=Max("version"))["top"] or 0) + 1
        draft = save_part(instance=WorkflowDefinition(
            code=source.code, subject_type=source.subject_type, version=number, name_en=source.name_en,
            name_ar=source.name_ar, predecessor=source, withdraw_policy=source.withdraw_policy,
            past_handlers_see=source.past_handlers_see,
        ), actor=actor, request=request)
        steps = {}
        for old in WorkflowStep.objects.filter(definition=source).order_by("pk"):
            copy = WorkflowStep(definition=draft, **{name: getattr(old, name) for name in STEP_FIELDS})
            steps[old.pk] = save_part(instance=copy, actor=actor, request=request)
        for old in WorkflowTransition.objects.filter(definition=source).order_by("pk"):
            copy = save_part(instance=WorkflowTransition(
                from_step=steps[old.from_step_id], to_step=steps[old.to_step_id], action=old.action,
                requires_comment=old.requires_comment,
            ), actor=actor, request=request)
            for link in WorkflowTransitionCondition.objects.filter(transition=old).order_by("pk"):
                save_part(instance=WorkflowTransitionCondition(transition=copy, condition_id=link.condition_id),
                          actor=actor, request=request)
    return draft


def delete_draft(*, actor, definition, request=None):
    """يحذف مسودة كاملة بأجزائها (كل جزء يُسجَّل). المنشور والمؤرشف لا يُحذفان أبداً."""
    engine.require(actor, MANAGE_DEFINITION, definition, request=request)
    with transaction.atomic():
        definition = WorkflowDefinition.objects.select_for_update().get(pk=definition.pk)
        if definition.status != DefinitionStatus.DRAFT:
            raise ValidationError(_("Only a draft can be deleted; a published or archived version stays."))
        for link in WorkflowTransitionCondition.objects.filter(definition_id=definition.pk).order_by("pk"):
            delete_part(instance=link, actor=actor, request=request)
        for row in WorkflowTransition.objects.filter(definition=definition).order_by("pk"):
            delete_part(instance=row, actor=actor, request=request)
        for row in WorkflowStep.objects.filter(definition=definition).order_by("pk"):
            delete_part(instance=row, actor=actor, request=request)
        delete_part(instance=definition, actor=actor, request=request)
