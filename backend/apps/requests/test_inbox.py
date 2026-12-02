from django.db import connection
from django.test import TestCase
from django.test.utils import CaptureQueriesContext
from rest_framework.test import APIClient

from apps.audit.models import AuditLog
from apps.authorization.models import Role
from apps.organisation import memberships
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation import services as organisation_services
from apps.organisation.models import MembershipType
from apps.workflow.services.runtime import take_action

from .models import AdministrativeRequest as AdministrativeRequestRows
from .tests import SETUP, A, RequestsWorld

TASKS = "/api/workflow/tasks/"


class InboxTests(RequestsWorld, TestCase):
    """صندوق المعالج: ملخص كل طلب باستعلامات ثابتة، بلا مهام البداية، وأعلام الإحالة والإلغاء من المحرك."""

    def setUp(self):
        self.make_world()
        self.employee.profile.display_name = "موظف المالية"
        self.employee.profile.save(update_fields=["display_name"])

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def inbox(self, account):
        return self.client_for(account).get(TASKS, {"inbox": "true"}).json()["results"]

    def test_the_head_sees_each_request_summarised_at_a_fixed_cost(self):
        row, _instance = self.submit(title="إجازة")
        client = self.client_for(self.head)
        with CaptureQueriesContext(connection) as one:
            listed = client.get(TASKS, {"inbox": "true"}).json()["results"]
        self.assertEqual(len(listed), 1)
        self.assertEqual(listed[0]["subject"]["title"], "إجازة")
        self.assertEqual(listed[0]["subject"]["requester"], "موظف المالية")
        self.assertEqual(listed[0]["run"]["subject_id"], row.pk)
        for index in range(3):
            self.submit(title=f"طلب {index}")
        with CaptureQueriesContext(connection) as four:
            self.assertEqual(len(client.get(TASKS, {"inbox": "true"}).json()["results"]), 4)
        self.assertEqual(len(four.captured_queries), len(one.captured_queries))

    def test_the_requester_inbox_holds_neither_their_review_nor_their_returned_request(self):
        _row, instance = self.submit()
        self.assertEqual(self.inbox(self.employee), [])
        take_action(task=self.review_task(instance), action=A.RETURN, actor=self.head, comment="عدّل")
        self.assertEqual(self.inbox(self.employee), [])
        self.assertEqual(self.inbox(self.head), [])
        # من دون inbox تبقى القائمة كما كانت: مهمة البداية المسندة إليه.
        self.assertEqual(len(self.client_for(self.employee).get(TASKS).json()["results"]), 1)

    def test_reassign_and_cancel_flags_come_from_the_engine(self):
        _row, instance = self.submit()
        task = self.review_task(instance)
        body = self.client_for(self.head).get(f"{TASKS}{task.pk}/").json()
        self.assertEqual((body["can_act"], body["can_reassign"], body["can_cancel"]), (True, False, False))
        mover = self.role("mover", ["workflow.reassign_task"])
        self.grant(self.head, mover, "SUBTREE", organisation_unit=self.college)
        canceller = self.role("canceller", ["workflow.cancel_instance"])
        # المعاملة بلا وحدة في المحرك: الإلغاء لا يغطيه نطاق وحدة، بل «عام» فقط.
        self.grant(self.head, canceller, "SUBTREE", organisation_unit=self.college)
        body = self.client_for(self.head).get(f"{TASKS}{task.pk}/").json()
        self.assertEqual((body["can_reassign"], body["can_cancel"]), (True, False))
        self.grant(self.head, canceller, "GLOBAL")
        self.assertEqual(self.client_for(self.head).get(f"{TASKS}{task.pk}/").json()["can_cancel"], True)
        self.assertEqual(self.client_for(self.root_user).get(f"{TASKS}{task.pk}/").json()["can_reassign"], True)

    def test_a_reassignment_needs_a_reason_moves_the_task_and_the_old_handler_loses_sight(self):
        row, instance = self.submit()
        task = self.review_task(instance)
        other = organisation_services.create_position(code="finance-deputy", name_en="Deputy", unit=self.finance)
        seated(actor=SETUP, profile=self.colleague.profile, position=other, start_date=self.since)
        root = self.client_for(self.root_user)
        self.assertEqual(root.post(f"{TASKS}{task.pk}/reassign/", {"position": other.pk}, format="json").status_code, 400)
        moved = root.post(f"{TASKS}{task.pk}/reassign/", {"position": other.pk, "reason": "اختصاص"}, format="json")
        self.assertEqual(moved.status_code, 200, moved.content)
        self.assertTrue(AuditLog.objects.filter(actor=self.root_user, action=AuditLog.Action.UPDATE).exists())
        self.assertEqual(self.client_for(self.head).get(f"/api/requests/{row.pk}/").status_code, 404)
        self.assertEqual([item["subject"]["title"] for item in self.inbox(self.colleague)], ["طلب"])
        self.assertEqual(self.inbox(self.head), [])

    def test_reject_or_return_without_a_comment_is_refused_and_changes_nothing(self):
        _row, instance = self.submit()
        task = self.review_task(instance)
        client = self.client_for(self.head)
        for action in ("REJECT", "RETURN"):
            self.assertEqual(client.post(f"{TASKS}{task.pk}/act/", {"action": action}, format="json").status_code, 400)
        instance.refresh_from_db()
        self.assertEqual(instance.status, "ACTIVE")
        done = client.post(f"{TASKS}{task.pk}/act/", {"action": "REJECT", "comment": "غير مستوفٍ"}, format="json")
        self.assertEqual(done.status_code, 200, done.content)
        instance.refresh_from_db()
        self.assertEqual(instance.status, "REJECTED")

    def test_the_requester_acting_directly_on_their_review_is_refused(self):
        extra = MembershipType.objects.create(code="extra", name_en="Additional")
        memberships.add_membership(actor=SETUP, profile=self.colleague.profile, organisation_unit=self.finance,
                                   membership_type=extra, start_date=self.since)
        self.grant(self.employee, Role.objects.get(code="handler"), "UNIT", organisation_unit=self.finance)
        _row, instance = self.submit()
        task = self.review_task(instance)
        response = self.client_for(self.employee).post(f"{TASKS}{task.pk}/act/", {"action": "APPROVE"}, format="json")
        self.assertIn(response.status_code, (403, 404))
        instance.refresh_from_db()
        self.assertEqual(instance.status, "ACTIVE")


class StatsTests(RequestsWorld, TestCase):
    """أعداد دوائر الإحصاء تُحسب على كل السجلات لا على الصفحة."""

    def setUp(self):
        self.make_world()

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def test_request_stats_count_every_stage(self):
        from . import services

        for _ in range(3):
            self.submit()
        rows = list(AdministrativeRequestRows.objects.filter(requester=self.employee.profile).order_by("pk"))
        instances = [services.instance_of(row) for row in rows]
        take_action(task=self.review_task(instances[0]), action=A.APPROVE, actor=self.head)
        take_action(task=self.review_task(instances[1]), action=A.RETURN, actor=self.head, comment="عدّل")
        body = self.client_for(self.employee).get("/api/requests/", {"page_size": 1}).json()
        self.assertEqual(len(body["results"]), 1)
        self.assertEqual(body["stats"], {"total": 3, "in_progress": 1, "returned": 1, "approved": 1, "rejected": 0, "withdrawn": 0})
        self.assertIn("created_at", body["results"][0])

    def test_inbox_stats_cover_every_task(self):
        import datetime

        from django.utils import timezone

        from unittest import mock

        for _ in range(3):
            self.submit()
        body = self.client_for(self.head).get(TASKS, {"inbox": "true", "page_size": 1}).json()
        self.assertEqual(body["stats"], {"total": 3, "overdue": 0, "blocked": 0})
        # مهام المراجعة استحقاقها 5 أيام: بعد 6 أيام كلها متأخرة.
        later = timezone.now() + datetime.timedelta(days=6)
        with mock.patch("apps.workflow.views.timezone.now", return_value=later):
            body = self.client_for(self.head).get(TASKS, {"inbox": "true", "page_size": 1}).json()
        self.assertEqual(body["stats"], {"total": 3, "overdue": 3, "blocked": 0})
        self.assertNotIn("stats", self.client_for(self.head).get(TASKS).json())
