from django.db import connection
from django.test.utils import CaptureQueriesContext
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog

from .. import codes
from ..models import ContactMethod, ContactMethodType
from .helpers import GLOBAL, ContactTestCase, grant, phone_of, refusals

LIST, TYPES = "/api/contact-methods/", "/api/contact-methods/types/"


def detail(method, action=""):
    return f"{LIST}{method.pk}/" + (f"{action}/" if action else "")


class AuthenticationTests(ContactTestCase):
    def test_every_endpoint_needs_a_signed_in_account(self):
        method = self.add(value="@handle")
        anonymous = APIClient()
        for method_name, path in (("get", LIST), ("post", LIST), ("get", detail(method)), ("patch", detail(method)),
                                  ("delete", detail(method)), ("post", detail(method, "reactivate")), ("get", TYPES)):
            with self.subTest(path=path, method=method_name):
                self.assertEqual(getattr(anonymous, method_name)(path).status_code, 401)


class OwnRowsTests(ContactTestCase):
    def test_the_owner_with_a_self_grant_manages_their_own(self):
        client = self.client_for(self.owner)
        created = client.post(LIST, {"contact_method_type": self.telegram.pk, "value": "@mine"}, format="json")
        self.assertEqual(created.status_code, 201, created.content)
        method_id = created.json()["id"]
        self.assertEqual(created.json()["profile"], self.owner.profile.pk)
        self.assertEqual([row["id"] for row in client.get(LIST).json()], [method_id])
        patched = client.patch(f"{LIST}{method_id}/", {"value": "@renamed"}, format="json")
        self.assertEqual(patched.json()["value"], "@renamed")
        deleted = client.delete(f"{LIST}{method_id}/")
        self.assertEqual((deleted.status_code, deleted.json()["is_active"]), (200, False))
        self.assertTrue(ContactMethod.objects.filter(pk=method_id).exists())
        self.assertTrue(client.post(f"{LIST}{method_id}/reactivate/").json()["is_active"])

    def test_without_a_grant_nothing_is_reached(self):
        stranger = create_account(username="stranger")
        client = self.client_for(stranger)
        self.assertEqual(client.get(LIST).json(), [])
        response = client.post(LIST, {"contact_method_type": self.telegram.pk, "value": "@x"}, format="json")
        self.assertEqual(response.status_code, 403)
        self.assertFalse(ContactMethod.objects.exists())
        self.assertEqual(refusals(codes.ADD).count(), 1)


class OtherPeoplesRowsTests(ContactTestCase):
    def setUp(self):
        super().setUp()
        grant(self.other, [codes.ADD, codes.VIEW])
        self.theirs = self.add(actor=self.other, value="@theirs")

    def test_someone_elses_row_is_not_found_whatever_the_method(self):
        client = self.client_for(self.owner)
        for method_name, path, data in (("get", detail(self.theirs), None), ("patch", detail(self.theirs), {"value": "@x"}),
                                        ("delete", detail(self.theirs), None), ("post", detail(self.theirs, "reactivate"), None)):
            with self.subTest(method=method_name):
                self.assertEqual(getattr(client, method_name)(path, data, format="json").status_code, 404)
        self.assertNotIn(self.theirs.pk, [row["id"] for row in client.get(LIST, {"profile": self.other.profile.pk}).json()])
        stored = ContactMethod.objects.get(pk=self.theirs.pk)
        self.assertEqual((stored.value, stored.is_active), ("@theirs", True))

    def test_creating_for_someone_else_is_refused_and_recorded(self):
        response = self.client_for(self.owner).post(
            LIST, {"profile": self.other.profile.pk, "contact_method_type": self.telegram.pk, "value": "@forged"}, format="json")
        self.assertEqual(response.status_code, 403)
        self.assertEqual(ContactMethod.objects.filter(profile=self.other.profile).count(), 1)
        self.assertEqual(refusals(codes.ADD).get().actor, self.owner)

    def test_linking_someone_elses_phone_is_refused(self):
        theirs = phone_of(self.other, "07701234567")
        response = self.client_for(self.owner).post(
            LIST, {"contact_method_type": self.whatsapp.pk, "phone_number": theirs.pk}, format="json")
        self.assertEqual((response.status_code, response.json().get("phone_number") is not None), (400, True))

    def test_a_viewer_may_not_change_and_is_recorded(self):
        clerk = create_account(username="clerk")
        grant(clerk, [codes.VIEW], GLOBAL)
        client = self.client_for(clerk)
        self.assertEqual(client.get(detail(self.theirs)).status_code, 200)
        self.assertEqual(client.patch(detail(self.theirs), {"value": "@x"}, format="json").status_code, 403)
        self.assertEqual(client.delete(detail(self.theirs)).status_code, 403)
        self.assertEqual([entry.changes["code"] for entry in refusals()], [codes.CHANGE, codes.DELETE])

    def test_an_office_with_global_grants_reaches_anyone_and_filters_by_person(self):
        clerk = create_account(username="clerk")
        grant(clerk, [codes.VIEW, codes.ADD], GLOBAL)
        client = self.client_for(clerk)
        made = client.post(LIST, {"profile": self.other.profile.pk, "contact_method_type": self.whatsapp.pk, "value": "@office"}, format="json")
        self.assertEqual(made.status_code, 201)
        self.assertEqual({row["id"] for row in client.get(LIST, {"profile": self.other.profile.pk}).json()},
                         {self.theirs.pk, made.json()["id"]})


class InputTests(ContactTestCase):
    def test_invalid_inputs_are_400_and_write_nothing(self):
        email = ContactMethodType.objects.create(code="email", name_en="Email")
        client = self.client_for(self.owner)
        phone = phone_of(self.owner)
        for data, expected in (
            ({"contact_method_type": self.telegram.pk}, "value_or_phone"),
            ({"contact_method_type": self.telegram.pk, "value": "@x", "phone_number": phone.pk}, "value_or_phone"),
            ({"contact_method_type": email.pk, "value": "not-an-email"}, None),
            ({"contact_method_type": 999999, "value": "@x"}, None),
            ({"contact_method_type": self.telegram.pk, "phone_number": 999999}, None),
            ({"contact_method_type": self.telegram.pk, "value": "x" * 256}, None),
            ({"profile": 999999, "contact_method_type": self.telegram.pk, "value": "@x"}, None),
        ):
            with self.subTest(data=data):
                response = client.post(LIST, data, format="json")
                self.assertEqual(response.status_code, 400, response.content)
                if expected:
                    self.assertEqual(response.json().get("code"), expected)
        self.assertFalse(ContactMethod.objects.exists())

    def test_the_owner_never_changes(self):
        method = self.add(value="@mine")
        response = self.client_for(self.owner).patch(detail(method), {"profile": self.other.profile.pk, "value": "@still-mine"}, format="json")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(ContactMethod.objects.get(pk=method.pk).profile, self.owner.profile)

    def test_types_lists_the_active_ones(self):
        self.whatsapp.is_active = False
        self.whatsapp.save()
        self.assertEqual([row["code"] for row in self.client_for(self.other).get(TYPES).json()], ["telegram"])


class CostTests(ContactTestCase):
    def test_the_list_costs_the_same_for_one_row_or_many(self):
        phone = phone_of(self.owner)
        self.add(kind=self.whatsapp, phone_number=phone)
        client = self.client_for(self.owner)
        with CaptureQueriesContext(connection) as one:
            self.assertEqual(len(client.get(LIST).json()), 1)
        for index in range(3):
            self.add(kind=ContactMethodType.objects.create(code=f"kind-{index}", name_en=f"Kind {index}"), phone_number=phone)
        with CaptureQueriesContext(connection) as four:
            self.assertEqual(len(client.get(LIST).json()), 4)
        self.assertEqual(len(four.captured_queries), len(one.captured_queries))
        self.assertFalse(AuditLog.objects.filter(action="AUTHZ_DECISION").exists())
