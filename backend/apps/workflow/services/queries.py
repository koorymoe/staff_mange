from functools import reduce
from operator import or_

from django.core.exceptions import PermissionDenied
from django.db.models import Q

from apps.profile.models import Profile
from apps.authorization import engine
from apps.organisation.services import effective_assignments

from ..codes import ACT, START, VIEW
from ..subjects import excluding_subjects, find_subject, separated_subject_keys
from ..models import (
    AssignmentStrategy,
    DefinitionStatus,
    EventType,
    InstanceStatus,
    TaskStatus,
    WorkflowDefinition,
    WorkflowEvent,
    WorkflowInstance,
    WorkflowTask,
    WorkflowTransition,
)


def _profile(user):
    if user is None or not getattr(user, "is_authenticated", False) or user.pk is None:
        return None
    return Profile.objects.filter(user_id=user.pk).first()


def actionable_tasks(user):
    base = WorkflowTask.objects.filter(status=TaskStatus.OPEN, instance__status=InstanceStatus.ACTIVE)
    profile = _profile(user)
    reach = Q(assignment_strategy__in=[AssignmentStrategy.UNIT, AssignmentStrategy.SUBJECT_UNIT]) | Q(
        assignment_strategy=AssignmentStrategy.NONE, assignee__isnull=True,
    )
    own = []
    if profile is not None:
        seats = {(held.position_id, held.organisation_unit_id) for held in effective_assignments(profile)}
        if seats:
            reach |= reduce(or_, (Q(assigned_position_id=position, assigned_unit_id=unit) for position, unit in seats))
        own = [task.pk for task in base.filter(assignee_id=profile.pk) if engine.authorize(user, ACT, task)]
    covered = engine.scope_queryset(user, ACT, base).filter(reach).values("pk")
    result = base.filter(Q(pk__in=covered) | Q(pk__in=own))
    separated = separated_subject_keys()
    if separated:
        # لا تظهر لصاحب المعاملة مهامُّها التي سيرفضها المحرك (OWN_RUN)؛ مهمة البداية المسندة إليه تبقى.
        mine = Q(instance__started_by_id=getattr(user, "pk", None))
        if profile is not None:
            mine |= Q(instance__subject_owner_id=profile.pk)
        result = result.exclude(Q(instance__subject_type__in=separated) & mine & ~Q(pk__in=own))
    if profile is not None:
        # ولا تظهر مهامّ موضوعٍ هو مستبعَد منه (مثل مستفيد كتاب شكر)؛ المحرك يرفضها على أي حال (EXCLUDED_PROFILE).
        for subject in excluding_subjects():
            result = result.exclude(Q(instance__subject_type=subject.key)
                                    & Q(instance__subject_id__in=subject.excluded_subject_ids(profile.pk)) & ~Q(pk__in=own))
    return result.select_related(
        "instance__definition", "step", "assigned_unit", "assigned_position",
    )


def visible_instances(user, *, active_only=False):
    instances = WorkflowInstance.objects.all()
    if active_only:
        instances = instances.filter(status=InstanceStatus.ACTIVE)
    viewed = engine.scope_queryset(user, VIEW, instances).values("pk")
    acting = actionable_tasks(user).values("instance_id")
    seen = Q(pk__in=viewed) | Q(pk__in=acting)
    if getattr(user, "pk", None) is not None and getattr(user, "is_active", False):
        # من نفّذ إجراءً يبقى يرى المعاملة، إن سمح مسارها بذلك (رؤية فقط؛ التنفيذ يبقى للمقعد).
        handled = WorkflowEvent.objects.filter(
            actor_id=user.pk, event_type=EventType.ACTION_TAKEN, instance__definition__past_handlers_see=True,
        ).values("instance_id")
        seen |= Q(pk__in=handled)
    return instances.filter(seen).select_related("definition")


def _require_visible(user, instance):
    if not visible_instances(user).filter(pk=instance.pk).exists():
        raise PermissionDenied(engine.DENIED_MESSAGE)


def instance_history(user, instance):
    _require_visible(user, instance)
    return instance.events.select_related("task", "from_step", "to_step", "actor").order_by("created_at", "pk")


def instance_state(user, instance):
    _require_visible(user, instance)
    instance = WorkflowInstance.objects.get(pk=instance.pk)
    live = instance.tasks.filter(status__in=[TaskStatus.OPEN, TaskStatus.BLOCKED]).select_related("step")
    return {"status": instance.status, "finished_at": instance.finished_at, "final_step": instance.final_step, "live_tasks": list(live)}


def startable_definitions(user, subject_type=None):
    if START not in engine.held_codes(user):
        return WorkflowDefinition.objects.none()
    definitions = WorkflowDefinition.objects.filter(status=DefinitionStatus.ACTIVE)
    if subject_type is not None:
        definitions = definitions.filter(subject_type=subject_type)
    return definitions


def visible_tasks(user):
    return WorkflowTask.objects.filter(instance__in=visible_instances(user).values("pk")).select_related(
        "instance__definition", "step", "assigned_unit", "assigned_position",
    )


def available_actions(user, task):
    if not actionable_tasks(user).filter(pk=task.pk).exists():
        return []
    return list(
        WorkflowTransition.objects.filter(from_step_id=task.step_id).select_related("to_step").order_by("action", "pk")
    )


def describe_tasks(tasks):
    """ملخص موضوع كل مهمة، دفعة واحدة لكل نوع موضوع. للمهام التي يحق للمستخدم تنفيذها فقط (الصندوق)."""
    wanted = {}
    for task in tasks:
        wanted.setdefault(task.instance.subject_type, set()).add(task.instance.subject_id)
    rows = {}
    for key, ids in wanted.items():
        subject = find_subject(key)
        if subject is None:
            continue
        found = subject.model_class().objects.filter(pk__in=ids)
        if subject.describe_related:
            found = found.select_related(*subject.describe_related)
        for row in found:
            rows[(key, row.pk)] = subject.describe(row)
    return {task.pk: rows.get((task.instance.subject_type, task.instance.subject_id), {}) for task in tasks}


def subject_summary(user, instance):
    _require_visible(user, instance)
    subject = find_subject(instance.subject_type)
    if subject is None:
        return {}
    row = subject.model_class().objects.filter(pk=instance.subject_id).first()
    return subject.describe(row) if row is not None else {}
