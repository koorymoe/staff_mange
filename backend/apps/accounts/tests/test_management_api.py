from datetime import timedelta
from unittest import mock

from django.core.cache import cache
from django.test import TestCase
from django.utils import timezone
from rest_framework.test import APIClient

from apps.accounts.models import User, UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.models import Scope
from core.system_actor import system_actor

SETUP = system_actor("accounts management test setup")
USERS = "/api/accounts/users/"
TYPES = "/api/accounts/user-types/"
STRONG = "Asbat-Manage-Check-2026"


class ManagementTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.codes = {
            code: authorization_services.create_permission(actor=SETUP, code=code, name_en=code)
            for code in ("accounts.view_user", "accounts.add_user", "accounts.set_user_password")
        }
        self.root = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.clerk = create_account(username="clerk")
        self.student = create_account(username="student.one", user_types=[UserType.objects.get(code="student")],
                                      student_number="S-2026-001")
        self.outsider = create_account(username="outsider")

    def grant(self, account, codes, scope_type):
        self.roles = getattr(self, "roles", 0) + 1
        role = authorization_services.create_role(actor=SETUP, code=f"role-{self.roles}", name_en="Role")
        for code in codes:
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes[code])
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope)

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def denials(self, code):
        return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, changes__code=code).count()


class ReadingTests(ManagementTestCase):
    def test_every_endpoint_needs_a_signed_in_account(self):
        anonymous = APIClient()
        for method, path in (("get", USERS), ("post", USERS), ("get", f"{USERS}{self.student.pk}/"), ("get", TYPES),
                             ("post", f"{USERS}{self.student.pk}/set-password/"), ("post", f"{USERS}{self.student.pk}/activate/")):
            with self.subTest(method=method, path=path):
                self.assertEqual(getattr(anonymous, method)(path, {}, format="json").status_code, 401)

    def test_without_a_grant_nothing_is_listed_and_others_are_not_found(self):
        client = self.client_for(self.clerk)
        response = client.get(USERS)
        self.assertEqual((response.status_code, response.data["count"]), (200, 0))
        self.assertEqual(client.get(f"{USERS}{self.student.pk}/").status_code, 404)

    def test_a_self_grant_shows_ones_own_account_only(self):
        self.grant(self.clerk, ["accounts.view_user"], Scope.Type.SELF)
        client = self.client_for(self.clerk)
        self.assertEqual([row["username"] for row in client.get(USERS).data["results"]], ["clerk"])
        self.assertEqual(client.get(f"{USERS}{self.student.pk}/").status_code, 404)

    def test_a_global_grant_shows_every_account_with_search_and_filters(self):
        self.grant(self.clerk, ["accounts.view_user"], Scope.Type.GLOBAL)
        client = self.client_for(self.clerk)
        self.assertEqual(client.get(USERS).data["count"], 4)
        found = client.get(USERS, {"search": "s-2026"}).data["results"]
        self.assertEqual([row["username"] for row in found], ["student.one"])
        self.assertEqual(found[0]["user_types"][0]["code"], "student")
        self.assertNotIn("password", found[0])
        self.assertEqual(client.get(USERS, {"is_active": "nope"}).status_code, 400)

    def test_types_lists_the_active_ones(self):
        codes = [row["code"] for row in self.client_for(self.clerk).get(TYPES).data]
        self.assertIn("student", codes)
        self.assertEqual(codes, [user_type.code for user_type in UserType.objects.filter(is_active=True).order_by("name")])


class CreateTests(ManagementTestCase):
    def payload(self, **extra):
        return {"username": "new.student", "password": STRONG, "display_name": "طالب جديد", "user_types": ["student"],
                "student_number": "S-2026-777", "phone": "07701234567", **extra}

    def test_without_a_grant_creation_is_refused_and_recorded(self):
        response = self.client_for(self.clerk).post(USERS, self.payload(), format="json")
        self.assertEqual(response.status_code, 403)
        self.assertFalse(User.objects.filter(username="new.student").exists())
        self.assertEqual(self.denials("accounts.add_user"), 1)

    def test_a_self_grant_cannot_create(self):
        self.grant(self.clerk, ["accounts.add_user"], Scope.Type.SELF)
        self.assertEqual(self.client_for(self.clerk).post(USERS, self.payload(), format="json").status_code, 403)

    def test_a_global_grant_creates_an_ordinary_account_audited_without_its_password(self):
        self.grant(self.clerk, ["accounts.add_user"], Scope.Type.GLOBAL)
        response = self.client_for(self.clerk).post(USERS, self.payload(is_superuser=True, is_staff=True), format="json")
        self.assertEqual(response.status_code, 201, response.data)
        user = User.objects.get(username="new.student")
        self.assertEqual((user.is_staff, user.is_superuser, user.is_active), (False, False, True))
        self.assertTrue(user.check_password(STRONG))
        self.assertEqual(list(user.user_types.values_list("code", flat=True)), ["student"])
        self.assertEqual(user.profile.display_name, "طالب جديد")
        entry = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=str(user.pk), changes__username="new.student")
        self.assertEqual(entry.changes["sign_in"], "password_set")
        self.assertNotIn(STRONG, str(entry.changes))

    def test_invalid_inputs_are_400_and_create_nothing(self):
        self.grant(self.clerk, ["accounts.add_user"], Scope.Type.GLOBAL)
        client = self.client_for(self.clerk)
        for payload in (
            self.payload(username=""),
            self.payload(username="student.one"),
            self.payload(password="123"),
            self.payload(user_types=["no-such-type"]),
            self.payload(email="not-an-email"),
            self.payload(student_number="s-2026-001"),
        ):
            with self.subTest(payload=payload):
                self.assertEqual(client.post(USERS, payload, format="json").status_code, 400)
        self.assertFalse(User.objects.filter(username="new.student").exists())

    def test_an_active_superuser_creates_without_a_grant(self):
        self.assertEqual(self.client_for(self.root).post(USERS, self.payload(), format="json").status_code, 201)


class PasswordTests(ManagementTestCase):
    def setUp(self):
        super().setUp()
        self.grant(self.clerk, ["accounts.view_user"], Scope.Type.GLOBAL)

    def url(self, account):
        return f"{USERS}{account.pk}/set-password/"

    def test_a_view_grant_alone_cannot_set_a_password_and_is_recorded(self):
        response = self.client_for(self.clerk).post(self.url(self.student), {"password": STRONG}, format="json")
        self.assertEqual(response.status_code, 403)
        self.student.refresh_from_db()
        self.assertFalse(self.student.check_password(STRONG))
        self.assertEqual(self.denials("accounts.set_user_password"), 1)

    def test_the_password_code_sets_an_ordinary_accounts_password(self):
        self.grant(self.clerk, ["accounts.set_user_password"], Scope.Type.GLOBAL)
        response = self.client_for(self.clerk).post(self.url(self.student), {"password": STRONG}, format="json")
        self.assertEqual(response.status_code, 204)
        self.student.refresh_from_db()
        self.assertTrue(self.student.check_password(STRONG))

    def test_a_staff_account_stays_its_owners_or_an_active_superusers(self):
        self.grant(self.clerk, ["accounts.set_user_password"], Scope.Type.GLOBAL)
        self.assertEqual(self.client_for(self.clerk).post(self.url(self.root), {"password": STRONG}, format="json").status_code, 403)

    def test_a_weak_password_is_400(self):
        response = self.client_for(self.root).post(self.url(self.student), {"password": "123"}, format="json")
        self.assertEqual(response.status_code, 400)
        self.assertIn("password", response.data)

    def test_an_account_not_viewable_is_not_found(self):
        self.assertEqual(self.client_for(self.outsider).post(self.url(self.student), {"password": STRONG}, format="json").status_code, 404)


class ActivationTests(ManagementTestCase):
    def test_an_active_superuser_deactivates_and_reactivates(self):
        client = self.client_for(self.root)
        response = client.post(f"{USERS}{self.student.pk}/deactivate/")
        self.assertEqual((response.status_code, response.data["is_active"]), (200, False))
        response = client.post(f"{USERS}{self.student.pk}/activate/")
        self.assertEqual((response.status_code, response.data["is_active"]), (200, True))

    def test_anyone_else_is_refused_whatever_they_hold(self):
        self.grant(self.clerk, ["accounts.view_user"], Scope.Type.GLOBAL)
        response = self.client_for(self.clerk).post(f"{USERS}{self.student.pk}/deactivate/")
        self.assertEqual(response.status_code, 403)
        self.student.refresh_from_db()
        self.assertTrue(self.student.is_active)

    def test_nobody_deactivates_their_own_account(self):
        self.assertEqual(self.client_for(self.root).post(f"{USERS}{self.root.pk}/deactivate/").status_code, 403)

    def test_no_put_patch_or_delete(self):
        client = self.client_for(self.root)
        for method in ("put", "patch", "delete"):
            with self.subTest(method=method):
                self.assertEqual(getattr(client, method)(f"{USERS}{self.student.pk}/", {}, format="json").status_code, 405)


class StatisticsTests(ManagementTestCase):
    URL = "/api/accounts/statistics/"

    def test_without_the_view_code_no_numbers_are_given(self):
        self.assertEqual(APIClient().get(self.URL).status_code, 401)
        self.assertEqual(self.client_for(self.clerk).get(self.URL).status_code, 403)

    def test_counts_active_accounts_by_type(self):
        create_account(username="lecturer", user_types=[UserType.objects.get(code="teaching_staff")])
        create_account(username="worker", user_types=[UserType.objects.get(code="employee")])
        gone = create_account(username="gone", user_types=[UserType.objects.get(code="student")], student_number="S-2026-002")
        gone.is_active = False
        gone.save(update_fields=["is_active"])
        data = self.client_for(self.root).get(self.URL).data
        self.assertEqual(data, {"users": 6, "students": 1, "teaching_staff": 1, "employees": 1})

    def test_a_self_grant_counts_ones_own_account_only(self):
        self.grant(self.clerk, ["accounts.view_user"], Scope.Type.SELF)
        self.assertEqual(self.client_for(self.clerk).get(self.URL).data["users"], 1)


# --- آخر ظهور، وملخص الحسابات، وسجل نشاط الحساب ---

class ActivityTests(ManagementTestCase):
    OVERVIEW = f"{USERS}overview/"

    def seen(self, account, minutes_ago, device="desktop", action=AuditLog.Action.LOGIN):
        at = timezone.now() - timedelta(minutes=minutes_ago)
        with mock.patch("django.utils.timezone.now", return_value=at):
            AuditLog.objects.create(actor=account, action=action, device_type=device, browser="Firefox")

    def test_overview_needs_the_view_code(self):
        self.assertEqual(APIClient().get(self.OVERVIEW).status_code, 401)
        self.assertEqual(self.client_for(self.clerk).get(self.OVERVIEW).status_code, 403)

    def test_overview_buckets_activity_devices_and_status(self):
        self.seen(self.clerk, 5, device="mobile")
        self.seen(self.student, 60 * 24 * 3, device="tablet")
        self.outsider.is_active = False
        self.outsider.save(update_fields=["is_active"])
        data = self.client_for(self.root).get(self.OVERVIEW).data
        self.assertEqual(data["total"], 4)
        self.assertEqual(data["activity"]["online"], 1)
        self.assertEqual(data["activity"]["week"], 1)
        self.assertEqual(data["activity"]["never"], 2)
        self.assertEqual(data["devices"], {"desktop": 0, "mobile": 1, "tablet": 1, "unknown": 2})
        self.assertEqual(data["status"], {"active": 3, "inactive": 1})

    def test_list_shows_last_seen_and_the_last_login_device(self):
        self.seen(self.student, 30, device="mobile")
        self.seen(self.student, 2, action=AuditLog.Action.UPDATE, device="")
        row = next(user for user in self.client_for(self.root).get(USERS).data["results"] if user["username"] == "student.one")
        self.assertIsNotNone(row["last_seen"])
        self.assertEqual((row["last_device"], row["last_browser"]), ("mobile", "Firefox"))

    def test_history_is_for_the_superuser_only(self):
        self.seen(self.student, 1)
        path = f"{USERS}{self.student.pk}/history/"
        self.grant(self.clerk, ["accounts.view_user"], "GLOBAL")
        self.assertEqual(self.client_for(self.clerk).get(path).status_code, 403)
        response = self.client_for(self.root).get(path)
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data[0]["action"], "LOGIN")
        self.assertEqual(self.client_for(self.root).get(f"{USERS}999999/history/").status_code, 404)

    def test_charts_filter_the_list_like_they_count(self):
        self.seen(self.clerk, 5, device="mobile")
        self.seen(self.student, 60 * 24 * 3, device="tablet")
        client = self.client_for(self.root)
        names = lambda **query: sorted(row["username"] for row in client.get(USERS, query).data["results"])
        self.assertEqual(names(activity="online"), ["clerk"])
        self.assertEqual(names(activity="week"), ["student.one"])
        self.assertEqual(names(device="tablet"), ["student.one"])
        self.assertEqual(names(device="mobile", activity="online"), ["clerk"])
        overview = client.get(self.OVERVIEW).data
        self.assertEqual(len(names(activity="never")), overview["activity"]["never"])
        self.assertEqual(len(names(device="unknown")), overview["devices"]["unknown"])
        self.assertEqual(client.get(USERS, {"activity": "soon"}).status_code, 400)
        self.assertEqual(client.get(USERS, {"device": "fridge"}).status_code, 400)

    def test_history_gives_the_full_details_and_filters_by_action(self):
        with mock.patch("django.utils.timezone.now", return_value=timezone.now()):
            AuditLog.objects.create(actor=self.student, action=AuditLog.Action.UPDATE, target=self.clerk,
                                    device_type="mobile", device_name="Android", browser="Chrome",
                                    changes={"email": {"old": "a", "new": "b"}, "_system": "x"})
        self.seen(self.student, 10)
        path = f"{USERS}{self.student.pk}/history/"
        client = self.client_for(self.root)
        row = client.get(path, {"action": "UPDATE"}).data
        self.assertEqual(len(row), 1)
        self.assertEqual((row[0]["os"], row[0]["browser"], row[0]["target_type"], row[0]["target_id"]),
                         ("Android", "Chrome", "user", self.clerk.pk))
        self.assertEqual(row[0]["changes"], {"email": {"old": "a", "new": "b"}})
        self.assertEqual(len(client.get(path).data), 2)
        self.assertEqual(client.get(path, {"action": "NOPE"}).status_code, 400)
        self.assertEqual(client.get(path, {"limit": "x"}).status_code, 400)

    def test_history_includes_what_others_did_to_the_account(self):
        with mock.patch("django.utils.timezone.now", return_value=timezone.now()):
            AuditLog.objects.create(actor=self.root, action=AuditLog.Action.SOFT_DELETE, target=self.student)
        rows = self.client_for(self.root).get(f"{USERS}{self.student.pk}/history/").data
        mine = [row for row in rows if row["action"] == "SOFT_DELETE"]
        self.assertEqual(len(mine), 1)
        self.assertEqual((mine[0]["direction"], mine[0]["actor"]), ("on", "root"))
