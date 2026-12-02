from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.authorization.models import Scope
from core.system_actor import system_actor

ME_URL = "/api/auth/me/"
SETUP = system_actor("me permissions test setup")


class MePermissionsTests(TestCase):
    def setUp(self):
        self.verify = authorization_services.create_permission(actor=SETUP, code="document.verify_document", name_en="Verify")
        self.view = authorization_services.create_permission(actor=SETUP, code="document.view_document", name_en="View")
        self.student = create_account(username="student.one")
        self.reviewer = create_account(username="reviewer.one")
        role = authorization_services.create_role(actor=SETUP, code="reviewer", name_en="Reviewer")
        for permission in (self.verify, self.view):
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=permission)
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=Scope.Type.SELF)[0]
        self.assignment = authorization_services.assign_role(actor=SETUP, profile=self.reviewer.profile, role=role, scope=scope)

    def me(self, account):
        client = APIClient()
        client.force_authenticate(account)
        response = client.get(ME_URL)
        self.assertEqual(response.status_code, 200)
        return response.json()["permissions"]

    def test_an_account_without_grants_holds_an_empty_list(self):
        self.assertEqual(self.me(self.student), [])

    def test_an_account_with_a_grant_holds_its_codes_sorted_and_once(self):
        self.assertEqual(self.me(self.reviewer), ["document.verify_document", "document.view_document"])

    def test_the_account_type_gives_nothing(self):
        staff = create_account(username="staff.one", is_staff=True, actor=SETUP)
        self.assertEqual(self.me(staff), [])

    def test_a_revoked_grant_and_an_inactive_code_are_not_listed(self):
        authorization_services.set_permission_active(actor=SETUP, permission=self.view, is_active=False)
        self.assertEqual(self.me(self.reviewer), ["document.verify_document"])
        authorization_services.revoke_role(actor=SETUP, assignment=self.assignment, reason="Left the office.")
        self.assertEqual(self.me(self.reviewer), [])

    def test_an_active_superuser_is_shown_every_active_code(self):
        root = create_account(username="root.one", is_staff=True, is_superuser=True, actor=SETUP)
        self.assertEqual(self.me(root), ["document.verify_document", "document.view_document"])

    def test_the_list_is_display_only_and_opens_nothing(self):
        from apps.document.models import Document, DocumentType

        passport = DocumentType.objects.create(code="passport", name_en="Passport")
        theirs = Document.objects.create(profile=self.student.profile, document_type=passport, file="documents/x.pdf")
        self.assertIn("document.view_document", self.me(self.reviewer))
        client = APIClient()
        client.force_authenticate(self.reviewer)
        self.assertEqual(client.get("/api/documents/").json()["count"], 0)
        self.assertEqual(client.get(f"/api/documents/{theirs.pk}/").status_code, 404)
        self.assertEqual(client.post(f"/api/documents/{theirs.pk}/verify/", {}, format="json").status_code, 404)
        Document.objects.filter(pk=theirs.pk).update(profile=self.reviewer.profile)
        self.assertEqual(client.get(f"/api/documents/{theirs.pk}/").status_code, 200)
        self.assertEqual(client.post(f"/api/documents/{theirs.pk}/verify/", {}, format="json").status_code, 403)


class MeContactMethodPermissionsTests(TestCase):
    def setUp(self):
        self.view = authorization_services.create_permission(
            actor=SETUP, code="contact_types.view_contactmethod", name_en="View contact methods"
        )
        self.owner = create_account(username="contact.owner")
        self.other = create_account(username="contact.other")
        role = authorization_services.create_role(actor=SETUP, code="contact-self", name_en="Own contact methods")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.view)
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=Scope.Type.SELF)[0]
        authorization_services.assign_role(actor=SETUP, profile=self.owner.profile, role=role, scope=scope)

    def me(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client.get(ME_URL).json()["permissions"]

    def test_a_self_grant_reports_the_view_code(self):
        self.assertEqual(self.me(self.owner), ["contact_types.view_contactmethod"])

    def test_an_account_without_the_grant_is_not_reported_it(self):
        self.assertEqual(self.me(self.other), [])

    def test_an_inactive_code_is_no_longer_reported(self):
        authorization_services.set_permission_active(actor=SETUP, permission=self.view, is_active=False)
        self.assertEqual(self.me(self.owner), [])
