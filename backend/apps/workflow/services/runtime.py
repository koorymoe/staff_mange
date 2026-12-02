import datetime

from django.core.exceptions import ValidationError
from django.db import IntegrityError, connection, transaction
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.organisation.models import OrganisationUnit, Position
from apps.organisation.services import seat_holders

from .. import seats
from ..codes import ACT, CANCEL_INSTANCE, REASSIGN_TASK, START
from ..models import (
    AssignmentStrategy,
    DefinitionStatus,
    EventType,
    InstanceStatus,
    StepType,
    TaskStatus,
    TransitionAction,
    WithdrawPolicy,
    WorkflowDefinition,
    WorkflowEvent,
    WorkflowInstance,
    WorkflowStep,
    WorkflowTask,
    WorkflowTransition,
)
from ..subjects import ONE_ACTIVE_RUN, check_subject_id, find_subject, get_subject
from ._refusal import Refusal, atomic_deciding, refuse, require


MAX_COMMENT = 2000
FINAL_STATUS = {TransitionAction.REJECT: InstanceStatus.REJECTED, TransitionAction.CANCEL: InstanceStatus.CANCELLED}
RUN_LOCK_NAMESPACE = 22870

NOT_SEAT_HOLDER = "NOT_SEAT_HOLDER"
NOT_ASSIGNEE = "NOT_ASSIGNEE"
OWN_RUN = "OWN_RUN"
NOT_STARTER = "NOT_STARTER"
EXCLUDED_PROFILE = "EXCLUDED_PROFILE"


def _profile_id(user):
    return Profile.objects.filter(user_id=user.pk).values_list("pk", flat=True).first()


def _share_lock(table, ids):
    ids = sorted(pk for pk in ids if pk is not None)
    if ids:
        with connection.cursor() as cursor:
            cursor.execute(f'SELECT 1 FROM "{table}" WHERE id = ANY(%s) ORDER BY id FOR SHARE', [ids])


def _lock_run_key(definition, subject_id):
    with connection.cursor() as cursor:
        cursor.execute(
            "SELECT pg_advisory_xact_lock(%s, hashtext(%s))",
            [RUN_LOCK_NAMESPACE, f"{definition.subject_type}|{subject_id}"],
        )


def _event(instance, event_type, **fields):
    return WorkflowEvent.objects.create(instance=instance, event_type=event_type, **fields)


def _subject_object(instance):
    subject = find_subject(instance.subject_type)
    if subject is None:
        return None
    return subject.model_class().objects.filter(pk=instance.subject_id).first()


def _initiator_profile_id(instance):
    return _profile_id(instance.started_by)


def _open_task(instance, step, *, actor, now, subject_object, initiator_profile_id=None):
    subject = find_subject(instance.subject_type)
    seat = seats.seat_for(
        step, subject=subject, subject_object=subject_object, initiator_profile_id=initiator_profile_id, at_runtime=True,
    )
    task = WorkflowTask.objects.create(
        instance=instance, definition_id=instance.definition_id, step=step,
        status=TaskStatus.BLOCKED if seat.problem else TaskStatus.OPEN, blocked_reason=seat.problem or "",
        assignment_strategy=seat.strategy, assigned_unit=seat.unit, assigned_position=seat.position,
        assignee_id=seat.assignee_id,
        assigned_unit_name=seat.unit.name_en if seat.unit else "",
        assigned_position_name=seat.position.name_en if seat.position else "",
        opened_at=now, due_at=now + datetime.timedelta(days=step.due_days) if step.due_days is not None else None,
    )
    _event(instance, EventType.TASK_BLOCKED if seat.problem else EventType.TASK_OPENED, task=task, to_step=step, actor=actor)
    return task


def _task_summary(task):
    summary = {"task": task.pk, "step": task.step.code, "status": task.status}
    if task.blocked_reason:
        summary["blocked_reason"] = task.blocked_reason
    return summary


def start_workflow(*, definition, subject_id, actor, request=None):
    check_subject_id(subject_id)
    with atomic_deciding(actor, request):
        _share_lock(WorkflowDefinition._meta.db_table, [definition.pk])
        definition = WorkflowDefinition.objects.filter(pk=definition.pk).first()
        if definition is None or definition.status != DefinitionStatus.ACTIVE:
            raise ValidationError(_("Only the active version of a workflow can be started."))
        subject = get_subject(definition.subject_type)
        _lock_run_key(definition, subject_id)
        subject_object, unusable = subject.find(subject_id, lock=True)
        now = timezone.now()
        instance = WorkflowInstance(
            definition=definition, workflow_code=definition.code, subject_type=definition.subject_type,
            subject_id=subject_id, subject_owner_id=subject.owner_profile_id(subject_object) if subject_object else None,
            started_by=actor, started_at=now,
        )
        require(actor, START, instance)
        if unusable:
            raise ValidationError(unusable)

        running = WorkflowInstance.objects.filter(subject_type=definition.subject_type, subject_id=subject_id, status=InstanceStatus.ACTIVE)
        if subject.duplicate_policy != ONE_ACTIVE_RUN:
            running = running.filter(workflow_code=definition.code)
        if running.exists():
            raise ValidationError(_("This workflow is already running on this subject."), code="already_running")
        try:
            with transaction.atomic():
                instance.save()
        except IntegrityError:
            if running.exists():
                raise ValidationError(_("This workflow is already running on this subject."), code="already_running") from None
            raise

        _event(instance, EventType.STARTED, actor=actor)
        start = WorkflowStep.objects.get(definition=definition, step_type=StepType.START)
        task = _open_task(instance, start, actor=actor, now=now, subject_object=subject_object,
                          initiator_profile_id=_profile_id(actor))
        record_event(
            AuditLog.Action.CREATE, actor=actor, target=instance, request=request,
            changes={"workflow": definition.code, "version": definition.version, "subject_type": definition.subject_type,
                     "subject_id": subject_id, "opened": [_task_summary(task)]},
        )
        return instance


def _require_seat(actor, task, instance):
    profile_id = _profile_id(actor)
    _refuse_own_run(actor, profile_id, task, instance)
    if task.assigned_position_id is not None:
        holders = set()
        if task.assigned_position is not None and task.assigned_unit is not None:
            holders = {assignment.profile_id for assignment in seat_holders(task.assigned_position, task.assigned_unit)}
        if profile_id is None or profile_id not in holders:
            refuse(ACT, NOT_SEAT_HOLDER, task)
    if task.assignee_id is not None and task.assignee_id != profile_id:
        refuse(ACT, NOT_ASSIGNEE, task)


def _refuse_own_run(actor, profile_id, task, instance):
    """يُفحص عند التنفيذ لا عند التقديم: من صار شاغل المقعد بعد وصول المهمة يُرفض أيضاً، أصيلاً كان أو وكيلاً."""
    subject = find_subject(instance.subject_type)
    if subject is None:
        return
    if task.assignee_id is not None and task.assignee_id == profile_id:
        return
    if subject.separate_requester:
        owner = profile_id is not None and profile_id == instance.subject_owner_id
        if instance.started_by_id == actor.pk or owner:
            refuse(ACT, OWN_RUN, task)
    if subject.has_exclusions and profile_id is not None:
        # مثل مستفيد كتاب الشكر: لا يعتمد كتاباً هو فيه، ولو كان شاغل المقعد.
        target = subject.model_class().objects.filter(pk=instance.subject_id).first()
        if target is not None and profile_id in set(subject.excluded_profile_ids(target)):
            refuse(ACT, EXCLUDED_PROFILE, task)


def _subject_finished(instance, actor):
    subject = find_subject(instance.subject_type)
    if subject is not None and subject.notifies_finish:
        subject.on_finished(instance, actor)


def _finish(instance, final_step, action, *, actor, now):
    cancelled = []
    live_tasks = WorkflowTask.objects.select_for_update().filter(
        instance=instance, status__in=[TaskStatus.OPEN, TaskStatus.BLOCKED],
    ).order_by("pk")
    for live in live_tasks:
        live.status, live.closed_at, live.closed_by = TaskStatus.CANCELLED, now, actor
        live.save(update_fields=["status", "closed_at", "closed_by", "updated_at"])
        _event(instance, EventType.TASK_CANCELLED, task=live, from_step_id=live.step_id, actor=actor)
        cancelled.append(live.pk)
    instance.status = FINAL_STATUS.get(action, InstanceStatus.COMPLETED)
    instance.finished_at, instance.final_step = now, final_step
    instance.save(update_fields=["status", "finished_at", "final_step", "updated_at"])
    _event(instance, EventType.FINISHED, to_step=final_step, actor=actor)
    _subject_finished(instance, actor)
    return cancelled


def take_action(*, task, action, actor, comment="", request=None):
    if not isinstance(comment, str):
        raise ValidationError(_("A comment is text."))
    comment = comment.strip()
    if len(comment) > MAX_COMMENT:
        raise ValidationError(_("A comment is at most %(max)d characters.") % {"max": MAX_COMMENT})
    with atomic_deciding(actor, request):
        instance_id = WorkflowTask.objects.filter(pk=task.pk).values_list("instance_id", flat=True).first()
        if instance_id is None:
            raise ValidationError(_("This task does not exist."))
        instance = WorkflowInstance.objects.select_for_update().get(pk=instance_id)
        task = WorkflowTask.objects.select_for_update(of=("self",)).select_related("step").get(pk=task.pk)

        require(actor, ACT, task)
        _share_lock(Position._meta.db_table, [task.assigned_position_id])
        _share_lock(OrganisationUnit._meta.db_table, [task.assigned_unit_id])
        task.assigned_position = Position.objects.filter(pk=task.assigned_position_id).first()
        task.assigned_unit = OrganisationUnit.objects.filter(pk=task.assigned_unit_id).first()
        _require_seat(actor, task, instance)

        if not instance.is_active:
            raise ValidationError(_("This workflow has already finished."), code="finished")
        if task.status == TaskStatus.BLOCKED:
            raise ValidationError(seats.MESSAGES.get(task.blocked_reason, _("This task is blocked.")), code="blocked")
        if task.status != TaskStatus.OPEN:
            raise ValidationError(_("This task is already closed."), code="closed")
        transition = WorkflowTransition.objects.select_related("to_step").filter(from_step_id=task.step_id, action=action).first()
        if transition is None:
            raise ValidationError(_("This action is not available at this step."), code="no_transition")
        problem = seats.seat_problem(task.assigned_unit_id, task.assigned_position_id)
        if problem is not None:
            raise ValidationError(seats.MESSAGES[problem], code=problem)
        condition_ids = list(transition.conditions.values_list("condition_id", flat=True))
        if condition_ids:
            held = engine.evaluate_conditions(actor, ACT, task, condition_ids, lock=True)
            if not held:
                raise Refusal(held, task)
        if transition.requires_comment and not comment:
            raise ValidationError(_("This action needs a comment."), code="comment_required")

        now = timezone.now()
        task.status, task.closed_at, task.closed_by = TaskStatus.DONE, now, actor
        task.save(update_fields=["status", "closed_at", "closed_by", "updated_at"])
        target = transition.to_step
        _event(instance, EventType.ACTION_TAKEN, task=task, action=action, transition=transition,
               from_step_id=task.step_id, to_step=target, actor=actor, comment=comment)
        old_status = instance.status
        changes = {"workflow_action": action, "task": task.pk, "from_step": task.step.code, "to_step": target.code}
        if target.step_type == StepType.END:
            cancelled = _finish(instance, target, action, actor=actor, now=now)
            changes["status"] = {"old": old_status, "new": instance.status}
            if cancelled:
                changes["cancelled_tasks"] = cancelled
        else:
            opened = _open_task(instance, target, actor=actor, now=now, subject_object=_subject_object(instance),
                                initiator_profile_id=_initiator_profile_id(instance))
            changes["opened"] = [_task_summary(opened)]
        record_event(AuditLog.Action.UPDATE, actor=actor, target=instance, request=request, changes=changes)
        return instance


RETRY_OPENED, RETRY_STILL_BLOCKED = "OPENED", "STILL_BLOCKED"


def _snapshot_problem(task):
    from_subject = (AssignmentStrategy.SUBJECT_UNIT_HEAD, AssignmentStrategy.SUBJECT_POSITION, AssignmentStrategy.SUBJECT_UNIT_KIND)
    if task.assignment_strategy in ("UNIT", "SUBJECT_UNIT", *from_subject) and task.assigned_unit_id is None:
        return task.blocked_reason or seats.SUBJECT_HAS_NO_UNIT
    if task.assignment_strategy in from_subject and task.assigned_position_id is None:
        # مقعد المهمة لا يتغير بعد فتحها: رئيس لم يوجد عند الفتح لا يُضاف بإعادة المحاولة؛ الحل نقل المهمة صراحةً.
        return task.blocked_reason
    if task.assignment_strategy == "POSITION" and task.assigned_unit_id is None:
        return seats.NO_SEAT_UNIT
    if task.assignment_strategy == "NONE" and task.blocked_reason == seats.NO_INITIATOR_PROFILE:
        return seats.NO_INITIATOR_PROFILE
    return seats.seat_problem(task.assigned_unit_id, task.assigned_position_id)


def retry_task(*, task, actor, request=None):
    with atomic_deciding(actor, request):
        instance_id = WorkflowTask.objects.filter(pk=task.pk).values_list("instance_id", flat=True).first()
        if instance_id is None:
            raise ValidationError(_("This task does not exist."))
        instance = WorkflowInstance.objects.select_for_update().get(pk=instance_id)
        task = WorkflowTask.objects.select_for_update(of=("self",)).select_related("step").get(pk=task.pk)

        require(actor, ACT, task)
        _share_lock(Position._meta.db_table, [task.assigned_position_id])
        _share_lock(OrganisationUnit._meta.db_table, [task.assigned_unit_id])
        task.assigned_position = Position.objects.filter(pk=task.assigned_position_id).first()
        task.assigned_unit = OrganisationUnit.objects.filter(pk=task.assigned_unit_id).first()
        _require_seat(actor, task, instance)

        if not instance.is_active:
            raise ValidationError(_("This workflow has already finished."), code="finished")
        if task.status != TaskStatus.BLOCKED:
            raise ValidationError(_("Only a blocked task can be tried again."), code="not_blocked")

        old_reason = task.blocked_reason
        problem = _snapshot_problem(task)
        if problem is None:
            task.status, task.blocked_reason = TaskStatus.OPEN, ""
            outcome, event_type = RETRY_OPENED, EventType.TASK_OPENED
        else:
            task.blocked_reason = problem
            outcome, event_type = RETRY_STILL_BLOCKED, EventType.TASK_BLOCKED
        task.save(update_fields=["status", "blocked_reason", "updated_at"])
        _event(instance, event_type, task=task, to_step=task.step, actor=actor)
        changes = {"workflow_retry": {"task": task.pk, "step": task.step.code, "outcome": outcome,
                                      "blocked_reason": {"old": old_reason, "new": task.blocked_reason}}}
        record_event(AuditLog.Action.UPDATE, actor=actor, target=instance, request=request, changes=changes)
        return task, outcome


MAX_REASON = 500


def _reason(reason):
    if not isinstance(reason, str) or not reason.strip():
        raise ValidationError(_("A reason is required."), code="reason_required")
    reason = reason.strip()
    if len(reason) > MAX_REASON:
        raise ValidationError(_("A reason is at most %(max)d characters.") % {"max": MAX_REASON})
    return reason


def _seat_record(task):
    return {"strategy": task.assignment_strategy, "unit": task.assigned_unit_id, "position": task.assigned_position_id,
            "assignee": task.assignee_id, "unit_name": task.assigned_unit_name, "position_name": task.assigned_position_name}


def reassign_task(*, task, actor, reason, unit=None, position=None, request=None):
    reason = _reason(reason)
    if unit is None and position is None:
        raise ValidationError(_("Name the unit or the position the task moves to."), code="no_seat")
    with atomic_deciding(actor, request):
        instance_id = WorkflowTask.objects.filter(pk=task.pk).values_list("instance_id", flat=True).first()
        if instance_id is None:
            raise ValidationError(_("This task does not exist."))
        instance = WorkflowInstance.objects.select_for_update().get(pk=instance_id)
        task = WorkflowTask.objects.select_for_update(of=("self",)).select_related("step").get(pk=task.pk)

        new_position = Position.objects.filter(pk=position.pk).first() if position is not None else None
        if position is not None and new_position is None:
            raise ValidationError(_("This position does not exist."))
        unit_id = unit.pk if unit is not None else None
        if new_position is not None and new_position.unit_id is not None:
            if unit_id is not None and unit_id != new_position.unit_id:
                raise ValidationError(_("The position sits in another unit."), code=seats.POSITION_MOVED)
            unit_id = new_position.unit_id
        if unit_id is None:
            raise ValidationError(seats.MESSAGES[seats.NO_SEAT_UNIT], code=seats.NO_SEAT_UNIT)
        new_unit = OrganisationUnit.objects.filter(pk=unit_id).first()
        if new_unit is None:
            raise ValidationError(_("This unit does not exist."))
        strategy = "POSITION" if new_position is not None else "UNIT"
        now = timezone.now()
        moved = WorkflowTask(
            instance=instance, definition_id=instance.definition_id, step=task.step, status=TaskStatus.OPEN,
            assignment_strategy=strategy, assigned_unit=new_unit, assigned_position=new_position,
            assigned_unit_name=new_unit.name_en, assigned_position_name=new_position.name_en if new_position else "",
            opened_at=now, due_at=task.due_at,
        )

        decision = engine.authorize_transition(actor, REASSIGN_TASK, task, moved, lock=True)
        if not decision:
            raise Refusal(decision, task)

        _share_lock(Position._meta.db_table, [moved.assigned_position_id])
        _share_lock(OrganisationUnit._meta.db_table, [moved.assigned_unit_id])
        if not instance.is_active:
            raise ValidationError(_("This workflow has already finished."), code="finished")
        if task.status not in (TaskStatus.OPEN, TaskStatus.BLOCKED):
            raise ValidationError(_("Only a live task can be reassigned."), code="not_live")
        current = (task.assigned_unit_id, task.assigned_position_id, task.assignee_id)
        if current == (moved.assigned_unit_id, moved.assigned_position_id, None):
            raise ValidationError(_("The task is already at this seat."), code="same_seat")
        problem = seats.seat_problem(moved.assigned_unit_id, moved.assigned_position_id)
        if problem is not None:
            raise ValidationError(seats.MESSAGES[problem], code=problem)

        task.status, task.closed_at, task.closed_by = TaskStatus.CANCELLED, now, actor
        task.save(update_fields=["status", "closed_at", "closed_by", "updated_at"])
        moved.save()
        _event(instance, EventType.TASK_REASSIGNED, task=moved, previous_task=task, to_step=task.step, actor=actor,
               comment=reason)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=instance, request=request, changes={
            "workflow_reassign": {"from_task": task.pk, "to_task": moved.pk, "step": task.step.code,
                                  "old_seat": _seat_record(task), "new_seat": _seat_record(moved), "reason": reason},
        })
        return moved


def cancel_instance(*, instance, actor, reason, request=None):
    reason = _reason(reason)
    with atomic_deciding(actor, request):
        instance = WorkflowInstance.objects.select_for_update().filter(pk=instance.pk).first()
        if instance is None:
            raise ValidationError(_("This workflow does not exist."))
        require(actor, CANCEL_INSTANCE, instance)
        if not instance.is_active:
            raise ValidationError(_("This workflow has already finished."), code="finished")
        now = timezone.now()
        cancelled = []
        live_tasks = WorkflowTask.objects.select_for_update().filter(
            instance=instance, status__in=[TaskStatus.OPEN, TaskStatus.BLOCKED],
        ).order_by("pk")
        for live in live_tasks:
            live.status, live.closed_at, live.closed_by = TaskStatus.CANCELLED, now, actor
            live.save(update_fields=["status", "closed_at", "closed_by", "updated_at"])
            _event(instance, EventType.TASK_CANCELLED, task=live, from_step_id=live.step_id, actor=actor, comment=reason)
            cancelled.append(live.pk)
        instance.status, instance.finished_at = InstanceStatus.CANCELLED, now
        instance.cancelled_by, instance.cancel_reason = actor, reason
        instance.save(update_fields=["status", "finished_at", "cancelled_by", "cancel_reason", "updated_at"])
        _event(instance, EventType.FINISHED, actor=actor, comment=reason)
        _subject_finished(instance, actor)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=instance, request=request, changes={
            "status": {"old": InstanceStatus.ACTIVE, "new": InstanceStatus.CANCELLED},
            "workflow_cancel": {"reason": reason, "cancelled_tasks": cancelled},
        })
        return instance


WITHDRAWN_BY_REQUESTER = "سحبه مقدّم الطلب"


def work_started(instance, actor):
    """هل عمل على المعاملة أحدٌ غير صاحبها بعد آخر تقديم منه (إجراء، نقل، إعادة محاولة)؟ قاعدة السحب الوحيدة."""
    events = list(instance.events.order_by("created_at", "pk").values("action", "actor_id"))
    last_submit = max((index for index, event in enumerate(events)
                       if event["action"] == TransitionAction.SUBMIT and event["actor_id"] == actor.pk), default=None)
    after = events[last_submit + 1:] if last_submit is not None else events
    return any(event["actor_id"] != actor.pk for event in after)


def withdraw_blocker(instance, actor):
    """سبب منع السحب حسب سياسة المسار، أو None. قاعدة واحدة للخادم وللواجهة."""
    policy = instance.definition.withdraw_policy
    if policy == WithdrawPolicy.NEVER:
        return "not_allowed"
    if policy == WithdrawPolicy.BEFORE_WORK and work_started(instance, actor):
        return "in_progress"
    return None


def can_withdraw(instance, actor):
    """ما يقبله withdraw_instance الآن (للواجهة فقط؛ القرار يبقى فيها، تحت القفل)."""
    return bool(instance is not None and actor is not None and getattr(actor, "is_active", False) and instance.is_active
                and instance.started_by_id == actor.pk and withdraw_blocker(instance, actor) is None)


def withdraw_instance(*, instance, actor, reason="", request=None):
    """سحب المعاملة بيد من بدأها، ما دام لم يعمل عليها أحد غيره بعد آخر تقديم منه.

    لا تحتاج رمزاً إدارياً: صاحب المعاملة وحده، بحسابه هو، فيُسجَّل هو في cancelled_by وفي الأحداث.
    «عمل عليها غيره» = أي حدث بعد آخر SUBMIT منه بفاعلٍ غيره (إجراء، نقل، إعادة محاولة). القفل على المعاملة هو
    نفسه الذي تأخذه take_action، فلا ينجح السحب والإجراء المتزامنان معاً.
    """
    if not isinstance(reason, str):
        raise ValidationError(_("A reason is text."))
    reason = reason.strip() or WITHDRAWN_BY_REQUESTER
    if len(reason) > MAX_REASON:
        raise ValidationError(_("A reason is at most %(max)d characters.") % {"max": MAX_REASON})
    with atomic_deciding(actor, request):
        instance = WorkflowInstance.objects.select_for_update().filter(pk=instance.pk).first()
        if instance is None:
            raise ValidationError(_("This workflow does not exist."))
        if actor is None or not getattr(actor, "is_active", False) or instance.started_by_id != actor.pk:
            # يُسجَّل الرفض (AUTHZ_DECISION) بعد تراجع المعاملة، كبقية رفض المحرك. السحب إلغاءٌ بيد صاحبها.
            refuse(CANCEL_INSTANCE, NOT_STARTER, instance)
        if not instance.is_active:
            raise ValidationError(_("This workflow has already finished."), code="finished")
        blocker = withdraw_blocker(instance, actor)
        if blocker == "not_allowed":
            raise ValidationError(_("This workflow does not allow withdrawing."), code="not_allowed")
        if blocker == "in_progress":
            raise ValidationError(_("Work on this request has started; it can no longer be withdrawn."), code="in_progress")
        now = timezone.now()
        cancelled = []
        live_tasks = WorkflowTask.objects.select_for_update().filter(
            instance=instance, status__in=[TaskStatus.OPEN, TaskStatus.BLOCKED],
        ).order_by("pk")
        for live in live_tasks:
            live.status, live.closed_at, live.closed_by = TaskStatus.CANCELLED, now, actor
            live.save(update_fields=["status", "closed_at", "closed_by", "updated_at"])
            _event(instance, EventType.TASK_CANCELLED, task=live, from_step_id=live.step_id, actor=actor, comment=reason)
            cancelled.append(live.pk)
        instance.status, instance.finished_at = InstanceStatus.CANCELLED, now
        instance.cancelled_by, instance.cancel_reason = actor, reason
        instance.save(update_fields=["status", "finished_at", "cancelled_by", "cancel_reason", "updated_at"])
        _event(instance, EventType.FINISHED, actor=actor, comment=reason)
        _subject_finished(instance, actor)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=instance, request=request, changes={
            "status": {"old": InstanceStatus.ACTIVE, "new": InstanceStatus.CANCELLED},
            "workflow_withdraw": {"reason": reason, "cancelled_tasks": cancelled},
        })
        return instance
