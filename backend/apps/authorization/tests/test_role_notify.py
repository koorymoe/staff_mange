from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.authorization import direct
from apps.authorization import services as authorization_services
from apps.authorization.models import Scope
from apps.notifications.models import Notification
from core.system_actor import system_actor

SETUP = system_actor("role notify test setup")


class RoleNotifyTests(TestCase):
    """لما ينفتح أو ينسحب دور من موظف، يوصله إشعار بالأقسام ورابط يروح عليه."""

    def setUp(self):
        self.manager = create_account(username="role.manager", is_staff=True, is_superuser=True, actor=SETUP)
        self.employee = create_account(username="role.employee")
        self.role = authorization_services.create_role(actor=SETUP, code="hall-keeper", name_en="Hall keeper", name_ar="مسؤول قاعات")
        for code in ("halls.view_booking", "inventory.view_item"):
            permission = authorization_services.create_permission(actor=SETUP, code=code, name_en=code)
            authorization_services.grant_role_permission(actor=SETUP, role=self.role, permission=permission)
        self.scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=Scope.Type.SELF)[0]

    def notices(self):
        return list(Notification.objects.order_by("pk"))

    def test_grant_then_revoke_sends_opened_then_withdrawn(self):
        with self.captureOnCommitCallbacks(execute=True):
            assignment = authorization_services.assign_role(actor=self.manager, profile=self.employee.profile,
                                                            role=self.role, scope=self.scope)
        opened = self.notices()[-1]
        self.assertEqual(opened.title, "انفتحتلك صلاحيات جديدة")
        self.assertIn("حجز القاعات", opened.body)
        self.assertIn("المخزن والمشتريات", opened.body)
        self.assertIn("مسؤول قاعات", opened.body)
        with self.captureOnCommitCallbacks(execute=True):
            authorization_services.revoke_role(actor=self.manager, assignment=assignment, reason="انتهى التكليف")
        closed = self.notices()[-1]
        self.assertEqual(closed.title, "انسحبت منك صلاحيات")
        self.assertIn("حجز القاعات", closed.body)

    def test_direct_permissions_notify_only_what_changed(self):
        for code in ("leaves.view_leave",):
            authorization_services.create_permission(actor=SETUP, code=code, name_en=code)
        with self.captureOnCommitCallbacks(execute=True):
            direct.save(actor=self.manager, user=self.employee, codes=["halls.view_booking"], scope_type=Scope.Type.SELF)
        self.assertIn("حجز القاعات", self.notices()[-1].body)
        count = len(self.notices())
        with self.captureOnCommitCallbacks(execute=True):
            direct.save(actor=self.manager, user=self.employee, codes=["halls.view_booking", "leaves.view_leave"],
                        scope_type=Scope.Type.SELF)
        added = self.notices()[count:]
        self.assertEqual(len(added), 1)
        self.assertIn("الإجازات", added[0].body)
        self.assertNotIn("حجز القاعات", added[0].body)
        with self.captureOnCommitCallbacks(execute=True):
            direct.save(actor=self.manager, user=self.employee, codes=[], scope_type=Scope.Type.SELF)
        self.assertEqual(self.notices()[-1].title, "انسحبت منك صلاحيات")
