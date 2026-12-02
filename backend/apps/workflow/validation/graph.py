from collections import defaultdict
from dataclasses import dataclass

from django.utils.translation import gettext_lazy as _

from ..models import StepType, TransitionAction


@dataclass(frozen=True)
class Problem:
    code: str
    message: str
    ref: str = ""

    def __str__(self):
        return f"{self.message} ({self.ref})" if self.ref else str(self.message)


NO_START = "NO_START"
MANY_STARTS = "MANY_STARTS"
NO_END = "NO_END"
SYSTEM_UNSUPPORTED = "SYSTEM_UNSUPPORTED"
FOREIGN_STEP = "FOREIGN_STEP"
SELF_TRANSITION = "SELF_TRANSITION"
DUPLICATE_ACTION = "DUPLICATE_ACTION"
END_HAS_EXIT = "END_HAS_EXIT"
RETURN_TO_END = "RETURN_TO_END"
UNREACHABLE = "UNREACHABLE"
DEAD_END = "DEAD_END"
NO_PATH_TO_END = "NO_PATH_TO_END"


def _label(transition, steps_by_id):
    source = steps_by_id.get(transition.from_step_id)
    return f"{source.code if source else transition.from_step_id}:{transition.action}"


def _reached(start_ids, edges):
    seen, pending = set(), list(start_ids)
    while pending:
        current = pending.pop()
        if current in seen:
            continue
        seen.add(current)
        pending.extend(edges.get(current, ()))
    return seen


def graph_problems(definition_id, steps, transitions):
    steps_by_id = {step.pk: step for step in steps}
    starts = [step for step in steps if step.step_type == StepType.START]
    ends = {step.pk for step in steps if step.step_type == StepType.END}
    problems = []
    if not starts:
        problems.append(Problem(NO_START, _("The workflow has no START step.")))
    elif len(starts) > 1:
        problems.append(Problem(MANY_STARTS, _("The workflow has more than one START step.")))
    if not ends:
        problems.append(Problem(NO_END, _("The workflow has no END step.")))
    for step in steps:
        if step.step_type == StepType.SYSTEM:
            problems.append(Problem(SYSTEM_UNSUPPORTED, _("SYSTEM steps are not supported yet."), step.code))

    forward, backward, seen_actions = defaultdict(list), defaultdict(list), set()
    for transition in transitions:
        label = _label(transition, steps_by_id)
        source, target = steps_by_id.get(transition.from_step_id), steps_by_id.get(transition.to_step_id)
        if source is None or target is None or transition.definition_id != definition_id:
            problems.append(Problem(FOREIGN_STEP, _("A transition leads to or from a step of another workflow."), label))
            continue
        if source.pk == target.pk:
            problems.append(Problem(SELF_TRANSITION, _("A transition leads back to its own step."), label))
            continue
        if (source.pk, transition.action) in seen_actions:
            problems.append(Problem(DUPLICATE_ACTION, _("A step has the same action twice."), label))
            continue
        seen_actions.add((source.pk, transition.action))
        if source.pk in ends:
            problems.append(Problem(END_HAS_EXIT, _("An END step has an outgoing transition."), label))
        if transition.action == TransitionAction.RETURN and target.pk in ends:
            problems.append(Problem(RETURN_TO_END, _("RETURN sends the work back to an earlier step, never to an END."), label))
        forward[source.pk].append(target.pk)
        backward[target.pk].append(source.pk)

    if len(starts) != 1 or not ends:
        return problems
    start = starts[0]
    reached = _reached([start.pk], forward)
    finishing = _reached(ends, backward)
    if start.pk not in finishing:
        problems.append(Problem(NO_PATH_TO_END, _("No path leads from START to an END step."), start.code))
    for step in steps:
        if step.pk not in reached:
            problems.append(Problem(UNREACHABLE, _("This step cannot be reached from START."), step.code))
        elif step.pk not in finishing:
            problems.append(Problem(DEAD_END, _("No END step can be reached from this step."), step.code))
    return problems
