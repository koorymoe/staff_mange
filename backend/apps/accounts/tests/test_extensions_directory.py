from io import StringIO

from django.core.management import call_command
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import Extension
from apps.accounts.services.account import create_account
from core.system_actor import system_actor


class ExtensionDirectoryTests(TestCase):
    def setUp(self):
        actor = system_actor("test")
        self.root = create_account(username="root", is_superuser=True, is_staff=True, actor=actor)
        self.user = create_account(username="worker", actor=actor)

    def test_load_is_dry_run_then_idempotent(self):
        call_command("load_extensions", stdout=StringIO())
        self.assertFalse(Extension.objects.exists())
        Extension.objects.create(extension_number="1005", name="اسم يدوي")
        out = StringIO()
        call_command("load_extensions", "--confirm", "--actor", "root", stdout=out)
        self.assertEqual(Extension.objects.get(extension_number="1005").name, "اسم يدوي")  # لا يُغيَّر ما سمّيتِه
        self.assertEqual(Extension.objects.get(extension_number="1100").name, "السيد العميد")
        count = Extension.objects.count()
        call_command("load_extensions", "--confirm", "--actor", "root", stdout=StringIO())
        self.assertEqual(Extension.objects.count(), count)

    def test_directory_shows_named_active_only(self):
        Extension.objects.create(extension_number="1000", name="الاستعلامات")
        Extension.objects.create(extension_number="1007")
        Extension.objects.create(extension_number="1006", name="المطبخ", is_active=False)
        client = APIClient()
        client.force_authenticate(self.user)
        rows = client.get("/api/accounts/extensions/directory/").data
        self.assertEqual([row["number"] for row in rows], ["1000"])

    def test_remove_unnamed(self):
        Extension.objects.create(extension_number="1000", name="الاستعلامات")
        Extension.objects.create(extension_number="1007")
        call_command("remove_unnamed_extensions", stdout=StringIO())
        self.assertEqual(Extension.objects.count(), 2)
        call_command("remove_unnamed_extensions", "--confirm", "--actor", "root", stdout=StringIO())
        self.assertEqual(list(Extension.objects.values_list("extension_number", flat=True)), ["1000"])
