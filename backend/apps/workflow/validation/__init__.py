from django.core.exceptions import ValidationError
from django.utils.translation import gettext_lazy as _

from .. import seats
from ..models import AssignmentStrategy, StepType, WorkflowStep, WorkflowTransition, WorkflowTransitionCondition
from ..subjects import find_subject
from .graph import Problem, graph_problems

END_ASSIGNED = "END_ASSIGNED"
CONDITION_INACTIVE = "CONDITION_INACTIVE"
CONDITION_GRANT_BOUND = "CONDITION_GRANT_BOUND"
GRANT_BOUND_TYPES = frozenset({"ORG_RELATION"})
UNKNOWN_SUBJECT = "UNKNOWN_SUBJECT"


def assignment_problems(definition, steps):
    subject = find_subject(definition.subject_type)
    problems = []
    if subject is None:
        problems.append(Problem(UNKNOWN_SUBJECT, _("This subject type is not registered for workflows.")))
    for step in steps:
        if step.step_type == StepType.END:
            if step.assignment_strategy != AssignmentStrategy.NONE:
                problems.append(Problem(END_ASSIGNED, _("An END step opens no task and names nobody."), step.code))
            continue
        problem = seats.seat_for(step, subject=subject).problem
        if problem is not None:
            problems.append(Problem(problem, seats.MESSAGES[problem], step.code))
    return problems


def condition_problems(definition):
    problems = []
    links = WorkflowTransitionCondition.objects.filter(definition_id=definition.pk).select_related(
        "condition", "transition__from_step",
    ).order_by("pk")
    for link in links:
        ref = f"{link.transition.from_step.code}:{link.transition.action}"
        if not link.condition.is_active:
            problems.append(Problem(CONDITION_INACTIVE, _("A transition's condition is inactive."), ref))
        elif link.condition.condition_type in GRANT_BOUND_TYPES:
            problems.append(Problem(CONDITION_GRANT_BOUND, _("This condition type can only belong to a role's permission."), ref))
    return problems


def definition_problems(definition):
    steps = list(WorkflowStep.objects.filter(definition_id=definition.pk).select_related("unit", "position").order_by("pk"))
    transitions = list(WorkflowTransition.objects.filter(definition_id=definition.pk).order_by("pk"))
    return (
        graph_problems(definition.pk, steps, transitions)
        + assignment_problems(definition, steps)
        + condition_problems(definition)
    )


def validate_definition(definition):
    problems = definition_problems(definition)
    if problems:
        raise ValidationError([ValidationError(str(problem), code=problem.code) for problem in problems])
