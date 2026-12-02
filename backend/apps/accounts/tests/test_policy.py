from datetime import timedelta

from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.test import TestCase
from django.utils import timezone

from apps.accounts.models import Policy, PolicyAcceptance
from apps.accounts.services.account import create_account
from apps.accounts.services.policy import (
    accept_policy,
    get_current_policies,
    get_pending_policies,
    has_pending_policies,
    publish_policy_version,
)

SEEDED_CODES = {
    "acceptable-use",
    "no-abuse",
    "no-disturbance",
    "privacy",
    "account-confidentiality",
    "responsible-use",
    "content",
    "reporting",
}


class SeededPolicyTests(TestCase):
    def test_initial_policies_are_seeded_as_version_one(self):
        policies = Policy.objects.filter(code__in=SEEDED_CODES)

        self.assertEqual(set(policies.values_list("code", flat=True)), SEEDED_CODES)
        for policy in policies:
            self.assertEqual(policy.version, 1)
            self.assertTrue(policy.is_required)
            self.assertTrue(policy.is_active)
            self.assertIsNotNone(policy.published_at)
            self.assertTrue(policy.content.startswith("أتعهد"))

    def test_seeded_policies_are_current(self):
        self.assertEqual(set(get_current_policies().values_list("code", flat=True)), SEEDED_CODES)


class PolicyModelTests(TestCase):
    def test_create_policy(self):
        policy = Policy.objects.create(code="library", title="سياسة المكتبة", content="نص", published_at=timezone.now())
        self.assertEqual(policy.version, 1)
        self.assertEqual(str(policy), "سياسة المكتبة (v1)")

    def test_code_and_version_are_unique_together(self):
        Policy.objects.create(code="library", title="أ", content="نص")
        Policy.objects.create(code="library", title="ب", content="نص", version=2)
        with self.assertRaises(IntegrityError), transaction.atomic():
            Policy.objects.create(code="library", title="ج", content="نص", version=2)

    def test_version_must_be_positive(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            Policy.objects.create(code="zero", title="أ", content="نص", version=0)


class PolicyVersioningTests(TestCase):
    def test_publish_new_version_increments_and_replaces_current(self):
        v2 = publish_policy_version(code="privacy", title="سياسة الخصوصية", content="نص محدّث")

        self.assertEqual(v2.version, 2)
        self.assertTrue(Policy.objects.filter(code="privacy", version=1).exists())
        current = get_current_policies().get(code="privacy")
        self.assertEqual(current, v2)

    def test_first_version_of_new_code(self):
        policy = publish_policy_version(code="labs", title="سياسة المختبرات", content="نص")
        self.assertEqual(policy.version, 1)

    def test_unpublished_future_and_inactive_policies_are_not_current(self):
        Policy.objects.create(code="draft", title="مسودة", content="نص")
        Policy.objects.create(
            code="future", title="لاحقة", content="نص", published_at=timezone.now() + timedelta(days=1)
        )
        Policy.objects.create(
            code="disabled", title="معطلة", content="نص", published_at=timezone.now(), is_active=False
        )
        codes = set(get_current_policies().values_list("code", flat=True))
        self.assertTrue({"draft", "future", "disabled"}.isdisjoint(codes))


class PolicyAcceptanceTests(TestCase):
    def setUp(self):
        self.user = create_account(username="reader")
        self.policy = Policy.objects.get(code="privacy", version=1)

    def test_accept_policy_records_who_what_version_and_when(self):
        acceptance = accept_policy(self.user, self.policy)

        self.assertEqual(acceptance.user, self.user)
        self.assertEqual(acceptance.policy, self.policy)
        self.assertEqual(acceptance.policy_version, 1)
        self.assertIsNotNone(acceptance.accepted_at)

    def test_accepting_twice_returns_same_acceptance(self):
        first = accept_policy(self.user, self.policy)
        second = accept_policy(self.user, self.policy)

        self.assertEqual(first.pk, second.pk)
        self.assertEqual(PolicyAcceptance.objects.filter(user=self.user, policy=self.policy).count(), 1)

    def test_duplicate_acceptance_is_blocked_by_database(self):
        PolicyAcceptance.objects.create(user=self.user, policy=self.policy, policy_version=1)
        with self.assertRaises(IntegrityError), transaction.atomic():
            PolicyAcceptance.objects.create(user=self.user, policy=self.policy, policy_version=1)

    def test_cannot_accept_superseded_version(self):
        publish_policy_version(code="privacy", title="سياسة الخصوصية", content="نص محدّث")
        with self.assertRaises(ValidationError):
            accept_policy(self.user, self.policy)

    def test_cannot_accept_inactive_policy(self):
        self.policy.is_active = False
        self.policy.save()
        with self.assertRaises(ValidationError):
            accept_policy(self.user, self.policy)


class PendingPolicyTests(TestCase):
    def setUp(self):
        self.user = create_account(username="newcomer")

    def test_new_user_has_all_required_policies_pending(self):
        self.assertTrue(has_pending_policies(self.user))
        self.assertEqual(set(get_pending_policies(self.user).values_list("code", flat=True)), SEEDED_CODES)

    def test_no_pending_policies_after_accepting_all(self):
        for policy in get_pending_policies(self.user):
            accept_policy(self.user, policy)
        self.assertFalse(has_pending_policies(self.user))

    def test_new_version_requires_acceptance_again(self):
        for policy in get_pending_policies(self.user):
            accept_policy(self.user, policy)

        v2 = publish_policy_version(code="content", title="سياسة المحتوى", content="نص محدّث")
        self.assertEqual(list(get_pending_policies(self.user)), [v2])

        accept_policy(self.user, v2)
        self.assertFalse(has_pending_policies(self.user))
        self.assertEqual(self.user.policy_acceptances.filter(policy__code="content").count(), 2)

    def test_acceptance_history_is_kept_across_versions(self):
        v1 = Policy.objects.get(code="privacy", version=1)
        accept_policy(self.user, v1)
        v2 = publish_policy_version(code="privacy", title="سياسة الخصوصية", content="نص محدّث")
        accept_policy(self.user, v2)

        history = self.user.policy_acceptances.filter(policy__code="privacy").order_by("policy_version")
        self.assertEqual([(a.policy_id, a.policy_version) for a in history], [(v1.pk, 1), (v2.pk, 2)])
        self.assertEqual(Policy.objects.get(pk=v1.pk).content, v1.content)

    def test_optional_policies_are_not_pending(self):
        Policy.objects.create(code="newsletter", title="النشرة", content="نص", is_required=False, published_at=timezone.now())
        self.assertNotIn("newsletter", get_pending_policies(self.user).values_list("code", flat=True))

    def test_acceptance_by_one_user_does_not_affect_another(self):
        other = create_account(username="other")
        policy = Policy.objects.get(code="privacy", version=1)
        accept_policy(other, policy)

        self.assertIn(policy, get_pending_policies(self.user))
        self.assertNotIn(policy, get_pending_policies(other))
