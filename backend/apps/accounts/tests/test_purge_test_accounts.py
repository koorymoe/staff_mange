from io import StringIO

from django.contrib.auth import get_user_model
from django.core.management import CommandError, call_command
from django.test import TestCase

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from core.system_actor import system_actor

SETUP = system_actor("purge test setup")


class PurgeTestAccountsTests(TestCase):
    def setUp(self):
        employee = UserType.objects.get(code="employee")
        self.root = create_account(username="root", is_superuser=True, is_staff=True, actor=SETUP)
        self.test = create_account(username="test.one", user_types=[employee])
        self.test.is_active = False
        self.test.save()

    def run_command(self, *args):
        out = StringIO()
        call_command("purge_test_accounts", *args, stdout=out)
        return out.getvalue()

    def test_dry_run_by_default_then_confirm_deletes(self):
        out = self.run_command("test.one")
        self.assertIn("عرض فقط", out)
        self.assertTrue(get_user_model().objects.filter(username="test.one").exists())
        self.run_command("test.one", "--confirm", "--actor", "root")
        self.assertFalse(get_user_model().objects.filter(username="test.one").exists())

    def test_refuses_superuser_and_keeps_the_role(self):
        with self.assertRaises(CommandError):
            self.run_command("root")
        role = authorization_services.create_role(actor=SETUP, code="r", name_en="r")
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type="GLOBAL")[0]
        authorization_services.assign_role(actor=SETUP, profile=self.test.profile, role=role, scope=scope)
        # إسناد دوره يُحذف معه، والدور نفسه يبقى
        self.run_command("test.one", "--confirm", "--actor", "root")
        self.assertFalse(get_user_model().objects.filter(username="test.one").exists())
        from apps.authorization.models import Role
        self.assertTrue(Role.objects.filter(code="r").exists())

    def test_confirm_needs_a_superuser_actor(self):
        with self.assertRaises(CommandError):
            self.run_command("test.one", "--confirm")
        self.assertTrue(get_user_model().objects.filter(username="test.one").exists())


class DeletionStillBlockedElsewhereTests(TestCase):
    def test_outside_the_command_accounts_still_cannot_be_deleted(self):
        from apps.accounts.models import AccountDeletionError
        from apps.accounts.models.user import allow_test_account_purge

        user = create_account(username="plain")
        with self.assertRaises(AccountDeletionError):
            user.delete()
        # حتى داخل السياق: الحساب المفعّل يبقى ممنوعاً
        with allow_test_account_purge([user.pk]), self.assertRaises(AccountDeletionError):
            user.delete()
        with self.assertRaises(AccountDeletionError):
            get_user_model().objects.filter(pk=user.pk).delete()
