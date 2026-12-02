from dataclasses import dataclass

from django.utils.translation import gettext_lazy as _

from apps.authorization.targets import UnitTree, UnresolvableResource
from django.utils import timezone

from apps.organisation.models import OrganisationUnit, Position, PositionAssignment

from .models import AssignmentStrategy, StepType


INACTIVE_UNIT = "INACTIVE_UNIT"
STRUCTURE_VERSION_NOT_ACTIVE = "STRUCTURE_VERSION_NOT_ACTIVE"
INACTIVE_POSITION = "INACTIVE_POSITION"
POSITION_MOVED = "POSITION_MOVED"
SUBJECT_HAS_NO_UNIT = "SUBJECT_HAS_NO_UNIT"
NO_INITIATOR_PROFILE = "NO_INITIATOR_PROFILE"
NO_SEAT_UNIT = "NO_SEAT_UNIT"
NO_UNIT_HEAD = "NO_UNIT_HEAD"
AMBIGUOUS_UNIT_HEAD = "AMBIGUOUS_UNIT_HEAD"
NO_HIGHER_HEAD = "NO_HIGHER_HEAD"
SUBJECT_HAS_NO_POSITION = "SUBJECT_HAS_NO_POSITION"
NO_KIND_POSITION = "NO_KIND_POSITION"
AMBIGUOUS_KIND_POSITION = "AMBIGUOUS_KIND_POSITION"

MESSAGES = {
    INACTIVE_UNIT: _("The unit of this step, or a unit above it, is inactive."),
    STRUCTURE_VERSION_NOT_ACTIVE: _("The unit of this step is not in the active structure version."),
    INACTIVE_POSITION: _("The position of this step is inactive."),
    POSITION_MOVED: _("The position of this step now sits in another unit."),
    SUBJECT_HAS_NO_UNIT: _("The subject has no unit for this step."),
    NO_INITIATOR_PROFILE: _("The person who started the workflow has no profile."),
    NO_SEAT_UNIT: _("The position of this step sits in no unit, and the step names none."),
    NO_UNIT_HEAD: _("The subject's unit has no active leadership position."),
    AMBIGUOUS_UNIT_HEAD: _("The subject's unit has more than one active leadership position."),
    NO_HIGHER_HEAD: _("The requester heads this unit, and no unit above it has a single head held by someone else."),
    SUBJECT_HAS_NO_POSITION: _("The subject names no position for this step (for a hall: it has no manager)."),
    NO_KIND_POSITION: _("The subject's unit has no active position of this step's kind."),
    AMBIGUOUS_KIND_POSITION: _("The subject's unit has more than one active position of this step's kind."),
}


@dataclass(frozen=True)
class Seat:
    strategy: str
    unit: OrganisationUnit | None = None
    position: Position | None = None
    assignee_id: int | None = None
    problem: str | None = None


def seat_problem(unit_id, position_id):
    if position_id is not None:
        position = Position.objects.filter(pk=position_id).values("is_active", "unit_id").first()
        if position is None or not position["is_active"]:
            return INACTIVE_POSITION
        if position["unit_id"] is not None and position["unit_id"] != unit_id:
            return POSITION_MOVED
    if unit_id is not None:
        unit = OrganisationUnit.objects.filter(pk=unit_id).select_related("structure_version").first()
        if unit is None:
            return INACTIVE_UNIT
        if not unit.structure_version.is_active:
            return STRUCTURE_VERSION_NOT_ACTIVE
        try:
            if not UnitTree().chain_is_active(unit_id):
                return INACTIVE_UNIT
        except UnresolvableResource:
            return INACTIVE_UNIT
    return None


def seat_for(step, *, subject=None, subject_object=None, initiator_profile_id=None, at_runtime=False):
    strategy = step.assignment_strategy
    if strategy == AssignmentStrategy.NONE:
        if step.step_type == StepType.START and at_runtime:
            if initiator_profile_id is None:
                return Seat(strategy, problem=NO_INITIATOR_PROFILE)
            return Seat(strategy, assignee_id=initiator_profile_id)
        return Seat(strategy)
    if strategy == AssignmentStrategy.UNIT:
        return Seat(strategy, unit=step.unit, problem=seat_problem(step.unit_id, None))
    if strategy == AssignmentStrategy.POSITION:
        position = step.position
        unit = position.unit if position.unit_id is not None else step.unit
        if step.unit_id is not None and position.unit_id is not None and position.unit_id != step.unit_id:
            return Seat(strategy, unit=step.unit, position=position, problem=POSITION_MOVED)
        if unit is None:
            return Seat(strategy, position=position, problem=NO_SEAT_UNIT)
        return Seat(strategy, unit=unit, position=position, problem=seat_problem(unit.pk, position.pk))
    if strategy == AssignmentStrategy.SUBJECT_POSITION:
        return _subject_position_seat(subject, subject_object, at_runtime)
    if subject is None or not subject.has_unit():
        return Seat(strategy, problem=SUBJECT_HAS_NO_UNIT)
    if not at_runtime:
        return Seat(strategy)
    if subject_object is None:
        return Seat(strategy, problem=SUBJECT_HAS_NO_UNIT)
    unit_id = subject.unit_id(subject_object)
    if unit_id is None:
        return Seat(strategy, problem=SUBJECT_HAS_NO_UNIT)
    unit = OrganisationUnit.objects.get(pk=unit_id)
    if strategy == AssignmentStrategy.SUBJECT_UNIT_HEAD:
        if getattr(step, "escalate_own", False):
            return escalated_head_seat(unit, initiator_profile_id)
        return head_seat(unit)
    if strategy == AssignmentStrategy.SUBJECT_UNIT_KIND:
        return kind_seat(unit, step.position_kind_id)
    return Seat(strategy, unit=unit, problem=seat_problem(unit_id, None))


def _subject_position_seat(subject, subject_object, at_runtime):
    """المنصب الذي تسمّيه المعاملة (مثل مسؤول القاعة). لا تسمّي منصباً ⇒ المهمة معلّقة بسببها."""
    strategy = AssignmentStrategy.SUBJECT_POSITION
    if subject is None or not subject.has_position():
        return Seat(strategy, problem=SUBJECT_HAS_NO_POSITION)
    if not at_runtime:
        return Seat(strategy)
    position_id = subject.position_id(subject_object) if subject_object is not None else None
    position = Position.objects.filter(pk=position_id).select_related("unit").first() if position_id else None
    if position is None:
        return Seat(strategy, problem=SUBJECT_HAS_NO_POSITION)
    if position.unit_id is None:
        return Seat(strategy, position=position, problem=NO_SEAT_UNIT)
    return Seat(strategy, unit=position.unit, position=position, problem=seat_problem(position.unit_id, position.pk))


def kind_seat(unit, kind_id):
    """المنصب الفعّال الوحيد من هذا النوع في الوحدة (مثل مقرر القسم). لا منصب أو أكثر من واحد ⇒ معلّقة بسببها."""
    strategy = AssignmentStrategy.SUBJECT_UNIT_KIND
    found = list(Position.objects.filter(unit_id=unit.pk, kind_id=kind_id, is_active=True).order_by("pk")[:2])
    if not found:
        return Seat(strategy, unit=unit, problem=NO_KIND_POSITION)
    if len(found) > 1:
        return Seat(strategy, unit=unit, problem=AMBIGUOUS_KIND_POSITION)
    return Seat(strategy, unit=unit, position=found[0], problem=seat_problem(unit.pk, found[0].pk))


def head_seat(unit):
    """المنصب القيادي الفعّال الوحيد في الوحدة. لا يُختار بديل أبداً: لا منصب أو أكثر من منصب ⇒ مقعد بسبب تعليقه.
    من ينفّذ بعد ذلك هو شاغل هذا المنصب عند التنفيذ (seat_holders)، لا كل من يملك workflow.act على الوحدة."""
    strategy = AssignmentStrategy.SUBJECT_UNIT_HEAD
    heads = list(Position.objects.filter(unit_id=unit.pk, is_leadership=True, is_active=True).order_by("pk")[:2])
    if not heads:
        return Seat(strategy, unit=unit, problem=NO_UNIT_HEAD)
    if len(heads) > 1:
        return Seat(strategy, unit=unit, problem=AMBIGUOUS_UNIT_HEAD)
    return Seat(strategy, unit=unit, position=heads[0], problem=seat_problem(unit.pk, heads[0].pk))


def occupies(profile_id, position, unit):
    """هل الشخص على هذا المقعد: شاغله الفعلي الآن (الوكيل قبل الأصيل)، أو أصيله المعلَّق بوكالة قائمة."""
    from apps.organisation.services import seat_holders

    if profile_id is None or position is None or unit is None:
        return False
    if any(holder.profile_id == profile_id for holder in seat_holders(position, unit)):
        return True
    today = timezone.localdate()
    return PositionAssignment.objects.filter(
        is_active=True, start_date__lte=today, position_id=position.pk, organisation_unit_id=unit.pk, profile_id=profile_id,
    ).exclude(end_date__lt=today).exists()


def escalated_head_seat(unit, requester_profile_id):
    """رئيس وحدة صاحب المعاملة؛ فإن كان صاحبها نفسه على المقعد، رئيس أقرب وحدة أعلى له شاغل غيره.

    مشكلة في مقعد الوحدة نفسها تبقى كما هي (لا تصعيد بسببها). في الصعود تُتخطّى الوحدة بلا رئيس واحد، أو بلا شاغل،
    أو التي يشغلها صاحب المعاملة أيضاً. لا شيء فوقها ⇒ NO_HIGHER_HEAD."""
    from apps.organisation.services import seat_holders

    seat = head_seat(unit)
    if seat.problem is not None or not occupies(requester_profile_id, seat.position, unit):
        return seat
    current = unit.parent
    while current is not None:
        above = head_seat(current)
        if (above.problem is None and seat_holders(above.position, current)
                and not occupies(requester_profile_id, above.position, current)):
            return above
        current = current.parent
    return Seat(AssignmentStrategy.SUBJECT_UNIT_HEAD, unit=unit, problem=NO_HIGHER_HEAD)
