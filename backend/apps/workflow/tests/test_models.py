from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.db.models import ProtectedError
from django.test import TestCase

from apps.organisation import services as organisation_services

from ..models import AssignmentStrategy, DefinitionStatus, StepType, TransitionAction, WorkflowDefinition, WorkflowStep
from ..models import WorkflowTransition
from .fixtures import WorkflowFixture, definition, publish, set_status, step, transition


class DatabaseConstraintTests(WorkflowFixture, TestCase):

    def setUp(self):
        self.make_world()

    def refused(self, write):
        with self.assertRaises(IntegrityError), transaction.atomic():
            write()

    def test_a_new_definition_is_a_draft_never_activated(self):
        self.assertEqual((self.draft.status, self.draft.activated_at), (DefinitionStatus.DRAFT, None))

    def test_a_version_is_unique_per_code_and_subject_type_and_at_least_one(self):
        self.refused(lambda: definition())
        self.refused(lambda: definition(code="other", version=0))
        definition(version=2)
        definition(code="other")

    def test_one_active_version_per_code_and_subject_type(self):
        publish(self.draft)
        second = definition(version=2)
        self.refused(lambda: publish(second))
        other = publish(definition(code="other"))
        self.assertEqual(other.status, DefinitionStatus.ACTIVE)

    def test_status_subject_type_and_activation_date_hold_together(self):
        self.refused(lambda: definition(code="x", status="PUBLISHED"))
        with self.assertRaisesMessage(ValidationError, "not registered"):
            definition(code="y", subject_type="accounts.user")
        self.refused(lambda: WorkflowDefinition.objects.filter(pk=self.draft.pk).update(subject_type="Not A Key"))
        with transaction.atomic():
            WorkflowDefinition.objects.filter(pk=self.draft.pk).update(subject_type="accounts.user")
            transaction.set_rollback(True)
        self.refused(lambda: WorkflowDefinition.objects.filter(pk=self.draft.pk).update(status=DefinitionStatus.ACTIVE))
        self.refused(lambda: definition(code="z", status=DefinitionStatus.ACTIVE))

    def test_a_definition_is_not_its_own_predecessor(self):
        self.refused(lambda: WorkflowDefinition.objects.filter(pk=self.draft.pk).update(predecessor=self.draft))

    def test_at_most_one_start_step_per_definition_and_one_in_each(self):
        self.refused(lambda: step(self.draft, "again", StepType.START))
        other = definition(code="other")
        self.assertEqual(step(other, "submitted", StepType.START).step_type, StepType.START)

    def test_a_step_code_is_unique_in_its_definition_only(self):
        self.refused(lambda: step(self.draft, "review"))
        step(definition(code="other"), "review")

    def test_a_step_names_what_its_assignment_strategy_needs(self):
        unit, position = {"unit": self.college}, {"position": self.dean}
        for strategy, extra in (
            (AssignmentStrategy.NONE, unit), (AssignmentStrategy.NONE, position),
            (AssignmentStrategy.SUBJECT_UNIT, unit), (AssignmentStrategy.UNIT, {}),
            (AssignmentStrategy.UNIT, {**unit, **position}), (AssignmentStrategy.POSITION, {}),
            (AssignmentStrategy.POSITION, unit),
        ):
            with self.subTest(strategy=strategy, extra=list(extra)):
                self.refused(lambda: step(self.draft, "s", assignment_strategy=strategy, **extra))
        step(self.draft, "a", assignment_strategy=AssignmentStrategy.UNIT, **unit)
        step(self.draft, "b", assignment_strategy=AssignmentStrategy.POSITION, **position)
        step(self.draft, "c", assignment_strategy=AssignmentStrategy.SUBJECT_UNIT)

    def test_one_transition_per_action_at_a_step(self):
        transition(self.start, self.review, TransitionAction.SUBMIT)
        self.refused(lambda: transition(self.start, self.end, TransitionAction.SUBMIT))
        transition(self.start, self.end, TransitionAction.CANCEL)
        transition(self.review, self.end, TransitionAction.SUBMIT)

    def test_a_transition_never_leads_to_its_own_step(self):
        self.refused(lambda: transition(self.review, self.review, TransitionAction.RETURN))
        link = transition(self.review, self.end, TransitionAction.APPROVE)
        self.refused(lambda: WorkflowTransition.objects.filter(pk=link.pk).update(to_step=self.review))

    def test_a_transition_never_joins_two_definitions(self):
        other = definition(code="other")
        foreign = step(other, "elsewhere")
        self.refused(lambda: WorkflowTransition.objects.create(
            definition=self.draft, from_step=self.start, to_step=foreign, action=TransitionAction.SUBMIT))
        self.refused(lambda: WorkflowTransition.objects.create(
            definition=self.draft, from_step=foreign, to_step=self.end, action=TransitionAction.SUBMIT))
        self.refused(lambda: WorkflowTransition.objects.create(
            definition=other, from_step=self.start, to_step=self.end, action=TransitionAction.SUBMIT))
        link = transition(self.start, self.end, TransitionAction.SUBMIT)
        self.refused(lambda: WorkflowTransition.objects.filter(pk=link.pk).update(to_step=foreign))
        self.refused(lambda: WorkflowStep.objects.filter(pk=self.end.pk).update(definition=other))

    def assert_protected_by(self, instance, model):
        with self.assertRaises(ProtectedError) as caught, transaction.atomic():
            instance.delete()
        self.assertTrue(any(isinstance(row, model) for row in caught.exception.protected_objects), caught.exception)

    def test_nothing_in_use_is_deleted(self):
        transition(self.start, self.end, TransitionAction.SUBMIT)
        self.assert_protected_by(self.draft, WorkflowStep)
        self.assert_protected_by(self.start, WorkflowTransition)
        self.assert_protected_by(self.end, WorkflowTransition)
        step(self.draft, "held", assignment_strategy=AssignmentStrategy.POSITION, position=self.dean)
        step(self.draft, "at", assignment_strategy=AssignmentStrategy.UNIT, unit=self.root)
        self.assert_protected_by(self.dean, WorkflowStep)
        self.assert_protected_by(self.root, WorkflowStep)
        published = publish(definition(code="next"))
        definition(code="next", version=2, predecessor=published)
        self.assert_protected_by(published, WorkflowDefinition)


class FrozenDefinitionTests(WorkflowFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.link = transition(self.start, self.review, TransitionAction.SUBMIT)

    def refused(self, write):
        with self.assertRaises(IntegrityError), transaction.atomic():
            write()

    def assert_frozen(self):
        definitions = WorkflowDefinition.objects.filter(pk=self.draft.pk)
        steps = WorkflowStep.objects.filter(pk=self.review.pk)
        self.refused(lambda: definitions.update(name_en="Renamed"))
        self.refused(lambda: definitions.update(status=DefinitionStatus.DRAFT, activated_at=None))
        self.refused(lambda: definitions.delete())
        self.refused(lambda: step(self.draft, "added"))
        self.refused(lambda: steps.update(name_en="Renamed"))
        self.refused(lambda: steps.update(definition=definition(code="other")))
        self.refused(lambda: WorkflowStep.objects.filter(pk=self.end.pk).delete())
        self.refused(lambda: transition(self.review, self.end, TransitionAction.APPROVE))
        self.refused(lambda: WorkflowTransition.objects.filter(pk=self.link.pk).update(requires_comment=True))
        self.refused(lambda: WorkflowTransition.objects.filter(pk=self.link.pk).delete())
        self.draft.refresh_from_db()
        self.assertEqual(self.draft.name_en, "Document Verification")
        self.assertEqual(self.draft.steps.count(), 3)

    def test_a_draft_is_edited_freely(self):
        WorkflowDefinition.objects.filter(pk=self.draft.pk).update(name_en="Renamed")
        WorkflowStep.objects.filter(pk=self.review.pk).update(name_en="Renamed")
        WorkflowTransition.objects.filter(pk=self.link.pk).update(requires_comment=True)
        transition(self.review, self.end, TransitionAction.APPROVE).delete()
        step(self.draft, "extra").delete()

    def test_an_active_definition_is_frozen(self):
        publish(self.draft)
        self.assert_frozen()

    def test_an_archived_definition_is_frozen_and_never_reactivated(self):
        publish(self.draft)
        set_status(self.draft, DefinitionStatus.ARCHIVED)
        self.assert_frozen()
        self.refused(lambda: WorkflowDefinition.objects.filter(pk=self.draft.pk).update(status=DefinitionStatus.ACTIVE))

    def test_publishing_moves_one_way_draft_active_archived(self):
        self.refused(lambda: set_status(definition(code="never"), DefinitionStatus.ARCHIVED))
        publish(self.draft)
        self.refused(lambda: WorkflowDefinition.objects.filter(pk=self.draft.pk).update(
            status=DefinitionStatus.ARCHIVED, name_en="Renamed"))
        set_status(self.draft, DefinitionStatus.ARCHIVED)
        self.assertEqual(self.draft.status, DefinitionStatus.ARCHIVED)


class CleanTests(WorkflowFixture, TestCase):

    def setUp(self):
        self.make_world()

    def test_a_published_definition_and_its_parts_are_refused_by_clean(self):
        publish(self.draft)
        self.draft.name_en = "Renamed"
        with self.assertRaisesMessage(ValidationError, "can no longer be modified"):
            self.draft.full_clean()
        added = WorkflowStep(definition=self.draft, code="added", name_en="Added")
        with self.assertRaisesMessage(ValidationError, "can no longer be modified"):
            added.full_clean()
        with self.assertRaisesMessage(ValidationError, "can no longer be modified"):
            WorkflowTransition(from_step=self.review, to_step=self.end, action=TransitionAction.APPROVE).full_clean()

    def test_a_transition_takes_its_definition_from_its_steps_and_refuses_two(self):
        link = WorkflowTransition(from_step=self.start, to_step=self.end, action=TransitionAction.SUBMIT)
        link.full_clean()
        self.assertEqual(link.definition_id, self.draft.pk)
        foreign = step(definition(code="other"), "elsewhere")
        with self.assertRaisesMessage(ValidationError, "same workflow definition"):
            WorkflowTransition(from_step=self.start, to_step=foreign, action=TransitionAction.SUBMIT).full_clean()

    def test_a_transition_to_its_own_step_is_refused_by_clean(self):
        with self.assertRaisesMessage(ValidationError, "leads to another step"):
            WorkflowTransition(from_step=self.review, to_step=self.review, action=TransitionAction.RETURN).full_clean()

    def test_a_step_stays_in_its_definition(self):
        self.review.definition = definition(code="other")
        with self.assertRaisesMessage(ValidationError, "stays in its definition"):
            self.review.full_clean()

    def test_a_predecessor_is_an_earlier_published_version_of_the_same_workflow(self):
        with self.assertRaisesMessage(ValidationError, "only a published version"):
            WorkflowDefinition(code=self.draft.code, subject_type=self.draft.subject_type, version=2, name_en="x",
                               predecessor=self.draft).full_clean()
        publish(self.draft)
        for code, version, message in (("other", 2, "same workflow"), (self.draft.code, 1, "lower version")):
            with self.subTest(code=code, version=version), self.assertRaisesMessage(ValidationError, message):
                WorkflowDefinition(code=code, subject_type=self.draft.subject_type, version=version, name_en="x",
                                   predecessor=self.draft).full_clean()
        WorkflowDefinition(code=self.draft.code, subject_type=self.draft.subject_type, version=2, name_en="x",
                           predecessor=self.draft).full_clean()

    def test_an_assignment_names_a_usable_unit_or_position(self):
        def checked(**fields):
            WorkflowStep(definition=self.draft, code="new", name_en="New", **fields).full_clean()

        checked(assignment_strategy=AssignmentStrategy.POSITION, position=self.dean)
        checked(assignment_strategy=AssignmentStrategy.POSITION, position=self.dean, unit=self.college)
        with self.assertRaisesMessage(ValidationError, "another unit"):
            checked(assignment_strategy=AssignmentStrategy.POSITION, position=self.dean, unit=self.root)
        general = organisation_services.create_position(code="clerk", name_en="Clerk")
        with self.assertRaisesMessage(ValidationError, "sits in no unit"):
            checked(assignment_strategy=AssignmentStrategy.POSITION, position=general)
        checked(assignment_strategy=AssignmentStrategy.POSITION, position=general, unit=self.root)
        with self.assertRaisesMessage(ValidationError, "neither a unit nor a position"):
            checked(assignment_strategy=AssignmentStrategy.SUBJECT_UNIT, unit=self.root)
        with self.assertRaisesMessage(ValidationError, "Name the unit"):
            checked(assignment_strategy=AssignmentStrategy.UNIT)
        type(self.dean).objects.filter(pk=self.dean.pk).update(is_active=False)
        with self.assertRaisesMessage(ValidationError, "position is inactive"):
            checked(assignment_strategy=AssignmentStrategy.POSITION, position=type(self.dean).objects.get(pk=self.dean.pk))
        type(self.college).objects.filter(pk=self.college.pk).update(is_active=False)
        with self.assertRaisesMessage(ValidationError, "unit is inactive"):
            checked(assignment_strategy=AssignmentStrategy.UNIT, unit=type(self.college).objects.get(pk=self.college.pk))

    def test_a_unit_of_an_archived_structure_version_is_refused(self):
        type(self.version).objects.filter(pk=self.version.pk).update(is_active=False, effective_to="2026-06-30")
        with self.assertRaisesMessage(ValidationError, "archived structure version"):
            WorkflowStep(definition=self.draft, code="new", name_en="New", assignment_strategy=AssignmentStrategy.UNIT,
                         unit=type(self.root).objects.get(pk=self.root.pk)).full_clean()
