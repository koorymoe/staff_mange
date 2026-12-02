from io import StringIO

from django.core.management import call_command
from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission
from core.system_actor import system_actor

from ..management.commands.setup_hr_roles import ROLES


class SetupHrRolesTests(TestCase):
    def test_dry_run_writes_nothing_and_confirm_is_idempotent(self):
        setup = system_actor("roles test")
        for code in {code for *_rest, wanted in ROLES for code in wanted}:
            if not Permission.objects.filter(code=code).exists():
                services.create_permission(actor=setup, code=code, name_en=code)
        admin = create_account(username="root.admin")
        admin.is_superuser = True
        admin.save(update_fields=["is_superuser"])
        codes = [row[0] for row in ROLES]
        call_command("setup_hr_roles", stdout=StringIO())
        self.assertFalse(Role.objects.filter(code__in=codes).exists())
        call_command("setup_hr_roles", "--confirm", "--actor", "root.admin", stdout=StringIO())
        self.assertEqual(Role.objects.filter(code__in=codes).count(), len(ROLES))
        self.assertEqual(set(Role.objects.filter(code__in=codes).values_list("is_template", "section")), {(True, "hr")})
        links = RolePermission.objects.count()
        call_command("setup_hr_roles", "--confirm", "--actor", "root.admin", stdout=StringIO())
        self.assertEqual(RolePermission.objects.count(), links)
