from django.core.exceptions import ValidationError
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.profile.models import Profile
from apps.organisation.models import Position
from apps.organisation.models.unit import first_inactive_in_chain
from apps.organisation.services import effective_assignments, seat_holders

MESSAGES = {
    "inactive_position": _("The position is inactive."),
    "position_without_unit": _("The position is not placed in an organisation unit."),
    "unit_unavailable": _("The position's unit is inactive or not in the active structure."),
    "different_structure_version": _("The positions belong to different structure versions."),
    "invalid_hierarchy": _("The position hierarchy is inconsistent."),
    "no_common_ancestor": _("The positions share no common superior, so no route exists."),
    "vacant_position": _("Nobody currently holds the position."),
    "conflicting_holders": _("More than one current holder for the position — no route until resolved."),
}


def refuse(code):
    raise ValidationError(MESSAGES[code], code=code)


def fresh(position):
    return Position.objects.select_related("unit__structure_version", "parent").get(pk=position.pk)


def unit_problem(position):
    unit = position.unit
    if not unit.structure_version.is_active:
        return "unit_unavailable"
    if first_inactive_in_chain(unit) is not None:
        return "unit_unavailable"
    return None


def check_position(position, structure_version=None):
    if not position.is_active:
        refuse("inactive_position")
    if position.unit_id is None:
        refuse("position_without_unit")
    problem = unit_problem(position)
    if problem is not None:
        refuse(problem)
    if structure_version is not None and position.unit.structure_version_id != structure_version.pk:
        refuse("different_structure_version")


def ancestors(position):
    chain, seen = [], set()
    current = position
    while current is not None:
        if current.pk in seen:
            refuse("invalid_hierarchy")
        seen.add(current.pk)
        chain.append(current)
        current = current.parent
    return chain


def next_recipient(current, target, structure_version=None):
    check_position(current, structure_version)
    structure_version = structure_version or current.unit.structure_version
    check_position(target, structure_version)
    if current.pk == target.pk:
        return None

    current_chain = ancestors(current)
    if any(position.pk == target.pk for position in current_chain):
        return target

    target_chain = ancestors(target)
    target_ids = [position.pk for position in target_chain]
    common = next((position for position in current_chain if position.pk in target_ids), None)
    if common is None:
        refuse("no_common_ancestor")
    index = target_ids.index(common.pk)
    if index == 0:
        refuse("invalid_hierarchy")
    head = target_chain[index - 1]
    if head.parent_id != common.pk:
        refuse("invalid_hierarchy")
    head = fresh(head)
    check_position(head, structure_version)
    return head


def position_holder(position, as_of=None):
    position = fresh(position)
    check_position(position)
    holders = seat_holders(position, position.unit, as_of or timezone.localdate())
    if len(holders) > 1:
        refuse("conflicting_holders")
    if not holders:
        refuse("vacant_position")
    return holders[0]


def _profile(user):
    if user is None or getattr(user, "pk", None) is None:
        return None
    return Profile.objects.filter(user_id=user.pk).first()


def held_assignment(user, position, as_of=None):
    profile = _profile(user)
    if profile is None:
        return None
    position = fresh(position)
    if not position.is_active or position.unit_id is None or unit_problem(position) is not None:
        return None
    return next(
        (
            assignment
            for assignment in effective_assignments(profile, as_of)
            if assignment.position_id == position.pk and assignment.organisation_unit_id == position.unit_id
        ),
        None,
    )


def held_positions(user, as_of=None):
    profile = _profile(user)
    if profile is None:
        return []
    held = []
    for assignment in effective_assignments(profile, as_of):
        position = fresh(assignment.position)
        if assignment.organisation_unit_id != position.unit_id or not position.is_active or position.unit_id is None:
            continue
        if unit_problem(position) is None:
            held.append(position)
    return held


def return_destination(steps, current_position):
    path = []
    for step in steps:
        if step.action == "SEND":
            if path:
                refuse("invalid_hierarchy")
            path = [step.from_position, step.to_position]
        elif step.action == "FORWARD":
            if not path or path[-1].pk != step.from_position_id:
                refuse("invalid_hierarchy")
            path.append(step.to_position)
        elif step.action == "RETURN":
            if len(path) < 2 or path[-1].pk != step.from_position_id or path[-2].pk != step.to_position_id:
                refuse("invalid_hierarchy")
            path.pop()
        else:
            refuse("invalid_hierarchy")
    if len(path) < 2 or path[-1].pk != current_position.pk:
        refuse("invalid_hierarchy")
    return path[-2]
