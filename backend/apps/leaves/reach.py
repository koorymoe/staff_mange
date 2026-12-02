"""من يستطيع فعلاً أن يتصرّف في مهمة طلب إجازة — للقراءة فقط، ولا يغيّر حالة مهمة أو طلب.

الحكم النهائي للمحرك دائماً (engine.authorize / authorize_transition)، ثم شروط التنفيذ نفسها التي يفرضها
workflow.services.runtime قبل أي إجراء: شاغل المقعد، المسند إليه، ورفض صاحب المعاملة. هذه الوحدة تجمع
مرشّحين من مصادر المنح التي يقرأها المحرك (engine._grants: إسناد الدور المباشر، والدور الذي يمنحه منصب أو نوع
منصب) ثم تعرض كل مرشّح على المحرك. مصدر منح لا تعرفه هنا ⇒ إشعار ناقص، لا إشعار لغير مخوّل.

ثلاث مجموعات منفصلة:
  routine_actors — يعالجون المهمة بمنح فعلي (ALLOWED_GRANT). superuser لا يدخلها لمجرد أنه superuser.
  interveners    — يتدخّلون فعلاً: معالجة مهمة الوحدة بتجاوز superuser (حيث يسمح المحرك)، أو إعادة إسناد إلى وجهة
                   صالحة فيها مخوّل اعتيادي واحد على الأقل.
  cancellers     — يملكون إلغاء المعاملة. الإلغاء وحده لا يرفع الحالة إلى needs_intervention؛ يُبلَّغون عند no_actor.
routing_state: routine | needs_intervention | no_actor | blocked | None (لا مهمة قرار مفتوحة).
"""

from dataclasses import dataclass, field

from django.contrib.auth import get_user_model
from django.db.models import Q
from django.utils import timezone

from apps.profile.models import Profile
from apps.authorization import engine
from apps.authorization.engine import Reason
from apps.authorization.models import PositionRole, RoleAssignment, RolePermission
from apps.organisation.models import OrganisationUnit, PositionAssignment
from apps.organisation.services import in_period, seat_holders
from apps.workflow import seats
from apps.workflow.codes import ACT, CANCEL_INSTANCE, REASSIGN_TASK
from apps.workflow.models import AssignmentStrategy, InstanceStatus, StepType, TaskStatus, WorkflowTask

ROUTINE, INTERVENTION, NO_ACTOR, BLOCKED = "routine", "needs_intervention", "no_actor", "blocked"
MAX_DESTINATIONS = 500  # سقف فحص الوجهات لكل متدخّل؛ تجاوزه نادر ويُعامَل كعدم وجود وجهة (اتجاه آمن)


@dataclass
class Reach:
    task: object
    state: str
    routine: list = field(default_factory=list)
    interveners: list = field(default_factory=list)
    cancellers: list = field(default_factory=list)


def candidates(code):
    """مستخدمون فعّالون قد يملكون code بمنح، إضافة إلى superuser الفعّالين. مجموعة أوسع من اللازم؛ المحرك يحكم بعدها."""
    today = timezone.localdate()
    roles = RolePermission.objects.filter(is_active=True, role__is_active=True, permission__is_active=True,
                                          permission__code=code).values("role_id")
    direct = RoleAssignment.objects.filter(Q(valid_until__isnull=True) | Q(valid_until__gte=today), is_active=True,
                                           valid_from__lte=today, role_id__in=roles).values("profile__user_id")
    conferring = PositionRole.objects.filter(is_active=True, role_id__in=roles)
    by_seat = PositionAssignment.objects.filter(in_period(today)).filter(
        Q(position_id__in=conferring.exclude(position_id=None).values("position_id"))
        | Q(position__kind_id__in=conferring.exclude(position_kind_id=None).values("position_kind_id"))
    ).values("profile__user_id")
    return list(get_user_model().objects.filter(Q(pk__in=direct) | Q(pk__in=by_seat) | Q(is_superuser=True), is_active=True)
                .order_by("pk"))


class _Context:
    """ذاكرة لطلب واحد: المرشّحون لكل رمز، وملفات المستخدمين."""

    def __init__(self):
        self._candidates, self._profiles = {}, {}

    def candidates(self, code):
        if code not in self._candidates:
            self._candidates[code] = candidates(code)
        return self._candidates[code]

    def profile_id(self, user):
        if user.pk not in self._profiles:
            self._profiles[user.pk] = Profile.objects.filter(user_id=user.pk).values_list("pk", flat=True).first()
        return self._profiles[user.pk]


def _passes_runtime_gates(user, profile_id, task, instance, *, ignore_own_run=False):
    """شروط runtime._require_seat و_refuse_own_run كما هي (بلا كتابة)."""
    if not ignore_own_run and not (task.assignee_id is not None and task.assignee_id == profile_id):
        if instance.started_by_id == user.pk or (profile_id is not None and profile_id == instance.subject_owner_id):
            return False
    if task.assigned_position_id is not None:
        if task.assigned_position is None or task.assigned_unit is None:
            return False
        if profile_id is None or profile_id not in {held.profile_id for held in seat_holders(task.assigned_position, task.assigned_unit)}:
            return False
    if task.assignee_id is not None and task.assignee_id != profile_id:
        return False
    return True


def _act_reason(user, task, instance, ctx, *, ignore_own_run=False):
    decision = engine.authorize(user, ACT, task)
    if not decision.allowed:
        return None
    if not _passes_runtime_gates(user, ctx.profile_id(user), task, instance, ignore_own_run=ignore_own_run):
        return None
    return decision.reason


def routine_actors(task, instance, ctx=None):
    ctx = ctx or _Context()
    return [user for user in ctx.candidates(ACT) if _act_reason(user, task, instance, ctx) == Reason.ALLOWED_GRANT]


def _moved(task, instance, unit):
    # كما يبنيها runtime.reassign_task (لا تُحفظ).
    return WorkflowTask(instance=instance, definition_id=instance.definition_id, step=task.step, status=TaskStatus.OPEN,
                        assignment_strategy=AssignmentStrategy.UNIT, assigned_unit=unit, assigned_position=None,
                        assigned_unit_name=unit.name_en, assigned_position_name="", opened_at=timezone.now(), due_at=task.due_at)


def has_valid_destination(user, task, instance, ctx=None):
    """إعادة إسناد فعلية: إذن على المهمة، ووجهة في نطاقه يقبلها المحرك (قبل وبعد، بلا مشكلة مقعد، ليست المقعد نفسه)،
    وفيها مخوّل اعتيادي واحد على الأقل حتى لا تنتقل المشكلة إلى وحدة أخرى."""
    ctx = ctx or _Context()
    if not engine.authorize(user, REASSIGN_TASK, task).allowed:
        return False
    units = engine.scope_queryset(user, REASSIGN_TASK, OrganisationUnit.objects.filter(
        is_active=True, structure_version__is_active=True)).order_by("pk")[:MAX_DESTINATIONS]
    current = (task.assigned_unit_id, task.assigned_position_id, task.assignee_id)
    for unit in units:
        if current == (unit.pk, None, None) or seats.seat_problem(unit.pk, None) is not None:
            continue
        moved = _moved(task, instance, unit)
        if not engine.authorize_transition(user, REASSIGN_TASK, task, moved).allowed:
            continue
        if routine_actors(moved, instance, ctx):
            return True
    return False


def decision_tasks(instance):
    """مهام القرار الحيّة (لا مهمة البداية: تلك بانتظار صاحب الطلب)."""
    return list(instance.tasks.filter(status__in=[TaskStatus.OPEN, TaskStatus.BLOCKED]).exclude(step__step_type=StepType.START)
                .select_related("step", "assigned_unit", "assigned_position", "assignee"))


def reach_of(task, instance, ctx=None):
    ctx = ctx or _Context()
    if task.status == TaskStatus.BLOCKED or (task.status == TaskStatus.OPEN and seats.seat_problem(
            task.assigned_unit_id, task.assigned_position_id) is not None):
        return Reach(task, BLOCKED)
    routine = routine_actors(task, instance, ctx)
    routine_ids = {user.pk for user in routine}
    interveners = []
    for user in ctx.candidates(ACT):
        if user.pk not in routine_ids and _act_reason(user, task, instance, ctx) == Reason.ALLOWED_SUPERUSER:
            interveners.append(user)
    taken = routine_ids | {user.pk for user in interveners}
    for user in ctx.candidates(REASSIGN_TASK):
        if user.pk not in taken and _not_owner(user, instance, ctx) and has_valid_destination(user, task, instance, ctx):
            interveners.append(user)
            taken.add(user.pk)
    cancellers = []
    if instance.status == InstanceStatus.ACTIVE:
        cancellers = [user for user in ctx.candidates(CANCEL_INSTANCE)
                      if _not_owner(user, instance, ctx) and engine.authorize(user, CANCEL_INSTANCE, instance).allowed]
    state = ROUTINE if routine else INTERVENTION if interveners else NO_ACTOR
    return Reach(task, state, routine, interveners, cancellers)


def _not_owner(user, instance, ctx):
    profile_id = ctx.profile_id(user)
    return instance.started_by_id != user.pk and (profile_id is None or profile_id != instance.subject_owner_id)


def requester_alone(task, instance, ctx=None):
    """هل صاحب الطلب هو وحده من كان سيعالج المهمة (لولا منع معالجة طلبه)؟"""
    ctx = ctx or _Context()
    owner = get_user_model().objects.filter(pk=instance.started_by_id, is_active=True).first()
    if owner is None:
        return False
    return _act_reason(owner, task, instance, ctx, ignore_own_run=True) == Reason.ALLOWED_GRANT


def routing_state(instance):
    """أسوأ حالة بين مهام القرار الحيّة (للعرض فقط)، أو None."""
    if instance is None or instance.status != InstanceStatus.ACTIVE:
        return None
    ctx = _Context()
    order = [BLOCKED, NO_ACTOR, INTERVENTION, ROUTINE]
    states = [reach_of(task, instance, ctx).state for task in decision_tasks(instance)]
    return min(states, key=order.index) if states else None
