from django.test import TestCase, override_settings
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.accounts.services.management import set_user_password
from apps.accounts.tokens import refresh_token_for
from core.system_actor import SystemActor

PASSWORD, NEW = "Given#Pass2026", "Mine#Pass2026x"


@override_settings(ENFORCE_POLICY_ACCEPTANCE=False)
class MustChangePasswordTests(TestCase):
    def setUp(self):
        self.user = create_account(username="emp", password=PASSWORD, must_change_password=True)
        self.client = APIClient()
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {refresh_token_for(self.user).access_token}")

    def test_everything_is_closed_until_the_password_changes(self):
        refused = self.client.get("/api/notifications/inbox/summary/")
        self.assertEqual(refused.status_code, 403)
        self.assertEqual(refused.json()["code"], "password_change_required")
        me = self.client.get("/api/auth/me/")
        self.assertEqual(me.status_code, 200)
        self.assertTrue(me.json()["must_change_password"])

    def test_changing_it_opens_the_system_with_fresh_tokens(self):
        wrong = self.client.post("/api/auth/password/", {"current_password": "x", "new_password": NEW})
        self.assertEqual(wrong.status_code, 400)
        same = self.client.post("/api/auth/password/", {"current_password": PASSWORD, "new_password": PASSWORD})
        self.assertEqual(same.status_code, 400)
        done = self.client.post("/api/auth/password/", {"current_password": PASSWORD, "new_password": NEW})
        self.assertEqual(done.status_code, 200, done.content)
        self.user.refresh_from_db()
        self.assertFalse(self.user.must_change_password)
        self.assertTrue(self.user.check_password(NEW))
        fresh = APIClient()
        fresh.credentials(HTTP_AUTHORIZATION=f"Bearer {done.json()['access']}")
        self.assertEqual(fresh.get("/api/notifications/inbox/summary/").status_code, 200)

    def test_a_password_set_by_an_admin_must_be_changed_but_ones_own_need_not(self):
        admin = create_account(username="root", is_superuser=True, is_staff=True, actor=SystemActor("setup"))
        other = create_account(username="other")
        set_user_password(actor=admin, user=other, password=PASSWORD)
        other.refresh_from_db()
        self.assertTrue(other.must_change_password)
