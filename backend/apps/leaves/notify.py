"""إشعارات الإجازات (إشعارات نظام، بعد نجاح معاملة القاعدة، ولا تتكرر للحدث نفسه: مفتاح حدث لكل نوع ومهمة).

المستلمون يُحسبون لحظة الإرسال (بعد نجاح المعاملة) من reach — أي من حكم المحرك الفعلي — لا من العضوية أو اسم الدور:
  اعتيادي  → routine_actors فقط.
  تدخّل    → interveners (معالجة بتجاوز superuser حيث يسمح المحرك، أو إعادة إسناد إلى وجهة صالحة).
  تعذّر    → صاحب الطلب (بصفته صاحب الطلب) ومن يملك إلغاء المعاملة؛ ويُسجَّل في التدقيق إن لم يوجد أحد.
صاحب الطلب لا يُشعَر أبداً بصفته معالجاً لطلبه. لا تفاصيل حساسة: النوع الحساس باسم عام، والتواريخ والمدة فقط.
"""

from django.db import transaction
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.workflow.models import TaskStatus

from . import reach
from .models import LeaveRequest, LeaveSettings


def _deliver(user_ids, *, title, body, key, sender):
    ids = sorted({pk for pk in user_ids if pk})
    if not ids:
        return False
    from apps.notifications.services import notify_system

    notify_system(recipients=ids, title=title, body=body, event_key=key, sender=sender)
    return True


def _send(user_ids, *, title, body, key, sender):
    ids = list(user_ids)
    transaction.on_commit(lambda: _deliver(ids, title=title, body=body, key=key, sender=sender))


def _summary(row, *, private=True):
    """private: لمن قد لا يملك الاطلاع على التفاصيل الحساسة — النوع الحساس يُذكر باسم عام."""
    from .privacy import type_label

    name = type_label(row.leave_type) if private else row.leave_type.name_ar
    return f"{name}: {row.start_date} → {row.end_date} ({row.amount})"


def _without_owner(users, row):
    return [user.pk for user in users if user.pk != row.requester.user_id]


def dispatch(row, instance, *, reminder=False):
    """يرسل لكل مهمة قرار حيّة ما يناسب حالتها. يُستدعى بعد نجاح المعاملة (من on_commit أو من التذكير)."""
    row = LeaveRequest.objects.select_related("leave_type", "requester__user").get(pk=row.pk)
    instance.refresh_from_db()
    ctx = reach._Context()
    body = f"{row.requester.name}\n{_summary(row)}"
    sender = row.requester.user
    prefix = "remind:" if reminder else ""
    for task in reach.decision_tasks(instance):
        found = reach.reach_of(task, instance, ctx)
        if found.state == reach.ROUTINE:
            _deliver(_without_owner(found.routine, row), sender=sender, body=body,
                     title="تذكير: طلب إجازة متأخر عندك" if reminder else "طلب إجازة بانتظار قرارك",
                     key=f"leaves:{row.pk}:{prefix}task:{task.pk}")
        elif found.state == reach.INTERVENTION:
            _deliver(_without_owner(found.interveners, row), sender=sender, body=body,
                     title="طلب إجازة يحتاج تدخّلك: لا مخوّل بقراره في مساره",
                     key=f"leaves:{row.pk}:{prefix}intervene:{task.pk}")
        elif found.state == reach.NO_ACTOR:
            _deliver([row.requester.user_id], sender=sender, body=_summary(row, private=False),
                     title="طلبك مقبول، لكن لا يوجد حالياً من يستطيع معالجته؛ راجع مسؤول الإجازات",
                     key=f"leaves:{row.pk}:{prefix}unhandled:{task.pk}")
            _deliver(_without_owner(found.cancellers, row), sender=sender, body=body,
                     title="طلب إجازة لا يوجد من يعالجه (يمكنك إلغاء المعاملة)",
                     key=f"leaves:{row.pk}:{prefix}unhandled-cancel:{task.pk}")


def reached_approver(row, instance):
    transaction.on_commit(lambda: dispatch(row, instance))


def record_routing(row, instance, actor, request=None):
    """تدقيق حالات التوجيه غير الاعتيادية عند التقديم (داخل المعاملة). لا يغيّر حالة مهمة أو طلب."""
    ctx = reach._Context()
    for task in reach.decision_tasks(instance):
        found = reach.reach_of(task, instance, ctx)
        if found.state in (reach.INTERVENTION, reach.NO_ACTOR):
            record_event(AuditLog.Action.UPDATE, actor=actor, target=row, request=request, changes={
                "event": "leave_task_unhandled", "task": task.pk, "unit": task.assigned_unit_id, "state": found.state,
                "interveners": len(found.interveners), "cancellers": len(found.cancellers),
                "no_followup_recipient": not (found.interveners or found.cancellers)})


def decided(row, actor):
    label = LeaveRequest.Status(row.status).label
    _send([row.requester.user_id], title=f"طلب الإجازة: {label}", body=_summary(row, private=False),
          key=f"leaves:{row.pk}:decided:{row.status}", sender=actor if getattr(actor, "pk", None) else row.requester.user)


def remind(today=None):
    """تذكير بطلبات تأخرت أكثر من المدة المضبوطة (إعداد تشغيلي؛ فارغ = لا تذكير). مرة واحدة لكل مهمة ونوع."""
    from apps.workflow.models import WorkflowInstance, WorkflowTask

    from .workflow_subject import LEAVE

    days = LeaveSettings.current().remind_after_days
    if not days:
        return 0
    late = WorkflowTask.objects.filter(status__in=[TaskStatus.OPEN, TaskStatus.BLOCKED], instance__subject_type=LEAVE.key,
                                       opened_at__lte=timezone.now() - timezone.timedelta(days=days)).values("instance_id")
    sent = 0
    for instance in WorkflowInstance.objects.filter(pk__in=late):
        row = LeaveRequest.objects.filter(pk=instance.subject_id).first()
        if row is not None:
            dispatch(row, instance, reminder=True)
            sent += 1
    return sent
