from io import StringIO

from django.core.management import call_command
from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.archive import codes
from apps.archive.models import Category, LetterType
from apps.authorization import services as authorization_services
from core.system_actor import system_actor


class LoadCatalogTests(TestCase):
    def test_dry_run_then_load_idempotent(self):
        actor = system_actor("test")
        create_account(username="root", is_superuser=True, is_staff=True, actor=actor)
        authorization_services.create_permission(actor=actor, code=codes.MANAGE_SETTINGS, name_en="Archive settings")
        LetterType.objects.create(code="ADMIN", name_ar="كتاب اداري")
        call_command("load_archive_catalog", stdout=StringIO())
        self.assertEqual(LetterType.objects.count(), 1)
        call_command("load_archive_catalog", "--confirm", "--actor", "root", stdout=StringIO())
        self.assertEqual(LetterType.objects.count(), 70)
        self.assertEqual(LetterType.objects.get(code="ADMIN").name_ar, "كتاب اداري")
        self.assertEqual(Category.objects.filter(parent__isnull=True).count(), 14)
        self.assertEqual(Category.objects.get(code="LEAVES").parent.code, "HR")
        self.assertEqual(Category.objects.count(), 44)
        call_command("load_archive_catalog", "--confirm", "--actor", "root", stdout=StringIO())
        self.assertEqual(Category.objects.count(), 44)
