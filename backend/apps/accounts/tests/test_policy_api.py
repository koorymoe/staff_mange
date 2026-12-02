from unittest import mock

from django.core.exceptions import ValidationError
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import Policy, PolicyAcceptance, User
from apps.accounts.services.account import create_account
from apps.accounts.services.policy import accept_policy, get_current_policies, publish_policy_version

ME_URL = "/api/auth/me/"
POLICIES_URL = "/api/auth/policies/"
ACCEPT_URL = "/api/auth/policies/accept/"


class PolicyApiTestCase(TestCase):
    def setUp(self):
        self.user = create_account(username="reader")
        self.client = APIClient()
        self.client.force_authenticate(self.user)
        self.required = list(get_current_policies().filter(is_required=True).order_by("code"))

    def pending_ids(self):
        return [policy["id"] for policy in self.client.get(POLICIES_URL).data]

    def accept(self, ids):
        return self.client.post(ACCEPT_URL, {"policies": ids}, format="json")

    def accept_all(self):
        return self.accept([policy.pk for policy in self.required])


class CurrentUserPolicyFlagTests(PolicyApiTestCase):
    def test_me_reports_pending_policies(self):
        self.assertIs(self.client.get(ME_URL).data["has_pending_policies"], True)

    def test_me_reports_none_after_accepting_all(self):
        self.accept_all()
        self.assertIs(self.client.get(ME_URL).data["has_pending_policies"], False)

    def test_new_version_makes_the_flag_true_again(self):
        self.accept_all()
        publish_policy_version(code="privacy", title="الخصوصية", content="نص محدث")
        self.assertIs(self.client.get(ME_URL).data["has_pending_policies"], True)


class PendingPoliciesTests(PolicyApiTestCase):
    def test_lists_all_required_current_policies_with_their_text(self):
        data = self.client.get(POLICIES_URL).data
        self.assertEqual([policy["id"] for policy in data], [policy.pk for policy in self.required])
        self.assertEqual(set(data[0]), {"id", "code", "title", "version", "content"})
        self.assertTrue(data[0]["content"])

    def test_accepted_policies_are_not_listed(self):
        accept_policy(self.user, self.required[0])
        self.assertNotIn(self.required[0].pk, self.pending_ids())
        self.assertEqual(len(self.pending_ids()), len(self.required) - 1)

    def test_optional_and_superseded_versions_are_not_listed(self):
        optional = Policy.objects.create(code="newsletter", title="النشرة", content="اختياري", is_required=False)
        old = self.required[0]
        new = publish_policy_version(code=old.code, title=old.title, content="نسخة جديدة")
        ids = self.pending_ids()
        self.assertNotIn(optional.pk, ids)
        self.assertNotIn(old.pk, ids)
        self.assertIn(new.pk, ids)

    def test_list_and_flag_always_agree(self):
        for accepted in range(len(self.required) + 1):
            with self.subTest(accepted=accepted):
                self.assertEqual(bool(self.pending_ids()), self.client.get(ME_URL).data["has_pending_policies"])
                if accepted < len(self.required):
                    accept_policy(self.user, self.required[accepted])

    def test_requires_authentication(self):
        self.assertEqual(APIClient().get(POLICIES_URL).status_code, 401)
        self.assertEqual(APIClient().post(ACCEPT_URL, {"policies": [1]}, format="json").status_code, 401)


class AcceptPoliciesTests(PolicyApiTestCase):
    def test_accepts_all_required_policies(self):
        response = self.accept_all()

        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data, {"accepted": [p.pk for p in self.required], "has_pending_policies": False})
        self.assertEqual(self.pending_ids(), [])
        acceptance = PolicyAcceptance.objects.get(user=self.user, policy=self.required[0])
        self.assertEqual(acceptance.policy_version, self.required[0].version)

    def test_accepting_again_does_not_duplicate(self):
        self.accept_all()
        self.assertEqual(self.accept_all().status_code, 200)
        self.assertEqual(PolicyAcceptance.objects.filter(user=self.user).count(), len(self.required))

    def test_partial_acceptance_leaves_the_rest_pending(self):
        response = self.accept([self.required[0].pk])
        self.assertIs(response.data["has_pending_policies"], True)
        self.assertEqual(len(self.pending_ids()), len(self.required) - 1)

    def test_superseded_version_is_rejected(self):
        old = self.required[0]
        publish_policy_version(code=old.code, title=old.title, content="نسخة جديدة")

        response = self.accept([old.pk, self.required[1].pk])
        self.assertEqual(response.status_code, 400)
        self.assertFalse(PolicyAcceptance.objects.filter(user=self.user).exists())

    def test_optional_inactive_or_unknown_policies_are_rejected(self):
        optional = Policy.objects.create(code="newsletter", title="النشرة", content="اختياري", is_required=False)
        inactive = self.required[1]
        Policy.objects.filter(pk=inactive.pk).update(is_active=False)
        for ids in ([optional.pk], [inactive.pk], [999999], []):
            with self.subTest(ids=ids):
                self.assertEqual(self.accept(ids).status_code, 400)
        self.assertFalse(PolicyAcceptance.objects.filter(user=self.user).exists())

    def test_failure_on_one_policy_saves_none(self):
        real_accept = accept_policy
        calls = []

        def fail_on_third(user, policy):
            calls.append(policy.pk)
            if len(calls) == 3:
                raise ValidationError("هذه السياسة غير متاحة للموافقة.", code="policy_not_current")
            return real_accept(user, policy)

        with mock.patch("apps.accounts.services.policy.accept_policy", side_effect=fail_on_third):
            response = self.accept_all()

        self.assertEqual(response.status_code, 400)
        self.assertEqual(len(calls), 3)
        self.assertFalse(PolicyAcceptance.objects.filter(user=self.user).exists())
        self.assertIs(self.client.get(ME_URL).data["has_pending_policies"], True)

    def test_acceptances_belong_to_the_signed_in_account_only(self):
        other = create_account(username="other.reader")
        self.accept_all()
        other_client = APIClient()
        other_client.force_authenticate(other)
        self.assertIs(other_client.get(ME_URL).data["has_pending_policies"], True)


class SuperuserPolicyGateTests(TestCase):
    def setUp(self):
        self.admin = User.objects.create_superuser(username="root", email="root@example.com", password="Asbat-Admin-2026")
        self.client = APIClient()
        self.client.force_authenticate(self.admin)

    def test_superuser_has_no_pending_policies(self):
        self.assertIs(self.client.get(ME_URL).data["has_pending_policies"], False)
        self.assertEqual(self.client.get(POLICIES_URL).data, [])

    def test_admin_site_is_outside_the_gate(self):
        self.client.force_login(self.admin)
        self.assertEqual(self.client.get("/admin/").status_code, 200)
