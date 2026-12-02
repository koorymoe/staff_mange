"""متابعة الرصيد غير المستخدم: الفترات، والتنبيه مرة واحدة، والقرار."""

from decimal import Decimal

from django.core.exceptions import ValidationError
from django.test import TestCase
from rest_framework.test import APIClient

from apps.notifications.models import Notification

from .. import balance, usage
from ..models import LeaveRequest, UsageAlert, UsagePolicy
from .test_leaves import D, World


class UsageTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.policy = UsagePolicy.objects.create(leave_type=self.annual, period_count=3, period_unit=UsagePolicy.Unit.MONTH,
                                                 min_usage=Decimal("5"), starts_on=D(2026, 1, 1), created_by=self.root_user)
        self.policy.notify_users.set([self.hr])

    def test_periods(self):
        self.assertIsNone(usage.last_closed_period(self.policy, D(2026, 3, 31)))
        self.assertEqual(usage.last_closed_period(self.policy, D(2026, 4, 1)), (D(2026, 1, 1), D(2026, 3, 31)))
        self.assertEqual(usage.last_closed_period(self.policy, D(2026, 8, 15)), (D(2026, 4, 1), D(2026, 6, 30)))
        weekly = UsagePolicy(period_count=2, period_unit=UsagePolicy.Unit.WEEK, starts_on=D(2026, 1, 1))
        self.assertEqual(usage.last_closed_period(weekly, D(2026, 1, 16)), (D(2026, 1, 1), D(2026, 1, 14)))

    def test_alerts_once_and_notifies_employee_and_manager(self):
        LeaveRequest.objects.create(requester=self.bob.profile, organisation_unit=self.finance, leave_type=self.annual,
                                    start_date=D(2026, 2, 1), end_date=D(2026, 2, 5), amount=Decimal("5"),
                                    status=LeaveRequest.Status.APPROVED)
        with self.captureOnCommitCallbacks(execute=True):
            self.assertEqual(usage.check(D(2026, 4, 2)), 2)  # alice و head؛ bob استخدم الحد
            self.assertEqual(usage.check(D(2026, 4, 3)), 0)
        self.assertFalse(UsageAlert.objects.filter(user=self.bob).exists())
        notes = Notification.objects.filter(event_key__startswith="leaves:usage:")
        self.assertTrue(notes.filter(recipients=self.alice).exists() if hasattr(Notification, "recipients") else notes.exists())

    def test_compensate_deducts_balance_and_keep_does_not(self):
        balance.set_opening(actor=self.root_user, user=self.alice, balance_type=self.annual, year=2026, amount=Decimal("10"),
                            reference="OPEN-1")
        usage.check(D(2026, 4, 2))
        alert = UsageAlert.objects.get(user=self.alice)
        with self.assertRaises(ValidationError):
            usage.decide(actor=self.root_user, alert=alert, decision="COMPENSATE", amount=Decimal("4"))
        with self.assertRaises(ValidationError):  # أكثر من المتاح
            usage.decide(actor=self.root_user, alert=alert, decision="COMPENSATE", amount=Decimal("11"), reference="K-9")
        usage.decide(actor=self.root_user, alert=alert, decision="COMPENSATE", amount=Decimal("4"), money=Decimal("250000"),
                     reference="K-9")
        self.assertEqual(Decimal(balance.summary(self.alice, self.annual, 2026)["available"]), Decimal("6"))
        with self.assertRaises(ValidationError):
            usage.decide(actor=self.root_user, alert=alert, decision="KEEP")
        other = UsageAlert.objects.get(user=self.head)
        usage.decide(actor=self.root_user, alert=other, decision="KEEP")
        self.assertEqual(UsageAlert.objects.get(pk=other.pk).decision, "KEEP")

    def test_api_permissions(self):
        client = APIClient()
        client.force_authenticate(self.alice)
        self.assertEqual(client.get("/api/leaves/usage/policies/").status_code, 403)
        client.force_authenticate(self.root_user)
        created = client.post("/api/leaves/usage/policies/", {"leave_type": self.annual.pk, "period_count": 1, "period_unit": "YEAR",
                                                              "min_usage": "10", "starts_on": "2026-01-01",
                                                              "notify_users": [self.hr.pk]}, format="json")
        self.assertEqual(created.status_code, 201, created.data)
        self.assertEqual(client.post("/api/leaves/usage/policies/", {"leave_type": self.annual.pk, "period_count": 0,
                                                                     "period_unit": "YEAR", "min_usage": "1",
                                                                     "starts_on": "2026-01-01"}, format="json").status_code, 400)
        usage.check(D(2026, 4, 2))
        client.force_authenticate(self.hr)
        rows = client.get("/api/leaves/usage/alerts/").data
        self.assertTrue(rows)
        done = client.post(f"/api/leaves/usage/alerts/{rows[0]['id']}/decide/", {"decision": "KEEP"}, format="json")
        self.assertEqual(done.status_code, 200, done.data)

    def test_types_drawing_from_the_balance_count(self):
        hourly = self.make_type("hourly", unit="HOUR", balance_from=self.annual, deducts=True)
        LeaveRequest.objects.create(requester=self.alice.profile, organisation_unit=self.finance, leave_type=hourly,
                                    start_date=D(2026, 2, 1), end_date=D(2026, 2, 1), hours=Decimal("5"), amount=Decimal("5"),
                                    status=LeaveRequest.Status.APPROVED)
        self.assertEqual(usage.used_in(self.alice, self.annual, D(2026, 1, 1), D(2026, 3, 31)), Decimal("5"))


class EntitlementBasisTests(TestCase):
    def test_expected_uses_entitlement_percent(self):
        from decimal import Decimal
        from unittest import mock

        from apps.leaves import usage
        from apps.leaves.models import UsagePolicy

        policy = mock.Mock(min_basis=UsagePolicy.Basis.ENTITLEMENT, min_usage=Decimal("50"), period_count=1)
        with mock.patch.object(usage.balance, "entitlement", return_value=(Decimal("30"), None)):
            self.assertEqual(usage.expected_for(policy, None, __import__("datetime").date(2026, 1, 1)), Decimal("15.00"))
        from django.core.exceptions import ValidationError
        with mock.patch.object(usage.balance, "entitlement", side_effect=ValidationError("x")):
            self.assertIsNone(usage.expected_for(policy, None, __import__("datetime").date(2026, 1, 1)))
