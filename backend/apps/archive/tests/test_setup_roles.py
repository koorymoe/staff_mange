from io import StringIO

from django.core.management import call_command
from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission

from .. import codes
from ..management.commands.setup_archive_roles import ROLES
from .base import SETUP


class SetupRolesTests(TestCase):
    def setUp(self):
        for code in codes.ARCHIVE_CODES:
            if not Permission.objects.filter(code=code).exists():
                services.create_permission(actor=SETUP, code=code, name_en=code)
        self.admin = create_account(username="root.admin")
        self.admin.is_superuser = True
        self.admin.save(update_fields=["is_superuser"])

    def test_dry_run_writes_nothing_and_confirm_is_idempotent(self):
        call_command("setup_archive_roles", stdout=StringIO())
        self.assertFalse(Role.objects.filter(code__startswith="archive-").exists())
        call_command("setup_archive_roles", "--confirm", "--actor", "root.admin", stdout=StringIO())
        self.assertEqual(Role.objects.filter(code__startswith="archive-").count(), len(ROLES))
        self.assertEqual(set(Role.objects.filter(code__startswith="archive-").values_list("is_template", "section")), {(True, "archive")})
        links = RolePermission.objects.count()
        call_command("setup_archive_roles", "--confirm", "--actor", "root.admin", stdout=StringIO())
        self.assertEqual(RolePermission.objects.count(), links)
        clerk = set(RolePermission.objects.filter(role__code="archive-clerk").values_list("permission__code", flat=True))
        self.assertIn(codes.REGISTER_INCOMING, clerk)
        self.assertNotIn(codes.VIEW_SECRET, clerk)
