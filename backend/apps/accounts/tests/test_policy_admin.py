from django.contrib import admin
from django.db import connection
from django.test import TestCase
from django.test.utils import CaptureQueriesContext
from django.urls import reverse

from apps.accounts.models import Policy, PolicyAcceptance, User
from apps.accounts.services.account import create_account
from apps.accounts.services.policy import (
    accept_policy,
    create_next_draft,
    get_current_policies,
    publish_draft,
)

SEEDED_CODES = {
    "acceptable-use", "account-confidentiality", "content", "no-abuse",
    "no-disturbance", "privacy", "reporting", "responsible-use",
}


class PolicyAdminTestCase(TestCase):
    def setUp(self):
        self.admin_user = User.objects.create_superuser(username="root", email="root@example.com", password="Asbat-Admin-2026")
        self.client.force_login(self.admin_user)

    def url(self, view, *args):
        return reverse(f"admin:accounts_policy_{view}", args=args)

    def run_action(self, action, *policies):
        return self.client.post(
            self.url("changelist"), {"action": action, "_selected_action": [p.pk for p in policies]}, follow=True
        )

    def status_of(self, policy):
        return self.client.get(self.url("changelist")).context["cl"].result_list.get(pk=policy.pk)

    def status_label(self, policy):
        model_admin = admin.site._registry[Policy]
        return model_admin.status(model_admin.get_queryset(None).get(pk=policy.pk))

    def form_fields(self, policy):
        return set(self.client.get(self.url("change", policy.pk)).context["adminform"].form.fields)

    def add(self, code="lab-safety", **data):
        return self.client.post(
            self.url("add"), {"code": code, "title": "سلامة المختبرات", "content": "نص السياسة", "is_required": "on", **data}
        )


class CreatePolicyTests(PolicyAdminTestCase):
    def test_new_policy_starts_as_draft_version_one(self):
        self.assertEqual(self.add(version="7", published_at_0="2026-01-01").status_code, 302)
        policy = Policy.objects.get(code="lab-safety")
        self.assertEqual(policy.version, 1)
        self.assertIsNone(policy.published_at)
        self.assertTrue(policy.is_active)

    def test_existing_code_must_use_new_version(self):
        response = self.add(code="privacy")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(Policy.objects.filter(code="privacy").count(), 1)

    def test_code_and_version_are_read_only_after_creation(self):
        self.add()
        draft = Policy.objects.get(code="lab-safety")
        editable = self.form_fields(draft)
        self.assertEqual(editable, {"title", "content", "is_required"})

        self.client.post(self.url("change", draft.pk), {"code": "renamed", "version": "5", "title": "عنوان", "content": "نص"})
        draft.refresh_from_db()
        self.assertEqual((draft.code, draft.version), ("lab-safety", 1))


class NewVersionTests(PolicyAdminTestCase):
    def test_new_version_is_next_number_and_a_copied_draft(self):
        v1 = Policy.objects.get(code="privacy", version=1)
        response = self.run_action("create_new_version", v1)

        v2 = Policy.objects.get(code="privacy", version=2)
        self.assertRedirects(response, self.url("change", v2.pk))
        self.assertEqual((v2.title, v2.content, v2.is_required), (v1.title, v1.content, v1.is_required))
        self.assertIsNone(v2.published_at)
        self.assertTrue(v2.is_active)
        self.assertEqual(Policy.objects.get(pk=v1.pk).published_at, v1.published_at)

    def test_only_one_draft_per_policy(self):
        v1 = Policy.objects.get(code="privacy", version=1)
        self.run_action("create_new_version", v1)
        self.run_action("create_new_version", v1)
        self.assertEqual(sorted(Policy.objects.filter(code="privacy").values_list("version", flat=True)), [1, 2])

    def test_draft_text_can_be_edited_before_publishing(self):
        draft = create_next_draft("privacy")
        response = self.client.post(self.url("change", draft.pk), {"title": "الخصوصية v2", "content": "نص محدث", "is_required": "on"})
        self.assertEqual(response.status_code, 302)
        draft.refresh_from_db()
        self.assertEqual((draft.title, draft.content), ("الخصوصية v2", "نص محدث"))


class PublishTests(PolicyAdminTestCase):
    def test_publish_sets_published_at_and_makes_it_current(self):
        draft = create_next_draft("privacy")
        self.run_action("publish", draft)
        draft.refresh_from_db()
        self.assertIsNotNone(draft.published_at)
        self.assertEqual(get_current_policies().get(code="privacy").pk, draft.pk)

    def test_publishing_twice_changes_nothing(self):
        draft = publish_draft(create_next_draft("privacy"))
        first = draft.published_at
        self.run_action("publish", draft)
        draft.refresh_from_db()
        self.assertEqual(draft.published_at, first)

    def test_published_text_is_frozen(self):
        published = Policy.objects.get(code="privacy", version=1)
        self.assertEqual(self.form_fields(published), set())

        self.client.post(self.url("change", published.pk), {"title": "تغيير", "content": "تغيير", "code": "x", "version": "9"})
        unchanged = Policy.objects.get(pk=published.pk)
        self.assertEqual((unchanged.title, unchanged.content, unchanged.code, unchanged.version),
                         (published.title, published.content, published.code, published.version))

    def test_published_at_and_is_active_are_never_form_fields(self):
        draft = create_next_draft("privacy")
        self.assertNotIn("published_at", self.form_fields(draft))
        self.assertNotIn("is_active", self.form_fields(draft))


class StatusAndCountTests(PolicyAdminTestCase):
    def test_statuses(self):
        v1 = Policy.objects.get(code="privacy", version=1)
        self.assertEqual(self.status_label(v1), "حالية")

        v2 = create_next_draft("privacy")
        self.assertEqual(self.status_label(v2), "مسودة")
        self.assertEqual(self.status_label(v1), "حالية")

        publish_draft(v2)
        self.assertEqual(self.status_label(v2), "حالية")
        self.assertEqual(self.status_label(v1), "سابقة")

        self.run_action("stop_policy", v2)
        self.assertEqual(self.status_label(v1), "موقوفة")
        self.assertEqual(self.status_label(v2), "موقوفة")

    def test_status_filter(self):
        v2 = publish_draft(create_next_draft("privacy"))
        response = self.client.get(self.url("changelist"), {"status": "superseded"})
        self.assertEqual([p.pk for p in response.context["cl"].result_list], [Policy.objects.get(code="privacy", version=1).pk])
        current = self.client.get(self.url("changelist"), {"status": "current"}).context["cl"].result_list
        self.assertIn(v2.pk, [p.pk for p in current])
        self.assertEqual(len(current), len(SEEDED_CODES))

    def changelist_queries(self):
        with CaptureQueriesContext(connection) as queries:
            response = self.client.get(self.url("changelist"))
        return response, len(queries)

    def test_acceptance_count_without_extra_queries(self):
        _, baseline = self.changelist_queries()
        privacy = Policy.objects.get(code="privacy", version=1)
        for index in range(3):
            accept_policy(create_account(username=f"reader{index}"), privacy)
        publish_draft(create_next_draft("content"))
        create_next_draft("reporting")

        response, after = self.changelist_queries()
        self.assertEqual(after, baseline)
        counts = {(p.code, p.version): p.acceptance_total for p in response.context["cl"].result_list}
        self.assertEqual(counts[("privacy", 1)], 3)
        self.assertEqual(counts[("content", 2)], 0)


class DeleteProtectionTests(PolicyAdminTestCase):
    def test_published_policy_cannot_be_deleted(self):
        published = Policy.objects.get(code="privacy", version=1)
        self.assertEqual(self.client.get(self.url("delete", published.pk)).status_code, 403)
        self.client.post(self.url("delete", published.pk), {"post": "yes"})
        self.assertTrue(Policy.objects.filter(pk=published.pk).exists())

    def test_draft_can_be_deleted(self):
        draft = create_next_draft("privacy")
        self.client.post(self.url("delete", draft.pk), {"post": "yes"})
        self.assertFalse(Policy.objects.filter(pk=draft.pk).exists())

    def test_bulk_delete_is_not_available(self):
        published = Policy.objects.get(code="privacy", version=1)
        actions = admin.site._registry[Policy].get_actions(self.client.get(self.url("changelist")).wsgi_request)
        self.assertNotIn("delete_selected", actions)

        self.run_action("delete_selected", published)
        self.assertTrue(Policy.objects.filter(pk=published.pk).exists())


class StopWithoutFallbackTests(PolicyAdminTestCase):
    def test_stopping_the_current_version_does_not_revive_an_older_one(self):
        v2 = publish_draft(create_next_draft("privacy"))
        self.run_action("stop_policy", v2)
        self.assertFalse(get_current_policies().filter(code="privacy").exists())

    def test_reactivating_restores_the_latest_published_version(self):
        v2 = publish_draft(create_next_draft("privacy"))
        self.run_action("stop_policy", v2)
        self.run_action("reactivate_policy", v2)
        self.assertEqual(get_current_policies().get(code="privacy").pk, v2.pk)

    def test_a_stopped_draft_cannot_be_published(self):
        draft = create_next_draft("privacy")
        self.run_action("stop_policy", draft)
        self.run_action("publish", draft)
        draft.refresh_from_db()
        self.assertIsNone(draft.published_at)

    def test_older_draft_cannot_be_published_over_a_newer_version(self):
        old_draft = create_next_draft("privacy")
        Policy.objects.create(code="privacy", version=3, title="t", content="c")
        self.run_action("publish", old_draft)
        old_draft.refresh_from_db()
        self.assertIsNone(old_draft.published_at)


class AcceptanceAdminTests(PolicyAdminTestCase):
    def test_acceptance_admin_stays_read_only(self):
        acceptance = accept_policy(create_account(username="reader"), Policy.objects.get(code="privacy", version=1))
        model_admin = admin.site._registry[PolicyAcceptance]
        request = self.client.get(reverse("admin:accounts_policyacceptance_changelist")).wsgi_request
        self.assertFalse(model_admin.has_add_permission(request))
        self.assertFalse(model_admin.has_change_permission(request, acceptance))
        self.assertFalse(model_admin.has_delete_permission(request, acceptance))
        self.assertEqual(self.client.get(reverse("admin:accounts_policyacceptance_add")).status_code, 403)

    def test_acceptances_filter_by_version_and_date(self):
        response = self.client.get(reverse("admin:accounts_policyacceptance_changelist"), {"policy_version": "1"})
        self.assertEqual(response.status_code, 200)
        filters = {spec.title for spec in response.context["cl"].filter_specs}
        self.assertEqual(len(filters), 3)


class SeededDataTests(PolicyAdminTestCase):
    def test_admin_pages_leave_seeded_policies_unchanged(self):
        before = list(Policy.objects.order_by("pk").values())
        self.client.get(self.url("changelist"))
        for policy in Policy.objects.all():
            self.client.get(self.url("change", policy.pk))
        self.assertEqual(list(Policy.objects.order_by("pk").values()), before)
        self.assertEqual(set(Policy.objects.values_list("code", flat=True)), SEEDED_CODES)
        self.assertTrue(all(self.status_label(p) == "حالية" for p in Policy.objects.all()))
