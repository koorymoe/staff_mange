import datetime
import threading
from unittest import mock

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import connection
from django.test import TestCase, TransactionTestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.models import Role
from apps.organisation import memberships
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation import services as organisation_services
from apps.organisation.models import MembershipType, PositionAssignment
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit
from apps.workflow.codes import WORKFLOW_CODES
from apps.workflow.models import AssignmentStrategy, EventType, StepType, TransitionAction, WorkflowInstance
from apps.workflow.services.publishing import publish_definition
from apps.workflow.services.queries import actionable_tasks
from apps.workflow.services.runtime import WITHDRAWN_BY_REQUESTER, reassign_task, take_action
from apps.workflow.tests.fixtures import definition, step, transition
from core.system_actor import system_actor

from . import services
from .models import AdministrativeRequest, RequestType
from .workflow_subject import REQUEST

SETUP = system_actor("requests test setup")
A = TransitionAction
D = datetime.date


class RequestsWorld:
    """كلية ← (المالية، التقنيات). رئيس المالية مكلَّف بمنصبها القيادي؛ موظف ينتمي للمالية؛ «زميل» يملك workflow.act
    بنطاق المالية دون أن يشغل منصبها؛ الأعلى يملك workflow.act بنطاق الكلية وما تحتها."""

    def make_world(self):
        self.root_user = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.version = make_structure_version(make_organisation())
        kind = make_unit_type()
        self.college = unit(self.version, kind, "college", "College", "الكلية")
        self.finance = unit(self.version, kind, "finance", "Finance", "المالية", self.college)
        self.it = unit(self.version, kind, "it", "IT", "التقنيات", self.college)
        self.head_position = organisation_services.create_position(code="finance-head", name_en="Finance head",
                                                                   unit=self.finance, is_leadership=True)
        self.codes = {entry.code: authorization_services.create_permission(actor=SETUP, code=entry.code, name_en=entry.code)
                      for entry in WORKFLOW_CODES}
        self.employee = create_account(username="employee")
        self.head = create_account(username="head")
        self.colleague = create_account(username="colleague")
        self.superior = create_account(username="superior")
        self.outsider = create_account(username="outsider")
        self.since = D.today() - datetime.timedelta(days=30)
        seated(actor=SETUP, profile=self.head.profile, position=self.head_position, start_date=self.since)
        requester = self.role("requester", ["workflow.start", "workflow.act", "workflow.view"])
        for account in (self.employee, self.head, self.colleague, self.superior, self.outsider):
            self.grant(account, requester, "SELF")
        handler = self.role("handler", ["workflow.act"])
        self.grant(self.head, handler, "UNIT", organisation_unit=self.finance)
        self.grant(self.colleague, handler, "UNIT", organisation_unit=self.finance)
        self.grant(self.superior, handler, "SUBTREE", organisation_unit=self.college)
        primary = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True)
        memberships.add_membership(actor=SETUP, profile=self.employee.profile, organisation_unit=self.finance,
                                   membership_type=primary, start_date=self.since)
        self.flow = self.request_flow()
        self.kind = RequestType.objects.create(code="general", name_en="General request", name_ar="طلب إداري عام",
                                               workflow_code=self.flow.code)

    def role(self, code, codes):
        role = authorization_services.create_role(actor=SETUP, code=code, name_en=code)
        for name in codes:
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes[name])
        return role

    def grant(self, account, role, scope_type, **anchor):
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope, valid_from=self.since)

    def request_flow(self):
        flow = definition(code="general-request", subject_type=REQUEST.key)
        submitted = step(flow, "submitted", StepType.START)
        review = step(flow, "review", StepType.APPROVAL, assignment_strategy=AssignmentStrategy.SUBJECT_UNIT_HEAD, due_days=5)
        approved, rejected, withdrawn = (step(flow, code, StepType.END) for code in ("approved", "rejected", "withdrawn"))
        transition(submitted, review, A.SUBMIT)
        transition(submitted, withdrawn, A.CANCEL)
        transition(review, approved, A.APPROVE)
        transition(review, rejected, A.REJECT, requires_comment=True)
        transition(review, submitted, A.RETURN, requires_comment=True)
        return publish_definition(definition=flow, actor=self.root_user)

    def submit(self, account=None, where=None, **extra):
        return services.submit_request(actor=account or self.employee, organisation_unit=where or self.finance,
                                       request_type=self.kind, title=extra.pop("title", "طلب"), body=extra.pop("body", "نص"), **extra)

    def review_task(self, instance):
        return instance.tasks.get(status="OPEN", step__code="review")

    def nothing_written(self):
        return not AdministrativeRequest.objects.exists() and not WorkflowInstance.objects.exists()


class SubmitTests(RequestsWorld, TestCase):
    def setUp(self):
        self.make_world()

    def test_a_request_reaches_the_head_of_the_chosen_unit_with_its_state_from_the_workflow(self):
        row, instance = self.submit()
        task = self.review_task(instance)
        self.assertEqual((task.assigned_position_id, task.assigned_unit_id), (self.head_position.pk, self.finance.pk))
        self.assertEqual(task.assigned_position_name, "Finance head")
        self.assertEqual(services.instance_of(row).status, "ACTIVE")
        self.assertFalse(hasattr(row, "status"))

    def test_a_unit_outside_ones_memberships_or_no_membership_is_refused_and_nothing_is_written(self):
        with self.assertRaises(ValidationError):
            self.submit(where=self.it)
        with self.assertRaises(ValidationError):
            self.submit(account=self.outsider)
        self.assertTrue(self.nothing_written())

    def test_no_valid_route_no_request(self):
        PositionAssignment.objects.filter(profile=self.head.profile).update(end_date=D.today() - datetime.timedelta(days=1))
        with self.assertRaises(ValidationError):
            self.submit()
        organisation_services.create_position(code="second-head", name_en="Second", unit=self.finance, is_leadership=True)
        with self.assertRaises(ValidationError):
            self.submit()
        self.kind.workflow_code = "no-such-flow"
        self.kind.save()
        with self.assertRaises(ValidationError):
            self.submit()
        self.assertTrue(self.nothing_written())

    def test_without_workflow_start_nothing_is_written(self):
        self.codes["workflow.start"].role_permissions.update(is_active=False)
        with self.assertRaises(PermissionDenied):
            self.submit()
        self.assertTrue(self.nothing_written())

    def test_a_failure_after_the_request_is_written_leaves_no_partial_records(self):
        with mock.patch("apps.requests.services.take_action", side_effect=RuntimeError("boom")):
            with self.assertRaises(RuntimeError):
                self.submit()
        self.assertTrue(self.nothing_written())
        self.assertFalse(WorkflowInstance.objects.filter(subject_type=REQUEST.key).exists())


class SelfHandlingTests(RequestsWorld, TestCase):
    """لا يعالج أحد طلبه بنفسه: شاغل المقعد القيادي الفعلي للوحدة (الأصيل أو الوكيل) لا يقدّم عليها."""

    def setUp(self):
        self.make_world()
        extra = MembershipType.objects.create(code="extra", name_en="Additional")
        for account in (self.head, self.colleague):
            memberships.add_membership(actor=SETUP, profile=account.profile, organisation_unit=self.finance,
                                       membership_type=extra, start_date=self.since)
        memberships.add_membership(actor=SETUP, profile=self.head.profile, organisation_unit=self.it,
                                   membership_type=extra, start_date=self.since)
        it_head = organisation_services.create_position(code="it-head", name_en="IT head", unit=self.it, is_leadership=True)
        seated(actor=SETUP, profile=self.outsider.profile, position=it_head, start_date=self.since)

    def nothing_at_all(self):
        from apps.audit.models import AuditLog
        from apps.workflow.models import WorkflowEvent

        return (self.nothing_written() and not WorkflowEvent.objects.exists()
                and not AuditLog.objects.filter(target_content_type__model="administrativerequest").exists())

    def test_the_head_cannot_submit_to_the_unit_they_head_and_nothing_is_written(self):
        with self.assertRaises(ValidationError) as refused:
            self.submit(account=self.head)
        self.assertIn("organisation_unit", refused.exception.message_dict)
        self.assertTrue(self.nothing_at_all())

    def test_the_head_may_submit_to_another_of_their_units_with_its_own_head(self):
        row, instance = self.submit(account=self.head, where=self.it)
        self.assertEqual(self.review_task(instance).assigned_unit, self.it)
        self.assertEqual(row.requester, self.head.profile)

    def test_an_acting_holder_cannot_submit_to_the_unit_they_act_for_and_nothing_is_written(self):
        seated(actor=SETUP, profile=self.colleague.profile, position=self.head_position,
                                              start_date=self.since, assignment_type=PositionAssignment.Type.ACTING)
        with self.assertRaises(ValidationError):
            self.submit(account=self.colleague)
        self.assertTrue(self.nothing_at_all())

    def test_a_regular_holder_suspended_by_an_acting_one_is_still_refused(self):
        seated(actor=SETUP, profile=self.colleague.profile, position=self.head_position,
                                              start_date=self.since, assignment_type=PositionAssignment.Type.ACTING)
        with self.assertRaises(ValidationError):
            self.submit(account=self.head)
        self.assertTrue(self.nothing_at_all())

    def test_a_requester_who_became_the_head_cannot_resubmit_to_themselves(self):
        row, instance = self.submit()
        take_action(task=self.review_task(instance), action=A.RETURN, actor=self.head, comment="عدّل")
        seated(actor=SETUP, profile=self.employee.profile, position=self.head_position,
                                              start_date=self.since, assignment_type=PositionAssignment.Type.ACTING)
        events = instance.events.count()
        with self.assertRaises(ValidationError):
            services.resubmit_request(actor=self.employee, request_row=row, body="معدّل")
        row.refresh_from_db()
        self.assertEqual(row.body, "نص")
        self.assertEqual(instance.events.count(), events)
        self.assertTrue(instance.tasks.filter(status="OPEN", step__code="submitted").exists())


class HandlingTests(RequestsWorld, TestCase):
    def setUp(self):
        self.make_world()
        self.row, self.instance = self.submit()

    def test_only_the_head_handles_not_a_colleague_with_workflow_act_nor_a_superior(self):
        task = self.review_task(self.instance)
        for account in (self.colleague, self.superior):
            with self.assertRaises(PermissionDenied):
                take_action(task=task, action=A.APPROVE, actor=account)
        take_action(task=task, action=A.APPROVE, actor=self.head)
        self.instance.refresh_from_db()
        self.assertEqual(self.instance.status, "COMPLETED")

    def test_an_acting_holder_handles_instead_of_the_regular_one(self):
        seated(actor=SETUP, profile=self.colleague.profile, position=self.head_position,
                                              start_date=self.since, assignment_type=PositionAssignment.Type.ACTING)
        task = self.review_task(self.instance)
        with self.assertRaises(PermissionDenied):
            take_action(task=task, action=A.APPROVE, actor=self.head)
        take_action(task=task, action=A.APPROVE, actor=self.colleague)

    def test_return_edit_resubmit_keeps_the_history(self):
        with self.assertRaises(ValidationError):
            take_action(task=self.review_task(self.instance), action=A.RETURN, actor=self.head)
        take_action(task=self.review_task(self.instance), action=A.RETURN, actor=self.head, comment="أضف التفاصيل")
        with self.assertRaises(PermissionDenied):
            services.resubmit_request(actor=self.colleague, request_row=self.row, body="x")
        services.resubmit_request(actor=self.employee, request_row=self.row, body="نص مع التفاصيل")
        self.row.refresh_from_db()
        self.assertEqual(self.row.body, "نص مع التفاصيل")
        with self.assertRaises(ValidationError):
            services.resubmit_request(actor=self.employee, request_row=self.row)
        actions = list(self.instance.events.filter(event_type=EventType.ACTION_TAKEN).values_list("action", flat=True))
        self.assertEqual(actions, ["SUBMIT", "RETURN", "SUBMIT"])
        take_action(task=self.review_task(self.instance), action=A.APPROVE, actor=self.head)

    def test_a_head_gone_after_a_return_refuses_the_resubmission_and_leaves_it_with_the_requester(self):
        take_action(task=self.review_task(self.instance), action=A.RETURN, actor=self.head, comment="عدّل")
        organisation_services.create_position(code="co-head", name_en="Co-head", unit=self.finance, is_leadership=True)
        with self.assertRaises(ValidationError):
            services.resubmit_request(actor=self.employee, request_row=self.row, body="معدّل")
        self.row.refresh_from_db()
        self.assertEqual(self.row.body, "نص")
        self.assertTrue(self.instance.tasks.filter(status="OPEN", step__code="submitted").exists())
        self.assertFalse(self.instance.tasks.filter(status="BLOCKED").exists())

    def test_reject_ends_it_and_a_new_request_may_follow_it(self):
        take_action(task=self.review_task(self.instance), action=A.REJECT, actor=self.head, comment="غير مستوفٍ")
        self.instance.refresh_from_db()
        self.assertEqual(self.instance.status, "REJECTED")
        follow, _instance = self.submit(previous=self.row)
        self.assertEqual(follow.previous, self.row)
        other, _other = self.submit()
        with self.assertRaises(ValidationError):
            self.submit(account=self.head, previous=other)


class WithdrawTests(RequestsWorld, TestCase):
    def setUp(self):
        self.make_world()
        self.row, self.instance = self.submit()

    def test_the_requester_withdraws_before_any_work_and_is_the_one_recorded(self):
        services.withdraw_request(actor=self.employee, request_row=self.row)
        self.instance.refresh_from_db()
        self.assertEqual((self.instance.status, self.instance.cancelled_by, self.instance.cancel_reason),
                         ("CANCELLED", self.employee, WITHDRAWN_BY_REQUESTER))
        finished = self.instance.events.get(event_type=EventType.FINISHED)
        self.assertEqual((finished.actor, finished.comment), (self.employee, WITHDRAWN_BY_REQUESTER))

    def test_a_given_reason_is_kept(self):
        services.withdraw_request(actor=self.employee, request_row=self.row, reason="لم أعد بحاجة إليه")
        self.instance.refresh_from_db()
        self.assertEqual(self.instance.cancel_reason, "لم أعد بحاجة إليه")

    def test_nobody_else_withdraws(self):
        with self.assertRaises(PermissionDenied):
            services.withdraw_request(actor=self.head, request_row=self.row)

    def test_no_withdrawal_once_the_handler_has_acted_or_the_task_was_moved(self):
        take_action(task=self.review_task(self.instance), action=A.RETURN, actor=self.head, comment="عدّل")
        with self.assertRaises(ValidationError):
            services.withdraw_request(actor=self.employee, request_row=self.row)
        services.resubmit_request(actor=self.employee, request_row=self.row)
        services.withdraw_request(actor=self.employee, request_row=self.row)

    def test_no_withdrawal_after_an_administrative_move(self):
        cancel = authorization_services.create_role(actor=SETUP, code="mover", name_en="Mover")
        authorization_services.grant_role_permission(actor=SETUP, role=cancel, permission=self.codes["workflow.reassign_task"])
        self.grant(self.superior, cancel, "SUBTREE", organisation_unit=self.college)
        reassign_task(task=self.review_task(self.instance), actor=self.superior, reason="نقل إلى الوحدة", unit=self.finance)
        with self.assertRaises(ValidationError):
            services.withdraw_request(actor=self.employee, request_row=self.row)


class OwnRunAtActionTests(RequestsWorld, TestCase):
    """المنع عند التنفيذ في المحرك نفسه: من صار شاغل المقعد بعد وصول طلبه لا يعالجه، بأي مسار يصل إلى take_action."""

    def setUp(self):
        self.make_world()
        self.row, self.instance = self.submit()
        self.task = self.review_task(self.instance)
        self.grant(self.employee, Role.objects.get(code="handler"), "UNIT", organisation_unit=self.finance)

    def seat_employee(self, acting=True):
        if not acting:
            PositionAssignment.objects.filter(profile=self.head.profile).update(end_date=D.today() - datetime.timedelta(days=1))
        kind = PositionAssignment.Type.ACTING if acting else PositionAssignment.Type.REGULAR
        seated(actor=SETUP, profile=self.employee.profile, position=self.head_position,
                                              start_date=D.today(), assignment_type=kind)

    def snapshot(self):
        self.instance.refresh_from_db()
        self.task.refresh_from_db()
        return (self.instance.status, self.task.status, self.instance.events.count(),
                list(self.instance.events.filter(event_type=EventType.ACTION_TAKEN).values_list("action", flat=True)))

    def assert_refused_without_change(self, account, reason):
        before = self.snapshot()
        denials = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).count()
        updates = AuditLog.objects.filter(action=AuditLog.Action.UPDATE).count()
        with self.assertRaises(PermissionDenied):
            take_action(task=self.task, action=A.APPROVE, actor=account)
        self.assertEqual(self.snapshot(), before)
        self.assertEqual(before[:2], ("ACTIVE", "OPEN"))
        self.assertEqual(before[3], ["SUBMIT"])
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.UPDATE).count(), updates)
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).count(), denials + 1)
        denial = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).order_by("-pk").first()
        self.assertEqual((denial.actor, denial.changes.get("reason")), (account, reason))

    def test_a_requester_who_becomes_the_regular_head_after_submission_cannot_handle_it(self):
        self.seat_employee(acting=False)
        self.assert_refused_without_change(self.employee, "OWN_RUN")

    def test_a_requester_who_becomes_the_acting_head_cannot_handle_it(self):
        self.seat_employee()
        self.assert_refused_without_change(self.employee, "OWN_RUN")

    def test_the_regular_head_suspended_by_the_requesters_acting_seat_is_still_refused(self):
        self.seat_employee()
        self.assert_refused_without_change(self.head, "NOT_SEAT_HOLDER")

    def test_the_inbox_does_not_offer_the_requester_their_own_review(self):
        self.seat_employee()
        self.assertNotIn(self.task.pk, list(actionable_tasks(self.employee).values_list("pk", flat=True)))

    def test_the_new_head_still_handles_other_peoples_requests(self):
        extra = MembershipType.objects.create(code="extra", name_en="Additional")
        memberships.add_membership(actor=SETUP, profile=self.colleague.profile, organisation_unit=self.finance,
                                   membership_type=extra, start_date=self.since)
        self.seat_employee()
        _row, other = self.submit(account=self.colleague)
        task = self.review_task(other)
        self.assertIn(task.pk, list(actionable_tasks(self.employee).values_list("pk", flat=True)))
        take_action(task=task, action=A.APPROVE, actor=self.employee)
        other.refresh_from_db()
        self.assertEqual(other.status, "COMPLETED")

    def test_the_requester_still_acts_on_their_own_start_task_after_a_return(self):
        take_action(task=self.task, action=A.RETURN, actor=self.head, comment="عدّل")
        services.resubmit_request(actor=self.employee, request_row=self.row, body="معدّل")
        self.instance.refresh_from_db()
        self.assertEqual(self.instance.status, "ACTIVE")
        self.assertTrue(self.instance.tasks.filter(status="OPEN", step__code="review").exists())


class WithdrawRefusalAuditTests(RequestsWorld, TestCase):
    def setUp(self):
        self.make_world()
        self.row, self.instance = self.submit()

    def test_a_refused_withdrawal_is_audited_changes_nothing_and_the_owner_still_withdraws(self):
        events = self.instance.events.count()
        updates = AuditLog.objects.filter(action=AuditLog.Action.UPDATE).count()
        with self.assertRaises(PermissionDenied):
            services.withdraw_request(actor=self.head, request_row=self.row)
        self.instance.refresh_from_db()
        self.assertEqual((self.instance.status, self.instance.cancelled_by_id), ("ACTIVE", None))
        self.assertEqual(self.instance.events.count(), events)
        self.assertTrue(self.instance.tasks.filter(status="OPEN", step__code="review").exists())
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.UPDATE).count(), updates)
        denial = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).order_by("-pk").first()
        self.assertEqual(denial.actor, self.head)
        self.assertEqual(denial.changes, {"code": "workflow.cancel_instance", "outcome": "DENY", "reason": "NOT_STARTER"})
        services.withdraw_request(actor=self.employee, request_row=self.row)
        self.instance.refresh_from_db()
        self.assertEqual(self.instance.status, "CANCELLED")

    def test_the_handler_sees_it_but_a_withdraw_through_the_api_is_403_and_audited(self):
        client = APIClient()
        client.force_authenticate(self.head)
        response = client.post(f"/api/requests/{self.row.pk}/withdraw/", {}, format="json")
        self.assertEqual(response.status_code, 403, response.content)
        self.assertNotIn(self.row.title, response.content.decode())
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=self.head).exists())

    def test_an_invisible_request_gives_404_and_reveals_nothing(self):
        client = APIClient()
        client.force_authenticate(self.outsider)
        response = client.post(f"/api/requests/{self.row.pk}/withdraw/", {}, format="json")
        self.assertEqual(response.status_code, 404)
        self.assertNotIn(self.row.title, response.content.decode())
        self.instance.refresh_from_db()
        self.assertEqual(self.instance.status, "ACTIVE")


class VisibilityApiTests(RequestsWorld, TestCase):
    def setUp(self):
        self.make_world()

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def test_submit_list_and_read_through_the_api(self):
        client = self.client_for(self.employee)
        self.assertEqual([row["id"] for row in client.get("/api/requests/units/").json()], [self.finance.pk])
        created = client.post("/api/requests/", {"organisation_unit": self.finance.pk, "request_type": self.kind.pk,
                                                 "title": "إجازة", "body": "أطلب"}, format="json")
        self.assertEqual(created.status_code, 201, created.content)
        body = created.json()
        self.assertEqual(body["status"], "ACTIVE")
        self.assertEqual([event["event"] for event in body["history"]][:2], ["STARTED", "TASK_OPENED"])
        self.assertEqual(client.get("/api/requests/").json()["count"], 1)
        pk = body["id"]
        self.assertEqual(self.client_for(self.head).get(f"/api/requests/{pk}/").status_code, 200)
        for account in (self.colleague, self.superior, self.outsider):
            self.assertEqual(self.client_for(account).get(f"/api/requests/{pk}/").status_code, 404)
        self.assertEqual(self.client_for(self.outsider).post(f"/api/requests/{pk}/withdraw/").status_code, 404)

    def test_errors_come_back_as_400(self):
        client = self.client_for(self.employee)
        bad = client.post("/api/requests/", {"organisation_unit": self.it.pk, "request_type": self.kind.pk,
                                             "title": "x", "body": "y"}, format="json")
        self.assertEqual(bad.status_code, 400)
        self.assertTrue(self.nothing_written())


class WithdrawRaceTests(RequestsWorld, TransactionTestCase):
    """سحب المقدّم وإجراء المعالج في اللحظة نفسها: ينجح واحد فقط، والآخر يُرفض بلا أثر."""

    # كبقية اختبارات التزامن في المشروع: يعيد بيانات الترحيلات بعد الاختبار فلا يُفرغ القاعدة لمن بعده.
    serialized_rollback = True

    def setUp(self):
        self.make_world()

    def test_withdraw_and_approve_at_once_never_both_succeed(self):
        for _attempt in range(3):
            row, instance = self.submit()
            task = self.review_task(instance)
            barrier, outcomes = threading.Barrier(2), {}

            def run(name, call):
                try:
                    barrier.wait(timeout=10)
                    call()
                    outcomes[name] = "ok"
                except (ValidationError, PermissionDenied) as error:
                    outcomes[name] = type(error).__name__
                finally:
                    connection.close()

            workers = [
                threading.Thread(target=run, args=("withdraw", lambda: services.withdraw_request(actor=self.employee, request_row=row))),
                threading.Thread(target=run, args=("approve", lambda: take_action(task=task, action=A.APPROVE, actor=self.head))),
            ]
            for worker in workers:
                worker.start()
            for worker in workers:
                worker.join(timeout=30)
            self.assertEqual(sorted(outcomes.values()).count("ok"), 1, outcomes)
            instance.refresh_from_db()
            self.assertIn(instance.status, ("CANCELLED", "COMPLETED"))
            self.assertEqual(instance.events.filter(event_type=EventType.FINISHED).count(), 1)


class EmployeePageApiTests(RequestsWorld, TestCase):
    """ما تحتاجه صفحة «طلباتي»: قائمة مرقّمة باستعلامات ثابتة، أنواع منشورة فقط، وأعلام تطابق ما يقبله الخادم."""

    def setUp(self):
        self.make_world()
        self.client = APIClient()
        self.client.force_authenticate(self.employee)

    def detail(self, row, account=None):
        client = self.client
        if account is not None:
            client = APIClient()
            client.force_authenticate(account)
        return client.get(f"/api/requests/{row.pk}/").json()

    def test_the_list_is_paginated_newest_first_with_a_fixed_number_of_queries(self):
        self.submit(title="one")
        with self.assertNumQueries(self._list_queries()):
            self.client.get("/api/requests/")
        for index in range(3):
            row, instance = self.submit(title=f"more {index}")
            services.withdraw_request(actor=self.employee, request_row=row)
        with self.assertNumQueries(self._list_queries()):
            body = self.client.get("/api/requests/").json()
        self.assertEqual(body["count"], 4)
        self.assertEqual(body["results"][0]["title"], "more 2")
        self.assertEqual(body["results"][-1]["live_steps"][0]["step"], "review")
        self.assertEqual(self.client.get("/api/requests/", {"page_size": 2}).json()["results"].__len__(), 2)

    def _list_queries(self):
        from django.db import connection
        from django.test.utils import CaptureQueriesContext

        with CaptureQueriesContext(connection) as captured:
            self.client.get("/api/requests/")
        return len(captured.captured_queries)

    def test_only_types_with_a_published_workflow_are_offered(self):
        RequestType.objects.create(code="draft-only", name_en="Draft only", workflow_code="no-such-flow")
        RequestType.objects.create(code="off", name_en="Off", workflow_code=self.flow.code, is_active=False)
        self.assertEqual([row["code"] for row in self.client.get("/api/requests/types/").json()], ["general"])

    def test_flags_follow_what_the_server_accepts_at_each_stage(self):
        row, instance = self.submit()
        body = self.detail(row)
        self.assertEqual((body["can_withdraw"], body["can_resubmit"]), (True, False))
        self.assertEqual(self.detail(row, self.head)["can_withdraw"], False)
        take_action(task=self.review_task(instance), action=A.RETURN, actor=self.head, comment="عدّل")
        body = self.detail(row)
        self.assertEqual((body["can_withdraw"], body["can_resubmit"]), (False, True))
        self.assertEqual(body["live_steps"][0]["step_type"], "START")
        with self.assertRaises(ValidationError):
            services.withdraw_request(actor=self.employee, request_row=row)
        services.resubmit_request(actor=self.employee, request_row=row)
        body = self.detail(row)
        self.assertEqual((body["can_withdraw"], body["can_resubmit"]), (True, False))
        services.withdraw_request(actor=self.employee, request_row=row)
        body = self.detail(row)
        self.assertEqual((body["status"], body["can_withdraw"], body["can_resubmit"]), ("CANCELLED", False, False))

    def test_history_shows_peoples_names_not_usernames(self):
        self.employee.profile.display_name = "موظف المالية"
        self.employee.profile.save(update_fields=["display_name"])
        row, _instance = self.submit()
        actors = {event["actor"] for event in self.detail(row)["history"]}
        self.assertIn("موظف المالية", actors)
        self.assertNotIn("employee", actors)
