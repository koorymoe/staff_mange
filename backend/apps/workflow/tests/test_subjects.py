from django.core.exceptions import ImproperlyConfigured, ValidationError
from django.test import TestCase
from rest_framework.test import APIClient

from apps.profile.models import Profile
from apps.organisation.models import Position

from .. import subjects
from ..models import AssignmentStrategy, StepType, WorkflowInstance
from ..services.publishing import publish_definition
from ..services.runtime import start_workflow, take_action
from ..subjects import ONE_ACTIVE_RUN, Subject, register_subject, unregister_subject
from .fixtures import definition, step, transition
from .test_runtime import RuntimeFixture
from .world import SETUP, A


class ProfileSubject(Subject):
    def owner_profile_id(self, profile):
        return profile.pk

    def describe(self, profile):
        return {"has_display_name": bool(profile.display_name)}


PROFILE = ProfileSubject(key="profile.profile", label="Profile", model="profile.Profile")
POSITION = Subject(key="organisation.position", label="Position", model="organisation.Position", unit_field="unit",
                   live_field="is_active", duplicate_policy=ONE_ACTIVE_RUN)


class RegistrationTests(TestCase):
    def test_a_well_formed_adapter_registers_once_and_again_only_identically(self):
        register_subject(PROFILE)
        self.addCleanup(unregister_subject, PROFILE.key)
        self.assertIs(register_subject(PROFILE), PROFILE)
        self.assertIn("profile.profile", subjects.registered_subjects())
        with self.assertRaises(ImproperlyConfigured):
            register_subject(Subject(key="profile.profile", label="Another", model="profile.Profile"))

    def test_malformed_adapters_are_refused_at_registration(self):
        cases = (
            Subject(key="Profile.Profile", label="x", model="profile.Profile"),
            Subject(key="accounts.user", label="x", model="profile.Profile"),
            Subject(key="accounts.nothing", label="x", model="accounts.Nothing"),
            Subject(key="profile.profile", label="x", model="profile.Profile", owner_profile_field="missing"),
            Subject(key="profile.profile", label="x", model="profile.Profile", owner_profile_field="user"),
            Subject(key="organisation.position", label="x", model="organisation.Position", unit_field="parent"),
            Subject(key="organisation.position", label="x", model="organisation.Position", live_field="code"),
            Subject(key="profile.profile", label="x", model="profile.Profile", duplicate_policy="SOMETIMES"),
        )
        for subject in cases:
            with self.subTest(subject=subject), self.assertRaises(ImproperlyConfigured):
                register_subject(subject)
        self.assertNotIn("profile.profile", subjects.registered_subjects())

    def test_the_engine_names_no_subject_of_its_own(self):
        import pathlib

        root = pathlib.Path(subjects.__file__).resolve().parent
        for path in root.rglob("*.py"):
            if "tests" in path.parts or "migrations" in path.parts:
                continue
            with self.subTest(path=path.name):
                self.assertNotIn("document.document", path.read_text(encoding="utf-8"))
                self.assertNotIn("apps.document", path.read_text(encoding="utf-8"))


class UnregisteredTypeTests(RuntimeFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_no_definition_or_run_of_an_unregistered_type_is_written(self):
        with self.assertRaisesMessage(ValidationError, "not registered"):
            definition(code="nope", subject_type="accounts.user")
        run = WorkflowInstance(definition=self.flow, workflow_code=self.flow.code, subject_type="accounts.user", subject_id=1,
                               started_by=self.student, started_at=self.flow.activated_at)
        with self.assertRaisesMessage(ValidationError, "not registered"):
            run.save()

    def test_a_type_unregistered_after_publication_takes_no_new_run_and_its_runs_go_on(self):
        register_subject(PROFILE)
        self.addCleanup(unregister_subject, PROFILE.key)
        flow = self.profile_flow()
        run = start_workflow(definition=flow, subject_id=self.student.profile.pk, actor=self.student)
        unregister_subject(PROFILE.key)
        with self.assertRaisesMessage(ValidationError, "not registered"):
            start_workflow(definition=flow, subject_id=self.outsider.profile.pk, actor=SETUP)
        take_action(task=self.only_task(run), action=A.SUBMIT, actor=self.student)
        take_action(task=self.only_task(run), action=A.APPROVE, actor=self.dean_user)
        run.refresh_from_db()
        self.assertEqual(run.status, "COMPLETED")

    def profile_flow(self):
        return self.review_flow(code="profile-review", subject_type=PROFILE.key)


class ExperimentalSubjectTests(RuntimeFixture, TestCase):

    def setUp(self):
        self.make_world()
        register_subject(PROFILE)
        self.addCleanup(unregister_subject, PROFILE.key)
        self.flow = self.review_flow(code="profile-review", subject_type=PROFILE.key)

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def test_from_registration_to_a_finished_run_through_the_api(self):
        student = self.client_for(self.student)
        offered = student.get("/api/workflow/definitions/startable/", {"subject_type": PROFILE.key}).json()
        self.assertEqual([row["id"] for row in offered], [self.flow.pk])
        started = student.post("/api/workflow/runs/", {"definition": self.flow.pk, "subject_id": self.student.profile.pk}, format="json")
        self.assertEqual(started.status_code, 201, started.content)
        run_id = started.json()["id"]
        run = WorkflowInstance.objects.get(pk=run_id)
        self.assertEqual((run.subject_type, run.subject_owner_id), ("profile.profile", self.student.profile.pk))
        detail = student.get(f"/api/workflow/runs/{run_id}/").json()
        self.assertEqual(detail["subject"], {"has_display_name": False})
        submit = student.get("/api/workflow/tasks/").json()["results"][0]
        self.assertEqual(student.post(f"/api/workflow/tasks/{submit['id']}/act/", {"action": "SUBMIT"}, format="json").status_code, 200)
        dean = self.client_for(self.dean_user)
        review = dean.get("/api/workflow/tasks/").json()["results"][0]
        done = dean.post(f"/api/workflow/tasks/{review['id']}/act/", {"action": "APPROVE"}, format="json")
        self.assertEqual((done.status_code, done.json()["status"]), (200, "COMPLETED"))

    def test_its_owner_is_the_adapters_answer(self):
        response = self.client_for(self.student).post(
            "/api/workflow/runs/", {"definition": self.flow.pk, "subject_id": self.outsider.profile.pk}, format="json")
        self.assertEqual(response.status_code, 403)


class SubjectUnitAndPolicyTests(RuntimeFixture, TestCase):

    def setUp(self):
        self.make_world()
        register_subject(POSITION)
        self.addCleanup(unregister_subject, POSITION.key)
        self.grant(self.registrar, ["workflow.start", "workflow.view"], "GLOBAL", code="position-office")
        self.grant(self.registrar, ["workflow.act"], "SELF", code="own-tasks")
        self.position = Position.objects.get(pk=self.dean.pk)

    def unit_flow(self, code):
        flow = definition(code=code, subject_type=POSITION.key)
        start = step(flow, "submitted", StepType.START)
        review = step(flow, "review", StepType.REVIEW, assignment_strategy=AssignmentStrategy.SUBJECT_UNIT)
        done = step(flow, "done", StepType.END)
        transition(start, review, A.SUBMIT)
        transition(review, done, A.APPROVE)
        return publish_definition(definition=flow, actor=self.root_user)

    def test_a_subject_unit_step_opens_at_the_subjects_unit_and_is_acted_on_there(self):
        run = start_workflow(definition=self.unit_flow("position-review"), subject_id=self.position.pk, actor=self.registrar)
        take_action(task=self.only_task(run), action=A.SUBMIT, actor=self.registrar)
        review = self.only_task(run)
        self.assertEqual((review.assignment_strategy, review.assigned_unit_id, review.status), ("SUBJECT_UNIT", self.college.pk, "OPEN"))
        take_action(task=review, action=A.APPROVE, actor=self.dean_user)
        run.refresh_from_db()
        self.assertEqual(run.status, "COMPLETED")

    def test_one_active_run_of_any_workflow_at_a_time(self):
        first, second = self.unit_flow("position-review"), self.unit_flow("position-audit")
        run = start_workflow(definition=first, subject_id=self.position.pk, actor=self.registrar)
        with self.assertRaises(ValidationError) as caught:
            start_workflow(definition=second, subject_id=self.position.pk, actor=self.registrar)
        self.assertEqual(caught.exception.error_list[0].code, "already_running")
        take_action(task=self.only_task(run), action=A.SUBMIT, actor=self.registrar)
        take_action(task=self.only_task(run), action=A.APPROVE, actor=self.dean_user)
        self.assertTrue(start_workflow(definition=second, subject_id=self.position.pk, actor=self.registrar).is_active)

    def test_the_document_type_allows_one_run_of_each_workflow(self):
        other = self.review_flow(code="document-archive-check")
        self.start()
        self.assertTrue(start_workflow(definition=other, subject_id=self.document.pk, actor=self.student).is_active)

    def test_an_inactive_subject_takes_no_run(self):
        Position.objects.filter(pk=self.position.pk).update(is_active=False)
        with self.assertRaisesMessage(ValidationError, "no longer active"):
            start_workflow(definition=self.unit_flow("position-review"), subject_id=self.position.pk, actor=self.registrar)

    def test_a_document_runs_summary_shows_its_kind_and_status_never_its_data(self):
        run = self.start()
        client = APIClient()
        client.force_authenticate(self.student)
        summary = client.get(f"/api/workflow/runs/{run.pk}/").json()["subject"]
        self.assertEqual(set(summary), {"document_type", "verification_status", "is_active"})
        self.assertEqual(summary["document_type"]["code"], "certificate")
        for hidden in ("document_number", "file", "issuing_authority", "profile"):
            self.assertNotIn(hidden, str(summary))
        self.assertIsInstance(Profile.objects.first(), Profile)
