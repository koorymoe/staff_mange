from django.test import TestCase, override_settings
from rest_framework.test import APIClient

from apps.accounts.models import Policy
from apps.accounts.services.account import create_account
from apps.accounts.tokens import refresh_token_for


@override_settings(ENFORCE_POLICY_ACCEPTANCE=True)
class PolicyGateTests(TestCase):
    """من لم يوافق على السياسات الإلزامية لا يصل للخدمات (حتى بطلب مباشر)، ويصل بعد الموافقة."""

    def setUp(self):
        self.user = create_account(username="new.staff")
        self.client = APIClient(HTTP_HOST="localhost")
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {refresh_token_for(self.user).access_token}")

    def test_blocked_until_accepted_but_auth_endpoints_stay_open(self):
        self.assertTrue(Policy.objects.filter(is_required=True).exists())
        refused = self.client.get("/api/finder/", {"q": "ab"})
        self.assertEqual((refused.status_code, refused.json()["code"]), (403, "policies_pending"))
        me = self.client.get("/api/auth/me/")
        self.assertEqual(me.status_code, 200)
        self.assertTrue(me.json()["has_pending_policies"])
        pending = self.client.get("/api/auth/policies/").json()
        ids = [row["id"] for row in (pending if isinstance(pending, list) else pending["results"])]
        accepted = self.client.post("/api/auth/policies/accept/", {"policies": ids}, format="json")
        self.assertEqual(accepted.status_code, 200, accepted.content)
        self.assertEqual(self.client.get("/api/finder/", {"q": "ab"}).status_code, 200)

    def test_superuser_is_exempt(self):
        self.user.is_superuser = True
        self.user.save(update_fields=["is_superuser"])
        self.assertEqual(self.client.get("/api/finder/", {"q": "ab"}).status_code, 200)


@override_settings(ENFORCE_POLICY_ACCEPTANCE=True)
class PasswordThenPoliciesTests(TestCase):
    """موظف جديد بكلمة مرور من المدير: يغيّرها أولاً، ثم تظهر له السياسات ليقرأها ويوافق، ثم يدخل للخدمات."""

    def test_password_change_comes_first_then_the_policies(self):
        user = create_account(username="first.login", password="Temp-Pass-2026!x", must_change_password=True)
        client = APIClient(HTTP_HOST="localhost")
        client.credentials(HTTP_AUTHORIZATION=f"Bearer {refresh_token_for(user).access_token}")
        # 1) قبل تغيير كلمة المرور: لا خدمة، والرمز يوجّهه لصفحة التغيير
        blocked = client.get("/api/finder/", {"q": "ab"})
        self.assertEqual((blocked.status_code, blocked.json()["code"]), (403, "password_change_required"))
        changed = client.post("/api/auth/password/", {"current_password": "Temp-Pass-2026!x",
                                                     "new_password": "Brand-New-Pass-2026!z"}, format="json")
        self.assertEqual(changed.status_code, 200, changed.content)
        client.credentials(HTTP_AUTHORIZATION=f"Bearer {changed.json()['access']}")
        # 2) بعد التغيير: تظهر السياسات الإلزامية (يقرؤها ويوافق)
        pending = client.get("/api/finder/", {"q": "ab"})
        self.assertEqual((pending.status_code, pending.json()["code"]), (403, "policies_pending"))
        self.assertTrue(client.get("/api/auth/me/").json()["has_pending_policies"])
        listing = client.get("/api/auth/policies/").json()
        ids = [row["id"] for row in (listing if isinstance(listing, list) else listing["results"])]
        self.assertTrue(ids)
        self.assertEqual(client.post("/api/auth/policies/accept/", {"policies": ids}, format="json").status_code, 200)
        # 3) بعد الموافقة: يدخل للخدمات
        self.assertEqual(client.get("/api/finder/", {"q": "ab"}).status_code, 200)


@override_settings(ENFORCE_POLICY_ACCEPTANCE=True)
class MyPoliciesTests(TestCase):
    """صفحة السياسات من الإعدادات: بعد الموافقة تعرض السياسات النافذة للقراءة مع تاريخ موافقتي."""

    def setUp(self):
        self.user = create_account(username="reader.staff")
        self.client = APIClient(HTTP_HOST="localhost")
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {refresh_token_for(self.user).access_token}")

    def test_lists_current_policies_with_my_acceptance_date(self):
        before = self.client.get("/api/auth/policies/mine/")
        self.assertEqual(before.status_code, 200)
        self.assertTrue(before.json())
        self.assertTrue(all(row["accepted_at"] is None for row in before.json() if row["code"]))
        ids = [row["id"] for row in self.client.get("/api/auth/policies/").json()]
        self.client.post("/api/auth/policies/accept/", {"policies": ids}, format="json")
        after = {row["id"]: row["accepted_at"] for row in self.client.get("/api/auth/policies/mine/").json()}
        self.assertTrue(all(after[pk] for pk in ids))

    def test_requires_login(self):
        self.assertEqual(APIClient(HTTP_HOST="localhost").get("/api/auth/policies/mine/").status_code, 401)
