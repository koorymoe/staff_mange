from django.db import connection
from django.test.utils import CaptureQueriesContext
from rest_framework.test import APIClient

from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.models import RolePermission

from .. import codes
from ..models import Correspondence, CorrespondenceType
from .base import SETUP, CorrespondenceFixture

BASE, TYPES = "/api/correspondence/letters/", "/api/correspondence/types/"


class CorrespondenceApiTests(CorrespondenceFixture):
    def client_as(self, position_or_user):
        user = position_or_user if hasattr(position_or_user, "username") else self.user_of(position_or_user)
        client = APIClient()
        client.force_authenticate(user)
        return client

    def post_send(self, sender, target, client=None, **extra):
        payload = {"sender_position": sender.pk, "target_position": target.pk, "subject": "S", "body": "B", **extra}
        return (client or self.client_as(sender)).post(BASE, payload, format="json")

    def test_anonymous_is_refused(self):
        letter = self.send(self.lab_staff, self.cs_head)
        anonymous = APIClient()
        for method, path in (("get", BASE), ("post", BASE), ("get", f"{BASE}{letter.pk}/"), ("post", f"{BASE}{letter.pk}/forward/"),
                             ("post", f"{BASE}{letter.pk}/return/"), ("post", f"{BASE}{letter.pk}/close/"), ("get", TYPES)):
            with self.subTest(path=path):
                self.assertEqual(getattr(anonymous, method)(path, {}, format="json").status_code, 401)

    def test_send_returns_201_with_the_route(self):
        response = self.post_send(self.lab_staff, self.civil_staff)
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual((response.data["status"], response.data["current_recipient_position"]), ("IN_TRANSIT", self.civil_head.pk))
        self.assertEqual([step["action"] for step in response.data["route_steps"]], ["SEND"])

    def test_send_validation(self):
        client = self.client_as(self.lab_staff)
        self.assertEqual(client.post(BASE, {"subject": "S"}, format="json").status_code, 400)
        same = self.post_send(self.cs_head, self.cs_head)
        self.assertEqual((same.status_code, same.data.get("code")), (400, "same_position"))
        vacant = self.new_position("vacant", self.civil, self.civil_head)
        self.assertEqual(self.post_send(self.cs_staff, vacant).data.get("code"), "vacant_position")
        for payload in ({"sender_position": 999999}, {"target_position": 999999}, {"correspondence_type": 999999}, {"subject": "x" * 256}):
            with self.subTest(payload=payload):
                base = {"sender_position": self.lab_staff.pk, "target_position": self.cs_head.pk, "subject": "S", "body": "B"}
                self.assertEqual(client.post(BASE, {**base, **payload}, format="json").status_code, 400)
        self.assertFalse(Correspondence.objects.exists())

    def test_send_from_a_position_not_held_is_403_and_audited(self):
        response = self.post_send(self.cs_head, self.lab_staff, client=self.client_as(self.lab_staff))
        self.assertEqual(response.status_code, 403)
        self.assertFalse(Correspondence.objects.exists())
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).count(), 1)

    def test_the_inbox_is_the_current_recipients_only(self):
        letter = self.send(self.lab_staff, self.civil_staff)
        self.assertEqual([row["id"] for row in self.client_as(self.civil_head).get(BASE).data], [letter.pk])
        for outsider in (self.lab_staff, self.civil_staff, self.dean):
            with self.subTest(outsider=outsider.code):
                client = self.client_as(outsider)
                self.assertEqual(client.get(BASE).data, [])
                self.assertEqual(client.get(f"{BASE}{letter.pk}/").status_code, 404)
                self.assertEqual(client.post(f"{BASE}{letter.pk}/forward/", {}, format="json").status_code, 404)

    def test_holding_the_position_without_the_read_code_opens_no_inbox(self):
        letter = self.send(self.lab_staff, self.cs_head)
        link = RolePermission.objects.get(role=self.correspondent, permission__code=codes.VIEW)
        authorization_services.withdraw_role_permission(actor=SETUP, role_permission=link)
        client = self.client_as(self.cs_head)
        self.assertEqual(client.get(BASE).data, [])
        self.assertEqual(client.get(f"{BASE}{letter.pk}/").status_code, 404)

    def test_forward_return_and_close_through_the_api(self):
        letter = self.send(self.dean, self.lab_staff)
        forwarded = self.client_as(self.cs_head).post(f"{BASE}{letter.pk}/forward/", {"note": "go"}, format="json")
        self.assertEqual((forwarded.status_code, forwarded.data["current_recipient_position"]), (200, self.lab_head.pk))
        returned = self.client_as(self.lab_head).post(f"{BASE}{letter.pk}/return/", {"note": "not mine"}, format="json")
        self.assertEqual((returned.status_code, returned.data["current_recipient_position"]), (200, self.cs_head.pk))
        no_reason = self.client_as(self.cs_head).post(f"{BASE}{letter.pk}/return/", {}, format="json")
        self.assertEqual((no_reason.status_code, no_reason.data.get("code")), (400, "reason_required"))
        not_closable = self.client_as(self.cs_head).post(f"{BASE}{letter.pk}/close/", {}, format="json")
        self.assertEqual((not_closable.status_code, not_closable.data.get("code")), (400, "invalid_state"))

    def test_a_recipient_without_the_action_code_is_403_and_recorded(self):
        letter = self.send(self.dean, self.lab_staff)
        link = RolePermission.objects.get(role=self.correspondent, permission__code=codes.FORWARD)
        authorization_services.withdraw_role_permission(actor=SETUP, role_permission=link)
        response = self.client_as(self.cs_head).post(f"{BASE}{letter.pk}/forward/", {}, format="json")
        self.assertEqual(response.status_code, 403)
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, changes__code=codes.FORWARD).count(), 1)

    def test_forward_cannot_be_redirected(self):
        letter = self.send(self.dean, self.lab_staff)
        response = self.client_as(self.cs_head).post(
            f"{BASE}{letter.pk}/forward/", {"to_position": self.civil_staff.pk, "current_recipient_position": self.civil_staff.pk}, format="json"
        )
        self.assertEqual((response.status_code, response.data["current_recipient_position"]), (200, self.lab_head.pk))

    def test_close_through_the_api(self):
        letter = self.send(self.lab_staff, self.cs_head)
        response = self.client_as(self.cs_head).post(f"{BASE}{letter.pk}/close/", {}, format="json")
        self.assertEqual((response.status_code, response.data["status"]), (200, "CLOSED"))
        self.assertIsNotNone(response.data["closed_at"])

    def test_protected_fields_cannot_be_changed_and_history_cannot_be_deleted(self):
        letter = self.send(self.lab_staff, self.cs_head)
        client = self.client_as(self.cs_head)
        for method in ("patch", "put", "delete"):
            with self.subTest(method=method):
                response = getattr(client, method)(f"{BASE}{letter.pk}/", {"status": "CLOSED", "current_recipient_position": self.dean.pk}, format="json")
                self.assertEqual(response.status_code, 405)
        letter.refresh_from_db()
        self.assertEqual((letter.status, letter.current_recipient_position), ("DELIVERED", self.cs_head))
        self.assertEqual(letter.route_steps.count(), 1)

    def test_types_endpoint_lists_active_types(self):
        CorrespondenceType.objects.create(code="memo", name_en="Memo", name_ar="مذكرة")
        CorrespondenceType.objects.create(code="old", name_en="Old", name_ar="قديم", is_active=False)
        self.assertEqual([row["code"] for row in self.client_as(self.cs_head).get(TYPES).data], ["memo"])

    def test_the_inbox_costs_the_same_for_one_letter_or_many(self):
        self.send(self.lab_staff, self.cs_head)
        client = self.client_as(self.cs_head)
        with CaptureQueriesContext(connection) as one:
            self.assertEqual(len(client.get(BASE).data), 1)
        for _ in range(3):
            self.send(self.cs_staff, self.cs_head)
        with CaptureQueriesContext(connection) as four:
            self.assertEqual(len(client.get(BASE).data), 4)
        self.assertEqual(len(four.captured_queries), len(one.captured_queries))
