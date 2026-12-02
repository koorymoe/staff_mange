from django.core.exceptions import PermissionDenied

from apps.accounts.services.account import create_account
from apps.authorization import engine
from apps.authorization import services as authorization_services
from apps.authorization.models import Permission

from .. import codes, services
from ..models import ContactMethod
from .helpers import GLOBAL, SETUP, ContactTestCase, grant, refusals


class NoImplicitAccessTests(ContactTestCase):
    def test_owning_gives_nothing_without_a_grant(self):
        stranger = create_account(username="stranger")
        with self.assertRaises(PermissionDenied):
            self.add(actor=stranger)
        self.assertFalse(ContactMethod.objects.exists())
        refusal = refusals().get()
        self.assertEqual((refusal.actor, refusal.changes["code"]), (stranger, codes.ADD))
        own = self.add(value="@handle")
        self.assertFalse(services.visible_contact_methods(stranger).exists())
        self.assertEqual(list(services.visible_contact_methods(self.owner)), [own])
        self.assertEqual(engine.held_codes(stranger), [])

    def test_a_self_grant_reaches_ones_own_only(self):
        grant(self.other, [codes.ADD, codes.VIEW])
        theirs = self.add(actor=self.other, value="@theirs")
        for operation in (
            lambda: self.add(profile=self.other.profile, value="@forged"),
            lambda: services.update_contact_method(actor=self.owner, contact_method=theirs, value="@taken"),
            lambda: services.deactivate_contact_method(actor=self.owner, contact_method=theirs),
        ):
            with self.subTest(operation=operation), self.assertRaises(PermissionDenied):
                operation()
        stored = ContactMethod.objects.get(pk=theirs.pk)
        self.assertEqual((stored.value, stored.is_active), ("@theirs", True))
        self.assertNotIn(theirs, services.visible_contact_methods(self.owner))

    def test_each_operation_needs_its_own_code(self):
        method = self.add(value="@handle")
        clerk = create_account(username="clerk")
        grant(clerk, [codes.VIEW, codes.CHANGE], GLOBAL)
        self.assertIn(method, services.visible_contact_methods(clerk))
        services.update_contact_method(actor=clerk, contact_method=method, value="@fixed")
        with self.assertRaises(PermissionDenied):
            services.deactivate_contact_method(actor=clerk, contact_method=method)
        with self.assertRaises(PermissionDenied):
            self.add(actor=clerk, profile=self.other.profile, value="@x")
        self.assertEqual([entry.changes["code"] for entry in refusals()], [codes.DELETE, codes.ADD])

    def test_a_global_grant_reaches_everyones(self):
        clerk = create_account(username="clerk")
        grant(clerk, [codes.ADD, codes.DELETE, codes.VIEW], GLOBAL)
        theirs = self.add(actor=clerk, profile=self.other.profile, value="@made-for-them")
        self.assertEqual(theirs.profile, self.other.profile)
        self.assertFalse(services.deactivate_contact_method(actor=clerk, contact_method=theirs).is_active)


class StaleAndRevokedTests(ContactTestCase):
    def test_the_stored_owner_decides_not_the_callers_copy(self):
        grant(self.other, [codes.ADD])
        theirs = self.add(actor=self.other, value="@theirs")
        theirs.profile = self.owner.profile
        with self.assertRaises(PermissionDenied):
            services.update_contact_method(actor=self.owner, contact_method=theirs, value="@taken")

    def test_an_inactive_account_a_revoked_grant_and_an_inactive_code_refuse(self):
        method = self.add(value="@handle")
        clerk = create_account(username="clerk")
        assignment = grant(clerk, [codes.CHANGE], GLOBAL)
        authorization_services.revoke_role(actor=SETUP, assignment=assignment, reason="Left.")
        with self.assertRaises(PermissionDenied):
            services.update_contact_method(actor=clerk, contact_method=method, value="@x")
        root = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        services.update_contact_method(actor=root, contact_method=method, value="@root")
        authorization_services.set_permission_active(actor=SETUP, permission=Permission.objects.get(code=codes.CHANGE), is_active=False)
        for actor in (root, self.owner):
            with self.subTest(actor=actor.username), self.assertRaises(PermissionDenied):
                services.update_contact_method(actor=actor, contact_method=method, value="@after")
        self.owner.is_active = False
        self.owner.save(update_fields=["is_active"])
        self.assertFalse(services.visible_contact_methods(self.owner).exists())
        self.assertEqual(ContactMethod.objects.get(pk=method.pk).value, "@root")
