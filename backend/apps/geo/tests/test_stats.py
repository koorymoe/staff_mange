from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.profile.models import Profile, ProfileAddress

from .test_manage import ManageFixture, client_for

URL = "/api/geo/stats/{}/"


class StatsTests(ManageFixture):
    def setUp(self):
        super().setUp()
        self.employee = create_account(username="geo.emp", user_types=[UserType.objects.get(code="employee")], employee_number="E-77")
        ProfileAddress.objects.create(profile=Profile.objects.get(user=self.employee), administrative_division=self.mansour)
        record_event(AuditLog.Action.LOGIN, actor=self.employee, target=self.employee)

    def row(self, data, pk):
        return next(row for row in data["regions"] if row["id"] == pk)

    def test_users_by_residence(self):
        data = self.api.get(URL.format("users")).data
        self.assertEqual(self.row(data, self.baghdad.pk)["employees"], 1)
        self.assertGreaterEqual(data["unplaced_all"]["total"], 1)
        drill = self.api.get(URL.format("users"), {"governorate": self.baghdad.pk}).data
        self.assertEqual(self.row(drill, self.karkh.pk)["total"], 1)

    def test_activity_by_actor_residence(self):
        data = self.api.get(URL.format("activity")).data
        self.assertEqual(self.row(data, self.baghdad.pk)["logins"], 1)
        self.assertEqual(client_for(self.clerk).get(URL.format("activity")).status_code, 403)

    def test_permissions_and_unknown_source(self):
        self.assertEqual(client_for(self.clerk).get(URL.format("users")).status_code, 403)
        self.assertEqual(self.api.get(URL.format("nope")).status_code, 404)
        self.assertEqual(self.api.get(URL.format("users"), {"governorate": "x"}).status_code, 400)

    def test_counts_only(self):
        body = str(self.api.get(URL.format("users")).data)
        self.assertNotIn("geo.emp", body)

    def test_other_sources_answer(self):
        for source in ("institutions", "archive", "notifications"):
            with self.subTest(source=source):
                response = self.api.get(URL.format(source))
                self.assertEqual(response.status_code, 200, response.data)
                self.assertIn("regions", response.data)
