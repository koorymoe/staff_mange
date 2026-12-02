"""مسار موافقات المستند المخزني، فوق محرك مسارات العمل.

- المسار يُرسم ويُنشر من صفحة مسارات العمل لنوع الموضوع «المستند المخزني»: من يوافق وبأي ترتيب
  (المعاون الإداري أو العلمي، ثم العميد…). مسار رمزه inventory_<نوع المستند> (مثل inventory_issue) يخص ذلك
  النوع، وإلا فالمسار العام inventory_document، وإلا أي مسار منشور للمستندات.
- ما لم يُنشر مسار: يبقى الاعتماد المباشر كما هو (رمز inventory.approve_document).
- إن وُجد مسار: يرسل المنشئ المسودة فتصير «بانتظار الموافقة» ولا تُعدَّل؛ آخر موافقة تعتمدها وترحّلها،
  والرفض أو الإلغاء يعيدها مسودة."""

from django.core.exceptions import ValidationError
from django.db import transaction

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.workflow.models import (
    DefinitionStatus, InstanceStatus, StepType, TaskStatus, TransitionAction, WorkflowDefinition, WorkflowInstance,
)
from apps.workflow.services.runtime import start_workflow, take_action

from ..models import StockDocument
from ..models.choices import DocumentState
from ..workflow_subject import STOCK_DOCUMENT


def definition_for(document):
    rows = WorkflowDefinition.objects.filter(subject_type=STOCK_DOCUMENT.key, status=DefinitionStatus.ACTIVE)
    for code in (f"inventory_{document.doc_type.lower()}", "inventory_document"):
        found = rows.filter(code=code).first()
        if found:
            return found
    return rows.order_by("code").first()


def run_of(document):
    return (WorkflowInstance.objects.filter(subject_type=STOCK_DOCUMENT.key, subject_id=document.pk)
            .order_by("-started_at", "-pk").first())


def _profile(user):
    return Profile.objects.filter(user_id=getattr(user, "pk", None)).first()


def _start_task(run, profile):
    if run is None or run.status != InstanceStatus.ACTIVE or profile is None:
        return None
    return run.tasks.filter(status=TaskStatus.OPEN, step__step_type=StepType.START, assignee=profile).first()


def refuse_direct_approval(document):
    if document.state == DocumentState.DRAFT and definition_for(document) is not None:
        raise ValidationError("لهذا المستند مسار موافقات: أرسله للموافقة بدل الاعتماد المباشر.", code="has_workflow")


def submit_document(*, document, actor, request=None):
    """يرسل المسودة في مسارها، أو يعيد إرسالها بعد إرجاعها إلى منشئها للتصحيح."""
    profile = _profile(actor)
    with transaction.atomic():
        item = StockDocument.objects.select_for_update().get(pk=document.pk)
        if item.state == DocumentState.DRAFT:
            definition = definition_for(item)
            if definition is None:
                raise ValidationError("لا يوجد مسار موافقات منشور للمستندات المخزنية؛ اعتمده مباشرة.", code="no_workflow")
            if not item.lines.exists():
                raise ValidationError("أضف سطرًا واحدًا على الأقل.")
            item.state = DocumentState.SUBMITTED
            item.save(update_fields=["state", "updated_at"])
            run = start_workflow(definition=definition, subject_id=item.pk, actor=actor, request=request)
            record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                         changes={"state": {"old": "DRAFT", "new": "SUBMITTED"}, "workflow_run": run.pk})
        elif item.state != DocumentState.SUBMITTED:
            raise ValidationError("يُرسل المستند للموافقة وهو مسودة فقط.")
        task = _start_task(run_of(item), profile)
        if task is not None:
            take_action(task=task, action=TransitionAction.SUBMIT, actor=actor, request=request)
        run = run_of(item)
        if run.status == InstanceStatus.ACTIVE and run.tasks.filter(status=TaskStatus.BLOCKED).exists():
            raise ValidationError("لا يوجد من يوافق على هذا المستند الآن (المقعد شاغر أو غير محدد).", code="blocked")
    item.refresh_from_db()
    return item


def apply_outcome(run, actor):
    """يستدعيه المحرك حين ينتهي المسار، داخل معاملته: الإتمام يعتمد ويرحّل، وغيره يعيد المسودة."""
    from .documents import approve_document

    item = StockDocument.objects.select_for_update().filter(pk=run.subject_id).first()
    if item is None or item.state != DocumentState.SUBMITTED:
        return
    if run.status == InstanceStatus.COMPLETED:
        approve_document(document=item, actor=actor, via_workflow=True)
        return
    item.state = DocumentState.DRAFT
    item.save(update_fields=["state", "updated_at"])
    record_event(AuditLog.Action.UPDATE, actor=actor, target=item,
                 changes={"state": {"old": "SUBMITTED", "new": "DRAFT"}, "workflow_run": run.pk,
                          "workflow_status": run.status})


def approval_state(document, request=None):
    """ما تعرضه صفحة المستند: هل له مسار، وأين وصل، وهل ينتظر قارئه أن يعيد إرساله."""
    has_path = document.state == DocumentState.DRAFT and definition_for(document) is not None
    run = run_of(document)
    if run is None:
        return {"has_workflow": has_path, "run": None}
    open_tasks = run.tasks.filter(status__in=[TaskStatus.OPEN, TaskStatus.BLOCKED]).select_related("step")
    return {
        "has_workflow": has_path or document.state == DocumentState.SUBMITTED,
        "run": run.pk,
        "status": run.status,
        "waiting": [{"step": task.step.name_ar or task.step.name_en, "status": task.status} for task in open_tasks],
        "can_resubmit": document.state == DocumentState.SUBMITTED
        and _start_task(run, _profile(getattr(request, "user", None))) is not None,
    }
