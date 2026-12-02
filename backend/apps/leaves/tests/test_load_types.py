from io import StringIO

from django.contrib.auth import get_user_model
from django.core.management import call_command
from django.test import TestCase

from apps.accounts.models import UserType
from apps.leaves.management.commands.load_leave_types import TYPES
from apps.leaves.models import LeaveType


class LoadLeaveTypesTests(TestCase):
    def setUp(self):
        for code, name in (("employee", "موظف"), ("teaching_staff", "تدريسي"), ("student", "طالب")):
            UserType.objects.get_or_create(code=code, defaults={"name": name})
        get_user_model().objects.create_superuser("boss", "boss@example.com", "x-pass-123456")

    def test_dry_run_writes_nothing(self):
        call_command("load_leave_types", stdout=StringIO())
        self.assertFalse(LeaveType.objects.exists())

    def test_confirm_adds_once_with_groups(self):
        call_command("load_leave_types", "--confirm", "--actor", "boss", stdout=StringIO())
        call_command("load_leave_types", "--confirm", "--actor", "boss", stdout=StringIO())
        self.assertEqual(LeaveType.objects.count(), len(TYPES))
        annual = LeaveType.objects.get(code="ANNUAL")
        self.assertTrue(annual.deducts and annual.has_balance and annual.allows_half_day)
        self.assertEqual(list(annual.user_types.values_list("code", flat=True)), ["employee"])
        self.assertEqual(set(LeaveType.objects.get(code="SABBATICAL").user_types.values_list("code", flat=True)), {"teaching_staff"})
        self.assertFalse(LeaveType.objects.exclude(workflow_code="").exists())
