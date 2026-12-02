import datetime
import threading
from unittest import mock

from django.contrib.auth import get_user_model
from django.contrib.auth.models import Permission as DjangoPermission
from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import connection, transaction
from django.test import Client, TestCase, TransactionTestCase
from django.urls import reverse

from apps.audit.models import AuditLog
from core.system_actor import system_actor

from . import services
from .models import Organisation, OrganisationStructureVersion
from .tests import make_organisation, make_structure_version

User = get_user_model()
SETUP = system_actor("test setup")
CODE = services.ACTIVATE_STRUCTURE_VERSION

# Activating a structure version (Phase 4C-1): an active superuser's or a SystemActor's, decided in the service on the
# account as stored, under its lock; a refusal is recorded after the rollback. A version's own create and edit are
# audited, and it never changes organisation.


def lock_waiters():
    """Sessions of this database waiting on a lock. Read afresh: inside a transaction, PostgreSQL keeps the first
    reading of its activity statistics unless the snapshot is cleared."""
    with connection.cursor() as cursor:
        cursor.execute("SELECT pg_stat_clear_snapshot()")
        cursor.execute(
            "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() "
            "AND wait_event_type = 'Lock' AND pid <> pg_backend_pid()"
        )
        return cursor.fetchone()[0]


def refusals():
    return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, changes__code=CODE)


def staff(username):
    user = User.objects.create_user(username=username, password="pass12345", is_staff=True)
    user.user_permissions.add(*DjangoPermission.objects.filter(
        content_type__app_label="organisation", codename__endswith="organisationstructureversion"))
    return user


def version_form(version=None, **changes):
    data = {
        "organisation": str(version.organisation_id) if version else "",
        "name_en": version.name_en if version else "",
        "name_ar": (version.name_ar or "") if version else "",
        "effective_from": version.effective_from.isoformat() if version else "",
    }
    data.update(changes)
    return data


class ActivationFixture:
    def make_versions(self):
        self.org = make_organisation()
        self.active = make_structure_version(self.org)
        self.draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")

    def states(self):
        self.active.refresh_from_db()
        self.draft.refresh_from_db()
        return (self.active.is_active, self.active.effective_to, self.draft.is_active)


class ServiceTests(ActivationFixture, TestCase):
    def setUp(self):
        self.make_versions()
        self.root = User.objects.create_superuser(username="root", password="pass12345")

    def test_an_active_superuser_and_a_system_operation_activate(self):
        services.activate_structure_version(version=self.draft, actor=self.root)
        self.assertEqual(self.states()[0::2], (False, True))
        third = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2028, 1, 1), code_suffix="v3")
        self.assertTrue(services.activate_structure_version(version=third, actor=SETUP).is_active)
        self.assertFalse(refusals().exists())

    def test_anyone_else_is_refused_recorded_and_nothing_is_archived(self):
        clerk = staff("clerk")
        inactive_root = User.objects.create_superuser(username="old.root", password="pass12345", is_active=False)
        for actor in (clerk, inactive_root):
            with self.subTest(actor=actor.username), self.assertRaises(PermissionDenied):
                services.activate_structure_version(version=self.draft, actor=actor)
        self.assertEqual(self.states(), (True, None, False))
        self.assertFalse(AuditLog.objects.filter(action=AuditLog.Action.UPDATE).exists())
        entries = list(refusals().order_by("pk"))
        self.assertEqual([(entry.actor, entry.target_object_id, entry.changes["reason"]) for entry in entries],
                         [(clerk, self.draft.pk, services.SUPERUSER_ONLY), (inactive_root, self.draft.pk, services.SUPERUSER_ONLY)])

    def test_the_stored_account_decides_not_the_callers_copy(self):
        demoted = User.objects.create_superuser(username="demoted", password="pass12345")
        User.objects.filter(pk=demoted.pk).update(is_superuser=False)  # the copy in hand still says superuser
        self.assertTrue(demoted.is_superuser)
        with self.assertRaises(PermissionDenied):
            services.activate_structure_version(version=self.draft, actor=demoted)
        self.assertEqual(self.states(), (True, None, False))

    def test_no_actor_is_a_programming_error(self):
        with self.assertRaises(ImproperlyConfigured):
            services.activate_structure_version(version=self.draft, actor=None)
        with self.assertRaises(TypeError):
            services.activate_structure_version(version=self.draft)  # the actor is required

    def test_inside_a_callers_transaction_the_refusal_is_recorded_after_its_rollback(self):
        # Nested in a deciding block (the Admin's form), the record waits for the outer rollback; nothing of the
        # outer work survives
        clerk = staff("clerk")
        with self.assertRaises(PermissionDenied), services.deciding_block(clerk, None):
            OrganisationStructureVersion.objects.filter(pk=self.draft.pk).update(name_en="Changed by the outer work")
            services.activate_structure_version(version=self.draft, actor=clerk)
        self.draft.refresh_from_db()
        self.assertEqual(self.draft.name_en, "Structure v2")
        self.assertEqual(refusals().count(), 1)


class VersionSaveTests(ActivationFixture, TestCase):
    def setUp(self):
        self.make_versions()
        self.root = User.objects.create_superuser(username="root", password="pass12345")

    def test_creating_and_editing_are_audited_with_what_changed(self):
        new = OrganisationStructureVersion(organisation=self.org, name_en="Plan", name_ar="خطة", effective_from=datetime.date(2028, 1, 1))
        services.save_structure_version(version=new, actor=self.root)
        created = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=new.pk)
        self.assertEqual(created.changes, {"organisation": self.org.pk, "name_en": "Plan", "name_ar": "خطة", "effective_from": "2028-01-01"})
        new.name_en = "Plan B"
        services.save_structure_version(version=new, actor=self.root)
        updated = AuditLog.objects.get(action=AuditLog.Action.UPDATE, target_object_id=new.pk)
        self.assertEqual((updated.actor, updated.changes), (self.root, {"name_en": {"old": "Plan", "new": "Plan B"}}))
        services.save_structure_version(version=new, actor=self.root)  # nothing changed: nothing recorded
        self.assertEqual(AuditLog.objects.filter(target_object_id=new.pk).count(), 2)

    def test_a_version_stays_with_its_organisation(self):
        other = make_organisation(code="other")
        self.draft.organisation = other
        with self.assertRaises(ValidationError):
            services.save_structure_version(version=self.draft, actor=self.root)
        with self.assertRaises(ValidationError):
            self.draft.full_clean()  # the model's own rule
        self.assertEqual(OrganisationStructureVersion.objects.get(pk=self.draft.pk).organisation, self.org)

    def test_a_save_never_activates_or_archives(self):
        self.draft.is_active = True
        services.save_structure_version(version=self.draft, actor=self.root)
        self.assertEqual(self.states(), (True, None, False))

    def test_an_archived_version_is_not_edited(self):
        services.activate_structure_version(version=self.draft, actor=self.root)
        archived = OrganisationStructureVersion.objects.get(pk=self.active.pk)
        archived.name_en = "Rewritten"
        with self.assertRaises(ValidationError):
            services.save_structure_version(version=archived, actor=self.root)


class AdminTests(ActivationFixture, TestCase):
    def setUp(self):
        self.make_versions()
        self.clerk = staff("clerk")
        self.client = Client()
        self.client.force_login(self.clerk)

    def change_url(self, version):
        return reverse("admin:organisation_organisationstructureversion_change", args=[version.pk])

    def test_staff_are_not_offered_activation_and_a_forged_post_activates_nothing(self):
        form = self.client.get(self.change_url(self.draft)).context["adminform"].form
        self.assertNotIn("activate", form.fields)
        self.assertNotIn("organisation", form.fields)  # read-only on an existing version
        response = self.client.post(self.change_url(self.draft), version_form(self.draft, name_en="Renamed", activate="on",
                                                                               organisation=str(make_organisation(code="x").pk)))
        self.assertEqual(response.status_code, 302)
        self.draft.refresh_from_db()
        self.assertEqual((self.draft.name_en, self.draft.organisation_id), ("Renamed", self.org.pk))
        self.assertEqual(self.states(), (True, None, False))
        self.assertEqual(AuditLog.objects.get(action=AuditLog.Action.UPDATE, target_object_id=self.draft.pk).changes,
                         {"name_en": {"old": "Structure v2", "new": "Renamed"}})

    def test_staff_adding_a_version_is_audited_and_activates_nothing(self):
        response = self.client.post(reverse("admin:organisation_organisationstructureversion_add"),
                                    {"organisation": str(self.org.pk), "name_en": "Next", "name_ar": "التالي",
                                     "effective_from": "2028-01-01", "activate": "on"})
        self.assertEqual(response.status_code, 302)
        added = OrganisationStructureVersion.objects.get(name_en="Next")
        self.assertFalse(added.is_active)
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.CREATE, target_object_id=added.pk, actor=self.clerk).exists())
        self.assertEqual(self.states()[0], True)

    def test_a_refused_activation_from_the_page_rolls_everything_back_and_is_recorded(self):
        # The page is made to offer the box (as to a superuser demoted between the page and the save): the service
        # refuses, the version's own save on that page is rolled back too, and the refusal is recorded after it
        with mock.patch("apps.organisation.admin._active_superuser", return_value=True):
            response = self.client.post(reverse("admin:organisation_organisationstructureversion_add"),
                                        {"organisation": str(self.org.pk), "name_en": "Next", "name_ar": "التالي",
                                         "effective_from": "2028-01-01", "activate": "on"})
        self.assertEqual(response.status_code, 403)
        self.assertFalse(OrganisationStructureVersion.objects.filter(name_en="Next").exists())
        self.assertEqual(self.states(), (True, None, False))
        self.assertFalse(AuditLog.objects.filter(action=AuditLog.Action.CREATE).exists())
        refusal = refusals().get()
        self.assertEqual((refusal.actor, refusal.changes["reason"]), (self.clerk, services.SUPERUSER_ONLY))

    def test_an_active_superuser_activates_from_the_page(self):
        root = User.objects.create_superuser(username="root", password="pass12345")
        client = Client()
        client.force_login(root)
        self.assertIn("activate", client.get(self.change_url(self.draft)).context["adminform"].form.fields)
        response = client.post(self.change_url(self.draft), version_form(self.draft, activate="on"))
        self.assertEqual(response.status_code, 302)
        self.assertEqual(self.states(), (False, self.states()[1], True))
        self.assertFalse(refusals().exists())

    def test_other_admin_pages_keep_djangos_transaction(self):
        from django.contrib import admin as django_admin

        from .admin import OrganisationStructureVersionAdmin

        for model, model_admin in django_admin.site._registry.items():
            if model is not OrganisationStructureVersion:
                with self.subTest(model=model._meta.label):
                    self.assertIsNot(type(model_admin).changeform_view, OrganisationStructureVersionAdmin.changeform_view)


class ActivationRaceTests(TransactionTestCase):
    """Two activations of one organisation with none active yet: without the organisation's lock both would find
    nothing to archive and the second would break the one-active-version constraint. Both are held behind the lock,
    then run one after the other: one is active, the other archived, nothing fails."""

    serialized_rollback = True

    def test_two_activations_run_one_after_the_other(self):
        org = make_organisation()
        first = make_structure_version(org, is_active=False, code_suffix="a")
        second = make_structure_version(org, is_active=False, effective_from=datetime.date(2026, 6, 1), code_suffix="b")
        errors = []

        def activate(version):
            try:
                services.activate_structure_version(version=version, actor=SETUP)
            except Exception as error:  # noqa: BLE001 - reported to the test
                errors.append(error)
            finally:
                connection.close()

        with transaction.atomic():
            Organisation.objects.select_for_update().get(pk=org.pk)  # held: both activations wait for it
            workers = [threading.Thread(target=activate, args=(version,)) for version in (first, second)]
            for worker in workers:
                worker.start()
            deadline = datetime.datetime.now() + datetime.timedelta(seconds=5)
            while lock_waiters() < 2 and datetime.datetime.now() < deadline:
                pass
            self.assertGreaterEqual(lock_waiters(), 2)  # both are waiting for the organisation's lock
        for worker in workers:
            worker.join(10)
        self.assertEqual(errors, [])
        states = sorted(OrganisationStructureVersion.objects.filter(organisation=org).values_list("is_active", flat=True))
        self.assertEqual(states, [False, True])
        self.assertEqual(OrganisationStructureVersion.objects.filter(organisation=org, effective_to__isnull=False).count(), 1)
