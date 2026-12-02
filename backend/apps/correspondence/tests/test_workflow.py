from django.core.exceptions import ValidationError

from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.workflow.codes import WORKFLOW_CODES
from apps.workflow.models import AssignmentStrategy, StepType, TransitionAction
from apps.workflow.services.publishing import publish_definition
from apps.workflow.services.queries import subject_summary
from apps.workflow.services.runtime import start_workflow, take_action
from apps.workflow.subjects import registered_subjects
from apps.workflow.tests.fixtures import definition, step, transition

from .base import SETUP, CorrespondenceFixture, assign_role

A = TransitionAction


class LetterSubjectTests(CorrespondenceFixture):
    def setUp(self):
        super().setUp()
        rows = {entry.code: authorization_services.create_permission(actor=SETUP, code=entry.code, name_en=entry.name_en)
                for entry in WORKFLOW_CODES}
        role = authorization_services.create_role(actor=SETUP, code="letter-office", name_en="Letter office")
        for code in ("workflow.start", "workflow.view", "workflow.act"):
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=rows[code])
        self.officer = self.user_of(self.dean)
        assign_role(self.officer, role)
        self.root = create_account(username="wf-root", is_staff=True, is_superuser=True, actor=SETUP)
        flow = definition(code="letter-approval", subject_type="correspondence.correspondence")
        start = step(flow, "submitted", StepType.START)
        review = step(flow, "review", StepType.APPROVAL, assignment_strategy=AssignmentStrategy.SUBJECT_UNIT)
        done = step(flow, "approved", StepType.END)
        transition(start, review, A.SUBMIT)
        transition(review, done, A.APPROVE)
        self.flow = publish_definition(definition=flow, actor=self.root)

    def test_the_adapter_is_registered_by_this_app(self):
        self.assertIn("correspondence.correspondence", registered_subjects())

    def test_a_workflow_runs_on_a_letter_at_its_senders_unit_and_shows_no_content(self):
        letter = self.send(self.lab_staff, self.cs_head)
        run = start_workflow(definition=self.flow, subject_id=letter.pk, actor=self.officer)
        take_action(task=run.tasks.get(), action=A.SUBMIT, actor=self.officer)
        review = run.tasks.get(status="OPEN")
        self.assertEqual((review.assignment_strategy, review.assigned_unit_id), ("SUBJECT_UNIT", self.lab.pk))
        take_action(task=review, action=A.APPROVE, actor=self.officer)
        run.refresh_from_db()
        self.assertEqual(run.status, "COMPLETED")
        summary = subject_summary(self.officer, run)
        self.assertEqual(summary, {"status": "DELIVERED", "correspondence_type": None})
        letter.refresh_from_db()
        self.assertEqual(letter.status, "DELIVERED")

    def test_a_closed_letter_takes_no_new_run(self):
        letter = self.act("close", self.send(self.lab_staff, self.cs_head))
        with self.assertRaisesMessage(ValidationError, "closed"):
            start_workflow(definition=self.flow, subject_id=letter.pk, actor=self.officer)
