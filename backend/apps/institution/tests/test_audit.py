from datetime import date
from unittest import mock

from django.contrib.auth.models import Permission
from django.core.exceptions import ValidationError
from django.test import TestCase
from django.urls import reverse
from rest_framework.test import APIClient
from rest_framework_simplejwt.tokens import RefreshToken

from apps.accounts.models import User
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.institution import services
from apps.institution.models import (
    Institution,
    InstitutionAlias,
    InstitutionLeadership,
    InstitutionLeadershipPosition,
    InstitutionType,
)
from core.system_actor import system_actor

from .helpers import institution, institution_type, position

CREATE, UPDATE = AuditLog.Action.CREATE, AuditLog.Action.UPDATE


def logs():
    return AuditLog.objects.filter(target_content_type__app_label="institution")


def events():
    return list(logs().order_by("id").values_list("action", "target_content_type__model", "target_object_id"))


def failing_on_call(number):
    calls = []

    def fake(*args, **kwargs):
        calls.append(1)
        if len(calls) == number:
            raise RuntimeError("audit write failed")
        return record_event(*args, **kwargs)

    return mock.patch("apps.institution.services.record_event", side_effect=fake)


class InstitutionServiceTests(TestCase):
    def setUp(self):
        self.actor = create_account(username="institution.manager")
        self.kind = institution_type()

    def test_create_records_one_create_by_the_actor(self):
        created = services.create_institution(
            actor=self.actor, institution_type=self.kind, name_ar="جامعة البصرة", name_en="University of Basrah"
        )
        log = logs().get()
        self.assertEqual((log.action, log.target, log.actor, log.changes), (CREATE, created, self.actor, None))

    def test_invalid_create_saves_and_records_nothing(self):
        with self.assertRaises(ValidationError):
            services.create_institution(
                actor=self.actor, institution_type=self.kind, name_ar="جامعة", name_en="U", established_year=3000
            )
        self.assertFalse(Institution.objects.exists())
        self.assertFalse(logs().exists())

    def test_update_records_the_changed_fields_only(self):
        record = institution(self.kind)
        services.update_institution(
            institution=record, actor=self.actor, name_en="Baghdad University", established_year=1957, is_active=True
        )
        log = logs().get()
        self.assertEqual((log.action, log.target, log.actor), (UPDATE, record, self.actor))
        self.assertEqual(
            log.changes,
            {
                "name_en": {"old": "University of Baghdad", "new": "Baghdad University"},
                "established_year": {"old": None, "new": "1957"},
            },
        )

    def test_update_without_a_change_records_no_diff(self):
        record = institution(self.kind)
        services.update_institution(institution=record, actor=self.actor, name_ar=record.name_ar)
        self.assertIsNone(logs().get().changes)

    def test_invalid_update_is_rolled_back_with_no_event(self):
        record = institution(self.kind)
        with self.assertRaises(ValidationError):
            services.update_institution(institution=record, actor=self.actor, established_year=3000)
        record.refresh_from_db()
        self.assertIsNone(record.established_year)
        self.assertFalse(logs().exists())

    def test_a_failed_audit_write_undoes_the_institution(self):
        with failing_on_call(1), self.assertRaises(RuntimeError):
            services.create_institution(institution_type=self.kind, name_ar="جامعة", name_en="U")
        self.assertFalse(Institution.objects.exists())


class LeadershipServiceTests(TestCase):
    def setUp(self):
        self.actor = create_account(username="leadership.manager")
        self.institution = institution(institution_type())
        self.president = position()

    def appoint(self, start, name="الرئيس", **kwargs):
        return services.appoint_institution_leader(
            institution=self.institution, position=self.president, start_date=start, full_name_ar=name,
            actor=self.actor, **kwargs,
        )

    def test_first_appointment_records_one_create(self):
        term = self.appoint(date(2020, 1, 1))
        self.assertEqual(events(), [(CREATE, "institutionleadership", term.pk)])
        self.assertEqual(logs().get().actor, self.actor)

    def test_succession_records_the_closed_term_then_the_new_one(self):
        first = self.appoint(date(2020, 1, 1))
        second = self.appoint(date(2024, 1, 1), name="الخلف")
        self.assertEqual(
            events()[1:],
            [(UPDATE, "institutionleadership", first.pk), (CREATE, "institutionleadership", second.pk)],
        )
        closing = logs().filter(action=UPDATE).get()
        self.assertEqual(closing.changes, {"end_date": {"old": None, "new": "2023-12-31"}})
        self.assertEqual(set(logs().values_list("actor", flat=True)), {self.actor.pk})

    def test_a_successor_starting_too_early_changes_and_records_nothing(self):
        first = self.appoint(date(2020, 1, 1))
        for start in (date(2020, 1, 1), date(2019, 6, 1)):
            with self.subTest(start=start), self.assertRaises(ValidationError):
                self.appoint(start)
        first.refresh_from_db()
        self.assertIsNone(first.end_date)
        self.assertEqual(len(events()), 1)

    def test_an_invalid_successor_leaves_the_current_term_open(self):
        first = self.appoint(date(2020, 1, 1))
        with self.assertRaises(ValidationError):
            self.appoint(date(2024, 1, 1), name="")
        first.refresh_from_db()
        self.assertIsNone(first.end_date)
        self.assertEqual(InstitutionLeadership.objects.count(), 1)
        self.assertEqual(len(events()), 1)

    def test_a_failed_audit_write_undoes_the_whole_succession(self):
        first = self.appoint(date(2020, 1, 1))
        with failing_on_call(2), self.assertRaises(RuntimeError):
            self.appoint(date(2024, 1, 1), name="الخلف")
        first.refresh_from_db()
        self.assertIsNone(first.end_date)
        self.assertEqual(InstitutionLeadership.objects.count(), 1)
        self.assertEqual(len(events()), 1)

    def test_ending_a_term_records_one_update(self):
        term = self.appoint(date(2020, 1, 1))
        services.end_institution_leadership(leadership=term, end_date=date(2022, 6, 30), actor=self.actor)
        log = logs().filter(action=UPDATE).get()
        self.assertEqual((log.target, log.actor), (term, self.actor))
        self.assertEqual(log.changes, {"end_date": {"old": None, "new": "2022-06-30"}})

    def test_ending_a_term_twice_is_refused_and_recorded_once(self):
        term = self.appoint(date(2020, 1, 1))
        services.end_institution_leadership(leadership=term, end_date=date(2022, 6, 30), actor=self.actor)
        with self.assertRaises(ValidationError) as refused:
            services.end_institution_leadership(leadership=term, end_date=date(2023, 1, 1), actor=self.actor)
        self.assertEqual(refused.exception.message_dict, {"end_date": ["هذه الفترة منتهية بالفعل."]})
        term.refresh_from_db()
        self.assertEqual(term.end_date, date(2022, 6, 30))
        self.assertEqual(logs().filter(action=UPDATE).count(), 1)

    def test_ending_before_the_start_changes_and_records_nothing(self):
        term = self.appoint(date(2020, 1, 1))
        with self.assertRaises(ValidationError):
            services.end_institution_leadership(leadership=term, end_date=date(2019, 12, 31), actor=self.actor)
        term.refresh_from_db()
        self.assertIsNone(term.end_date)
        self.assertFalse(logs().filter(action=UPDATE).exists())

    def test_a_failed_audit_write_keeps_the_term_open(self):
        term = self.appoint(date(2020, 1, 1))
        with failing_on_call(1), self.assertRaises(RuntimeError):
            services.end_institution_leadership(leadership=term, end_date=date(2022, 6, 30))
        term.refresh_from_db()
        self.assertIsNone(term.end_date)

    def test_without_an_actor_the_event_is_still_recorded(self):
        term = services.appoint_institution_leader(
            institution=self.institution, position=self.president, start_date=date(2020, 1, 1), full_name_en="A"
        )
        log = logs().get()
        self.assertEqual((log.target, log.actor), (term, None))


def url(model, view, *args):
    return reverse(f"admin:institution_{model}_{view}", args=args)


INLINES = {
    f"{prefix}-{key}": value
    for prefix in ("aliases", "leaderships")
    for key, value in (("TOTAL_FORMS", 0), ("INITIAL_FORMS", 0), ("MIN_NUM_FORMS", 0), ("MAX_NUM_FORMS", 1000))
}


class AdminAuditTests(TestCase):
    def setUp(self):
        self.admin = User.objects.create_superuser(username="root", password="Asbat-Admin-2026")
        self.client.force_login(self.admin)
        self.kind = institution_type()

    def assert_events(self, expected):
        self.assertEqual(events(), expected)
        self.assertEqual(set(logs().values_list("actor", flat=True)), {self.admin.pk})
        self.assertFalse(logs().exclude(changes=None).filter(action=CREATE).exists())

    def lookup_form(self, code, **changes):
        return {"code": code, "name_ar": "اسم", "name_en": "Name", "is_active": "on", **changes}

    def institution_form(self, **changes):
        return {"institution_type": self.kind.pk, "name_ar": "جامعة الكوفة", "name_en": "University of Kufa",
                "is_active": "on", **INLINES, **changes}

    def test_lookups_record_create_and_update_without_a_diff(self):
        for model, lookup in (("institutiontype", InstitutionType), ("institutionleadershipposition", InstitutionLeadershipPosition)):
            with self.subTest(model=model):
                self.assertEqual(self.client.post(url(model, "add"), self.lookup_form("new-one")).status_code, 302)
                row = lookup.objects.get(code="new-one")
                self.assertEqual(
                    self.client.post(url(model, "change", row.pk), self.lookup_form("new-one", name_en="Renamed")).status_code,
                    302,
                )
                saved = logs().filter(target_object_id=row.pk, target_content_type__model=model).order_by("id")
                self.assertEqual([log.action for log in saved], [CREATE, UPDATE])
                self.assertEqual({log.changes for log in saved}, {None})
                self.assertEqual({log.actor for log in saved}, {self.admin})

    def test_list_editable_activation_is_recorded(self):
        response = self.client.post(
            url("institutiontype", "changelist"),
            {"form-TOTAL_FORMS": 1, "form-INITIAL_FORMS": 1, "form-0-id": self.kind.pk, "_save": "Save"},
        )
        self.assertEqual(response.status_code, 302)
        self.kind.refresh_from_db()
        self.assertFalse(self.kind.is_active)
        self.assert_events([(UPDATE, "institutiontype", self.kind.pk)])

    def test_institution_add_and_change_are_recorded(self):
        self.assertEqual(self.client.post(url("institution", "add"), self.institution_form()).status_code, 302)
        created = Institution.objects.get()
        data = self.institution_form(
            name_en="Kufa University",
            **{"aliases-TOTAL_FORMS": 1, "aliases-0-alias": "جامعه الكوفه", "aliases-0-institution": created.pk},
        )
        self.assertEqual(self.client.post(url("institution", "change", created.pk), data).status_code, 302)
        self.assertTrue(InstitutionAlias.objects.filter(institution=created).exists())
        self.assert_events([(CREATE, "institution", created.pk), (UPDATE, "institution", created.pk)])
        self.assertIsNone(logs().get(action=UPDATE).changes)

    def test_an_invalid_form_records_nothing(self):
        response = self.client.post(url("institution", "add"), self.institution_form(established_year=3000))
        self.assertEqual(response.status_code, 200)
        self.assertFalse(logs().exists())

    def test_a_failed_audit_write_undoes_the_admin_save(self):
        with failing_on_call(1), self.assertRaises(RuntimeError):
            self.client.post(url("institutiontype", "add"), self.lookup_form("doomed"))
        self.assertFalse(InstitutionType.objects.filter(code="doomed").exists())

    def test_appointing_and_ending_through_admin_are_recorded(self):
        record = institution(self.kind)
        president = position()
        form = {"institution": record.pk, "position": president.pk, "full_name_ar": "أ", "full_name_en": "",
                "start_date": "2020-01-01"}
        self.assertEqual(self.client.post(url("institutionleadership", "add"), form).status_code, 302)
        self.assertEqual(
            self.client.post(url("institutionleadership", "add"), {**form, "full_name_ar": "ب", "start_date": "2024-01-01"}).status_code,
            302,
        )
        first, second = InstitutionLeadership.objects.order_by("start_date")
        self.assertEqual(self.client.post(url("institutionleadership", "change", second.pk), {"end_date": "2025-01-01"}).status_code, 302)
        self.client.post(url("institutionleadership", "change", second.pk), {"end_date": "2026-01-01"})
        self.assert_events([
            (CREATE, "institutionleadership", first.pk),
            (UPDATE, "institutionleadership", first.pk),
            (CREATE, "institutionleadership", second.pk),
            (UPDATE, "institutionleadership", second.pk),
        ])

    def test_a_rejected_appointment_records_nothing(self):
        record = institution(self.kind)
        services.appoint_institution_leader(
            institution=record, position=position(), start_date=date(2020, 1, 1), full_name_ar="أ"
        )
        before = events()
        response = self.client.post(url("institutionleadership", "add"), {
            "institution": record.pk, "position": InstitutionLeadershipPosition.objects.get().pk,
            "full_name_ar": "ب", "full_name_en": "", "start_date": "2019-01-01",
        })
        self.assertEqual(response.status_code, 200)
        self.assertEqual(events(), before)


class AdminPermissionTests(TestCase):
    def setUp(self):
        self.kind = institution_type()

    def test_staff_without_permission_cannot_write_or_create_events(self):
        staff = create_account(username="staff.only", is_staff=True, actor=system_actor("test setup"))
        self.client.force_login(staff)
        response = self.client.post(url("institutiontype", "add"), {"code": "x", "name_ar": "س", "name_en": "X"})
        self.assertEqual(response.status_code, 403)
        self.assertFalse(logs().exists())

    def test_staff_with_the_add_permission_is_recorded_as_the_actor(self):
        staff = create_account(username="staff.writer", is_staff=True, actor=system_actor("test setup"))
        staff.user_permissions.add(Permission.objects.get(codename="add_institutiontype"))
        self.client.force_login(staff)
        response = self.client.post(
            url("institutiontype", "add"), {"code": "college", "name_ar": "كلية", "name_en": "College", "is_active": "on"}
        )
        self.assertEqual(response.status_code, 302)
        self.assertEqual(logs().get().actor, staff)

    def test_anonymous_is_sent_to_the_login_page(self):
        response = self.client.post(url("institutiontype", "add"), {"code": "x", "name_ar": "س", "name_en": "X"})
        self.assertEqual(response.status_code, 302)
        self.assertIn(reverse("admin:login"), response["Location"])
        self.assertFalse(logs().exists())


class ApiAuditTests(TestCase):
    def test_reads_and_refused_writes_record_nothing(self):
        record = institution(institution_type())
        services.appoint_institution_leader(
            institution=record, position=position(), start_date=date(2020, 1, 1), full_name_ar="أ"
        )
        before = events()
        client = APIClient()
        client.credentials(
            HTTP_AUTHORIZATION=f"Bearer {RefreshToken.for_user(create_account(username='reader')).access_token}"
        )
        for path in ("/api/institutions/", f"/api/institutions/{record.pk}/", f"/api/institutions/{record.pk}/current-leadership/",
                     f"/api/institutions/{record.pk}/leadership-history/", "/api/institutions/types/",
                     "/api/institutions/leadership-positions/"):
            with self.subTest(path=path):
                self.assertEqual(client.get(path).status_code, 200)
        self.assertEqual(client.post("/api/institutions/", {}, format="json").status_code, 405)
        self.assertEqual(events(), before)
