from types import SimpleNamespace

from django.test import SimpleTestCase, TestCase

from apps.organisation import services as organisation_services

from ..models import AssignmentStrategy, StepType, TransitionAction, WorkflowStep
from ..validation import definition_problems
from ..validation import graph as g
from .fixtures import WorkflowFixture, definition, step, transition

A = TransitionAction


def s(pk, step_type=StepType.NORMAL):
    return SimpleNamespace(pk=pk, code=f"s{pk}", step_type=step_type)


def t(source, target, action, definition_id=1):
    return SimpleNamespace(definition_id=definition_id, from_step_id=source, to_step_id=target, action=action)


START, END = StepType.START, StepType.END


class GraphTests(SimpleTestCase):

    def codes(self, steps, transitions):
        return sorted({problem.code for problem in g.graph_problems(1, steps, transitions)})

    def test_a_valid_graph_with_a_return_cycle(self):
        steps = [s(1, START), s(2, StepType.REVIEW), s(3, StepType.APPROVAL), s(4, END), s(5, END)]
        transitions = [
            t(1, 2, A.SUBMIT), t(2, 3, A.APPROVE), t(3, 4, A.COMPLETE), t(2, 5, A.REJECT),
            t(2, 1, A.RETURN), t(3, 2, A.RETURN), t(1, 5, A.CANCEL),
        ]
        self.assertEqual(self.codes(steps, transitions), [])

    def test_start_and_end_must_be_there(self):
        self.assertEqual(self.codes([s(1), s(2, END)], [t(1, 2, A.SUBMIT)]), [g.NO_START])
        self.assertEqual(self.codes([s(1, START), s(2, START), s(3, END)], [t(1, 3, A.SUBMIT), t(2, 3, A.SUBMIT)]), [g.MANY_STARTS])
        self.assertEqual(self.codes([s(1, START), s(2)], [t(1, 2, A.SUBMIT)]), [g.NO_END])

    def test_an_end_has_no_exit_and_return_never_ends(self):
        steps = [s(1, START), s(2, END)]
        self.assertIn(g.END_HAS_EXIT, self.codes(steps, [t(1, 2, A.SUBMIT), t(2, 1, A.RETURN)]))
        self.assertEqual(self.codes(steps, [t(1, 2, A.RETURN)]), [g.RETURN_TO_END])

    def test_every_step_is_reached_and_can_still_finish(self):
        steps = [s(1, START), s(2), s(3), s(4, END), s(5, END)]
        codes = self.codes(steps, [t(1, 2, A.SUBMIT), t(2, 1, A.RETURN), t(3, 4, A.APPROVE)])
        self.assertEqual(codes, [g.DEAD_END, g.NO_PATH_TO_END, g.UNREACHABLE])
        problems = g.graph_problems(1, steps, [t(1, 2, A.SUBMIT), t(2, 1, A.RETURN), t(3, 4, A.APPROVE)])
        self.assertEqual(sorted(p.ref for p in problems if p.code == g.UNREACHABLE), ["s3", "s4", "s5"])

    def test_a_step_with_no_way_out_is_a_dead_end(self):
        steps = [s(1, START), s(2), s(3, END)]
        self.assertEqual(self.codes(steps, [t(1, 2, A.SUBMIT), t(1, 3, A.CANCEL)]), [g.DEAD_END])

    def test_foreign_self_and_duplicate_transitions(self):
        steps = [s(1, START), s(2, END)]
        self.assertIn(g.FOREIGN_STEP, self.codes(steps, [t(1, 2, A.SUBMIT), t(1, 99, A.CANCEL)]))
        self.assertIn(g.FOREIGN_STEP, self.codes(steps, [t(1, 2, A.SUBMIT, definition_id=2)]))
        self.assertIn(g.SELF_TRANSITION, self.codes(steps, [t(1, 2, A.SUBMIT), t(1, 1, A.RETURN)]))
        self.assertIn(g.DUPLICATE_ACTION, self.codes(steps, [t(1, 2, A.SUBMIT), t(1, 2, A.SUBMIT)]))

    def test_system_steps_are_refused_until_they_can_run_safely(self):
        steps = [s(1, START), s(2, StepType.SYSTEM), s(3, END)]
        self.assertEqual(self.codes(steps, [t(1, 2, A.SUBMIT), t(2, 3, A.COMPLETE)]), [g.SYSTEM_UNSUPPORTED])


class AssignmentValidationTests(WorkflowFixture, TestCase):

    def setUp(self):
        self.make_world()
        transition(self.start, self.review, A.SUBMIT)
        transition(self.review, self.end, A.APPROVE)

    def codes(self):
        return sorted(problem.code for problem in definition_problems(self.draft))

    def test_the_fixture_draft_is_valid(self):
        self.assertEqual(self.codes(), [])

    def test_an_end_step_names_nobody(self):
        WorkflowStep.objects.filter(pk=self.end.pk).update(assignment_strategy=AssignmentStrategy.UNIT, unit=self.college)
        self.assertEqual(self.codes(), ["END_ASSIGNED"])

    def test_inactive_unit_inactive_parent_inactive_position_moved_position(self):
        steps = WorkflowStep.objects.filter(pk=self.review.pk)
        steps.update(assignment_strategy=AssignmentStrategy.UNIT, unit=self.college)
        type(self.root).objects.filter(pk=self.root.pk).update(is_active=False)
        self.assertEqual(self.codes(), ["INACTIVE_UNIT"])
        type(self.root).objects.filter(pk=self.root.pk).update(is_active=True)
        steps.update(assignment_strategy=AssignmentStrategy.POSITION, unit=None, position=self.dean)
        self.assertEqual(self.codes(), [])
        type(self.dean).objects.filter(pk=self.dean.pk).update(is_active=False)
        self.assertEqual(self.codes(), ["INACTIVE_POSITION"])
        type(self.dean).objects.filter(pk=self.dean.pk).update(is_active=True)
        steps.update(unit=self.root)
        self.assertEqual(self.codes(), ["POSITION_MOVED"])

    def test_a_unit_outside_the_active_structure_version(self):
        WorkflowStep.objects.filter(pk=self.review.pk).update(assignment_strategy=AssignmentStrategy.UNIT, unit=self.college)
        type(self.version).objects.filter(pk=self.version.pk).update(is_active=False)
        self.assertEqual(self.codes(), ["STRUCTURE_VERSION_NOT_ACTIVE"])

    def test_a_position_with_no_unit_needs_the_step_to_name_one(self):
        clerk = organisation_services.create_position(code="clerk", name_en="Clerk")
        WorkflowStep.objects.filter(pk=self.review.pk).update(assignment_strategy=AssignmentStrategy.POSITION, position=clerk)
        self.assertEqual(self.codes(), ["NO_SEAT_UNIT"])

    def test_a_document_has_no_unit_for_subject_unit_steps(self):
        WorkflowStep.objects.filter(pk=self.review.pk).update(assignment_strategy=AssignmentStrategy.SUBJECT_UNIT)
        self.assertEqual(self.codes(), ["SUBJECT_HAS_NO_UNIT"])

    def test_the_graph_is_read_from_the_database(self):
        other = definition(code="other")
        step(other, "start", StepType.START)
        self.assertEqual(sorted(problem.code for problem in definition_problems(other)), ["NO_END"])
