from io import StringIO

from django.contrib.auth import get_user_model
from django.core.management import call_command
from django.core.management.base import CommandError
from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services
from apps.authorization.models import Role
from core.system_actor import system_actor


class CleanForHandoverTests(TestCase):
    def setUp(self):
        self.admin = create_account(username="the.admin")
        self.admin.is_superuser = True
        self.admin.save(update_fields=["is_superuser"])
        self.tester = create_account(username="tester")
        setup = system_actor("clean test")
        self.kept_role = services.create_role(actor=setup, code="archive-clerk", name_en="Clerk")
        services.create_role(actor=setup, code="trial-unit-mover", name_en="Trial")

    def test_dry_run_changes_nothing(self):
        before = AuditLog.objects.count()
        call_command("clean_for_handover", "--keep", "the.admin", stdout=StringIO())
        self.assertTrue(get_user_model().objects.filter(username="tester").exists())
        self.assertEqual(AuditLog.objects.count(), before)

    def test_confirm_keeps_only_the_admin_and_configuration(self):
        call_command("clean_for_handover", "--keep", "the.admin", "--confirm", stdout=StringIO())
        self.assertEqual(list(get_user_model().objects.values_list("username", flat=True)), ["the.admin"])
        self.assertTrue(Role.objects.filter(code="archive-clerk").exists())
        self.assertFalse(Role.objects.filter(code="trial-unit-mover").exists())
        self.assertEqual(list(AuditLog.objects.values_list("changes__event", flat=True)), ["system_cleaned_for_handover"])

    def test_keep_must_be_an_active_superuser(self):
        with self.assertRaises(CommandError):
            call_command("clean_for_handover", "--keep", "tester", stdout=StringIO())
