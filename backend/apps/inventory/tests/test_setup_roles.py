from io import StringIO

from django.core.management import call_command
from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission
from apps.procurement.codes import PROCUREMENT_CODES
from core.system_actor import system_actor

from ..codes import INVENTORY_CODES
from ..management.commands.setup_inventory_roles import ROLES

SETUP = system_actor("inventory roles test setup")


def granted(code):
    return set(RolePermission.objects.filter(role__code=code, is_active=True).values_list("permission__code", flat=True))


class SetupInventoryRolesTests(TestCase):
    def setUp(self):
        for entry in (*INVENTORY_CODES, *PROCUREMENT_CODES):
            if not Permission.objects.filter(code=entry.code).exists():
                services.create_permission(actor=SETUP, code=entry.code, name_en=entry.name_en, name_ar=entry.name_ar)
        create_account(username="root.admin", is_superuser=True, actor=SETUP)

    def run_command(self, *args):
        call_command("setup_inventory_roles", *args, stdout=StringIO())

    def test_dry_run_writes_nothing_and_confirm_is_idempotent(self):
        self.run_command()
        self.assertFalse(Role.objects.filter(code__in=[row[0] for row in ROLES]).exists())
        self.run_command("--confirm", "--actor", "root.admin")
        self.assertEqual(Role.objects.filter(code__in=[row[0] for row in ROLES], is_template=True).count(), len(ROLES))
        links = RolePermission.objects.count()
        self.run_command("--confirm", "--actor", "root.admin")
        self.assertEqual(RolePermission.objects.count(), links)

    def test_each_template_has_its_section(self):
        self.run_command("--confirm", "--actor", "root.admin")
        self.assertEqual(Role.objects.get(code="inventory-clerk").section, "inventory")
        self.assertEqual(Role.objects.get(code="procurement-officer").section, "procurement")

    def test_who_creates_a_stock_document_does_not_approve_it(self):
        # الفصل بين الواجبات: ولا نموذج يجمع إنشاء المستند واعتماده
        self.run_command("--confirm", "--actor", "root.admin")
        for code, *_rest in ROLES:
            held = granted(code)
            self.assertFalse({"inventory.create_document", "inventory.approve_document"} <= held,
                             f"{code} يُنشئ المستند ويعتمده")

    def test_whoever_receives_an_order_can_see_it(self):
        # بلا view_order يكون الأمر «غير موجود» قبل أن يُفحص الاستلام، فلا يستلم أمين المخزن أبداً
        self.run_command("--confirm", "--actor", "root.admin")
        for code, *_rest in ROLES:
            held = granted(code)
            if "procurement.receive_order" in held:
                self.assertIn("procurement.view_order", held, f"{code} يستلم ولا يرى الأمر")
