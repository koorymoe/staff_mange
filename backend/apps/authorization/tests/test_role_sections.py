"""أوامر تهيئة الأدوار تعلّم أدوارها «نماذج» تحت أقسامها، فتظهر مرتبة في قائمة «اختر الدور»."""

from io import StringIO

from django.core.management import call_command
from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.assignments.management.commands import setup_assignment_roles
from apps.authorization import services
from apps.authorization.models import Permission, Role
from apps.commendations.management.commands import setup_achievement_roles
from apps.halls.management.commands import setup_halls_roles
from core.system_actor import system_actor

SETUP = system_actor("role sections test")


class RoleSectionsTests(TestCase):
    def setUp(self):
        admin = create_account(username="root.admin")
        admin.is_superuser = True
        admin.save(update_fields=["is_superuser"])

    def run_setup(self, command, module):
        for code in {code for *_rest, wanted in module.ROLES for code in wanted}:
            if not Permission.objects.filter(code=code).exists():
                services.create_permission(actor=SETUP, code=code, name_en=code)
        call_command(command, "--confirm", "--actor", "root.admin", stdout=StringIO())
        return {role.code: (role.is_template, role.section) for role in Role.objects.filter(code__in=[row[0] for row in module.ROLES])}

    def test_each_setup_command_files_its_roles_under_its_section(self):
        for command, module, section in (
            ("setup_assignment_roles", setup_assignment_roles, "assignments"),
            ("setup_halls_roles", setup_halls_roles, "halls"),
        ):
            with self.subTest(command):
                self.assertEqual(set(self.run_setup(command, module).values()), {(True, section)})

    def test_achievement_roles_split_between_commendations_and_activities(self):
        roles = self.run_setup("setup_achievement_roles", setup_achievement_roles)
        self.assertEqual(roles["activities-clerk"], (True, "activities"))
        self.assertEqual(roles["activities-head"], (True, "activities"))
        self.assertEqual(roles["commendations-clerk"], (True, "commendations"))
        self.assertEqual(roles["achievements-viewer"], (True, "commendations"))

    def test_bundle_roles_take_the_section_of_their_codes_and_mixed_ones_are_left(self):
        leaves = services.create_role(actor=SETUP, code="bundle-hr-leaves", name_en="HR leaves")
        mixed = services.create_role(actor=SETUP, code="bundle-mixed", name_en="Mixed")
        other = services.create_role(actor=SETUP, code="asbat-presidency-test", name_en="Test")
        for role, codes in ((leaves, ["leaves.view_request", "leaves.manage_balances"]), (mixed, ["leaves.view_request", "workflow.view"]),
                            (other, ["leaves.view_request"])):
            for code in codes:
                permission = Permission.objects.filter(code=code).first() or services.create_permission(actor=SETUP, code=code, name_en=code)
                services.grant_role_permission(actor=SETUP, role=role, permission=permission)
        call_command("tag_bundle_roles", stdout=StringIO())
        self.assertFalse(Role.objects.get(pk=leaves.pk).is_template)
        call_command("tag_bundle_roles", "--confirm", "--actor", "root.admin", stdout=StringIO())
        call_command("tag_bundle_roles", "--confirm", "--actor", "root.admin", stdout=StringIO())
        rows = {role.code: (role.is_template, role.section) for role in Role.objects.all()}
        self.assertEqual(rows["bundle-hr-leaves"], (True, "leaves"))
        self.assertEqual(rows["bundle-mixed"], (False, ""))
        self.assertEqual(rows["asbat-presidency-test"], (False, ""))
