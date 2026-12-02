import csv
import datetime
import io
import shutil
import tempfile

from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, override_settings
from rest_framework.test import APIClient

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.organisation import memberships
from apps.organisation.models import MembershipType
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit
from core.system_actor import system_actor

from . import insights, services
from .codes import ACTIVITY_CODES, CANCEL, MANAGE_TYPES, REGISTER, VIEW, VIEW_REPORTS
from .models import Activity, ActivityParticipant, ActivityType

SETUP = system_actor("activities test setup")
D = datetime.date
PDF = b"%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n"
API = "/api/activities/"


def pdf(name="certificate.pdf", extra=b""):
    return SimpleUploadedFile(name, PDF + extra, content_type="application/pdf")


class World:
    """كلية ← (المالية، التقنيات). المسجّل يملك التسجيل والعرض بنطاق المالية؛ alice وbob في المالية؛ carol في التقنيات."""

    def make_world(self):
        root = tempfile.mkdtemp(prefix="activities-tests-")
        self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        media = override_settings(MEDIA_ROOT=root)
        media.enable()
        self.addCleanup(media.disable)

        self.root_user = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        version = make_structure_version(make_organisation())
        kind = make_unit_type()
        self.college = unit(version, kind, "college", "College", "الكلية")
        self.finance = unit(version, kind, "finance", "Finance", "المالية", self.college)
        self.it = unit(version, kind, "it", "IT", "التقنيات", self.college)
        staff_type = UserType.objects.get_or_create(code="employee", defaults={"name": "موظف"})[0]
        make = lambda name: create_account(username=name, user_types=[staff_type], actor=SETUP)  # noqa: E731
        self.registrar, self.alice, self.bob, self.carol, self.outsider = (
            make(name) for name in ("registrar", "alice", "bob", "carol", "outsider"))
        self.since = D(2020, 1, 1)
        primary = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True, allows_multiple=False)
        for person in (self.registrar, self.alice, self.bob):
            memberships.add_membership(actor=SETUP, profile=person.profile, organisation_unit=self.finance,
                                       membership_type=primary, start_date=self.since)
        memberships.add_membership(actor=SETUP, profile=self.carol.profile, organisation_unit=self.it,
                                   membership_type=primary, start_date=self.since)
        self.codes = {entry.code: authorization_services.create_permission(actor=SETUP, code=entry.code, name_en=entry.name_en)
                      for entry in BUSINESS_CODES if entry.code in ACTIVITY_CODES}
        self.grant(self.registrar, self.role("registrar", [REGISTER, VIEW]), "UNIT", organisation_unit=self.finance)
        self.workshop = ActivityType.objects.create(code="workshop", name_ar="ورشة عمل", name_en="Workshop")
        self.conference = ActivityType.objects.create(code="conference", name_ar="مؤتمر", name_en="Conference")

    def role(self, code, names):
        role = authorization_services.create_role(actor=SETUP, code=code, name_en=code)
        for name in names:
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes[name])
        return role

    def grant(self, account, role, scope_type, **anchor):
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope, valid_from=self.since)

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def add(self, people=None, actor=None, uploads=(), acknowledge=False, note="", **extra):
        values = {"activity_type": self.workshop, "title": "ورشة السلامة", "start_date": D(2025, 3, 10),
                  "organizing_unit": self.finance, **extra}
        people = people if people is not None else [(self.alice.pk, "ATTENDEE")]
        return services.create(actor=actor or self.registrar, values=values, participants=people, uploads=uploads,
                               acknowledge=acknowledge, note=note)


class RegisterTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def test_one_activity_for_several_staff_with_roles_unit_on_the_day_and_audit(self):
        item = self.add([(self.alice.pk, "SPEAKER"), (self.bob.pk, "ATTENDEE"), (self.alice.pk, "SPEAKER")],
                        end_date=D(2025, 3, 12), hours="12.5", location="القاعة الكبرى", organizer="وزارة التعليم العالي")
        rows = sorted(item.participants.values_list("user_id", "role", "unit_at_activity_id"))
        self.assertEqual(rows, sorted([(self.alice.pk, "SPEAKER", self.finance.pk), (self.bob.pk, "ATTENDEE", self.finance.pk)]))
        self.assertEqual(item.days, 3)
        log = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=item.pk, target_content_type__model="activity")
        self.assertEqual(log.changes["participants"], sorted([[self.alice.pk, "SPEAKER"], [self.bob.pk, "ATTENDEE"]]))

    def test_dates_are_the_real_activity_dates_never_in_the_future_and_in_order(self):
        with self.assertRaises(ValidationError):
            self.add(start_date=D.today() + datetime.timedelta(days=1))
        with self.assertRaises(ValidationError):
            self.add(start_date=D(2025, 3, 10), end_date=D(2025, 3, 9))
        with self.assertRaises(ValidationError):
            self.add(people=[])

    def test_staff_outside_the_registrar_scope_are_refused_and_the_refusal_is_audited(self):
        before = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).count()
        with self.assertRaises(PermissionDenied):
            self.add([(self.alice.pk, "ATTENDEE"), (self.carol.pk, "ATTENDEE")])
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).count(), before + 1)
        self.assertFalse(Activity.objects.exists())
        with self.assertRaises(PermissionDenied):
            self.add(actor=self.outsider)

    def test_the_api_creates_with_several_participants_and_evidence_files(self):
        body = {"activity_type": self.workshop.pk, "title": "دورة", "start_date": "2025-04-01", "organizing_unit": self.finance.pk,
                "participants": '[{"user": %d, "role": "TRAINER"}, {"user": %d}]' % (self.alice.pk, self.bob.pk),
                "files": [pdf(), pdf("b.pdf", b"2")]}
        response = self.client_for(self.registrar).post(API, body, format="multipart")
        self.assertEqual(response.status_code, 201, response.content)
        data = response.json()
        self.assertEqual((len(data["participants"]), data["attachments_count"]), (2, 2))
        self.assertEqual({row["role"] for row in data["participants"]}, {"TRAINER", "ATTENDEE"})


class DuplicateTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.first = self.add(end_date=D(2025, 3, 12))

    def test_same_type_overlapping_days_and_a_shared_participant_needs_acknowledgement(self):
        with self.assertRaises(services.PossibleDuplicate) as found:
            self.add(title="عنوان آخر", start_date=D(2025, 3, 11))
        self.assertEqual(found.exception.rows[0]["reasons"], ["shared_participants"])
        with self.assertRaises(ValidationError):
            self.add(title="عنوان آخر", start_date=D(2025, 3, 11), acknowledge=True, note=" ")
        item = self.add(title="عنوان آخر", start_date=D(2025, 3, 11), acknowledge=True, note="جلسة ثانية مختلفة")
        self.assertEqual((item.duplicate_acknowledged, item.duplicate_note), (True, "جلسة ثانية مختلفة"))

    def test_other_type_other_days_or_cancelled_are_not_similar(self):
        self.add(activity_type=self.conference, start_date=D(2025, 3, 11))
        self.add(start_date=D(2025, 3, 13))
        self.grant(self.registrar, self.role("canceller", [CANCEL]), "UNIT", organisation_unit=self.finance)
        services.cancel(actor=self.registrar, activity=self.first, reason="سُجّل خطأً")
        self.add(start_date=D(2025, 3, 11))

    def test_same_title_with_other_people_is_similar_and_the_check_endpoint_writes_nothing(self):
        response = self.client_for(self.registrar).post(f"{API}check/", {
            "activity_type": self.workshop.pk, "title": "ورشة  السلامة", "start_date": "2025-03-10",
            "participants": [{"user": self.bob.pk}]}, format="json")
        self.assertEqual(response.json()["possible"][0]["reasons"], ["same_title"])
        self.assertEqual(Activity.objects.count(), 1)


class EditCancelTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.item = self.add()

    def test_edits_keep_old_and_new_values_in_the_history(self):
        services.update(actor=self.registrar, activity=self.item, values={"title": "ورشة الإسعافات"},
                        participants=[(self.alice.pk, "PRESENTER"), (self.bob.pk, "ATTENDEE")])
        history = self.client_for(self.registrar).get(f"{API}{self.item.pk}/").json()["history"]
        self.assertEqual([row["code"] for row in history], ["created", "edited"])
        fields = {row["field"]: (row["old"], row["new"]) for row in history[1]["changes"]}
        self.assertEqual(fields["title"], ("ورشة السلامة", "ورشة الإسعافات"))
        self.assertEqual(fields["participants"][1], sorted([[self.alice.pk, "PRESENTER"], [self.bob.pk, "ATTENDEE"]]))

    def test_cancel_needs_a_reason_and_its_own_permission_and_a_cancelled_activity_is_frozen(self):
        with self.assertRaises(PermissionDenied):
            services.cancel(actor=self.registrar, activity=self.item, reason="خطأ")
        self.grant(self.registrar, self.role("canceller", [CANCEL]), "UNIT", organisation_unit=self.finance)
        with self.assertRaises(ValidationError):
            services.cancel(actor=self.registrar, activity=self.item, reason=" ")
        services.cancel(actor=self.registrar, activity=self.item, reason="سُجّل مرتين")
        self.item.refresh_from_db()
        self.assertEqual(self.item.state, "CANCELLED")
        with self.assertRaises(ValidationError):
            services.update(actor=self.registrar, activity=self.item, values={"title": "x"})


class VisibilityTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.mine = self.add()
        self.theirs = self.add([(self.carol.pk, "ATTENDEE")], actor=self.root_user, organizing_unit=self.it, title="نشاط التقنيات")

    def test_each_sees_their_scope_only_and_others_get_404_or_403(self):
        client = self.client_for(self.registrar)
        self.assertEqual([row["id"] for row in client.get(API).json()["results"]], [self.mine.pk])
        self.assertEqual(client.get(f"{API}{self.theirs.pk}/").status_code, 404)
        self.assertEqual(self.client_for(self.outsider).get(API).status_code, 403)
        self.assertEqual(self.client_for(self.root_user).get(API).json()["count"], 2)

    def test_evidence_opens_for_viewers_and_participants_only(self):
        item = self.add([(self.bob.pk, "ATTENDEE")], uploads=[pdf()], title="أخرى", start_date=D(2025, 5, 1))
        attachment = item.attachments.get()
        url = f"{API}{item.pk}/attachments/{attachment.pk}/file/"
        self.assertEqual(self.client_for(self.registrar).get(url).status_code, 200)
        self.assertEqual(self.client_for(self.bob).get(url).status_code, 200)
        self.assertEqual(self.client_for(self.carol).get(url).status_code, 404)
        self.assertTrue(AuditLog.objects.filter(changes__event="activity_attachment_downloaded").exists())


class StatisticsTests(World, TestCase):
    """أعداد حقيقية من القاعدة، على تاريخ النشاط، ضمن النطاق، والملغى مستبعد."""

    def setUp(self):
        self.make_world()
        self.grant(self.registrar, self.role("reports", [VIEW_REPORTS]), "SUBTREE", organisation_unit=self.college)
        self.dec = self.add([(self.alice.pk, "SPEAKER"), (self.bob.pk, "ATTENDEE")], start_date=D(2025, 12, 31), hours="4",
                            title="آخر يوم في السنة", uploads=[pdf()])
        self.jan = self.add([(self.alice.pk, "ATTENDEE")], activity_type=self.conference, start_date=D(2026, 1, 1), hours="2",
                            title="أول يوم في السنة")
        self.it_one = self.add([(self.carol.pk, "TRAINER")], actor=self.root_user, organizing_unit=self.it,
                               start_date=D(2026, 1, 15), title="نشاط التقنيات")
        self.cancelled = self.add([(self.bob.pk, "ATTENDEE")], actor=self.root_user, start_date=D(2026, 1, 20), title="ملغى")
        services.cancel(actor=self.root_user, activity=self.cancelled, reason="لم يُعقد")

    def report(self, **params):
        response = self.client_for(self.registrar).get(f"{API}reports/", params)
        self.assertEqual(response.status_code, 200, response.content)
        return response.json()

    def test_totals_count_distinct_employees_not_participation_rows(self):
        data = self.report()
        self.assertEqual(data["totals"], {"activities": 3, "participations": 4, "employees": 3, "hours": 6.0, "without_evidence": 2})
        self.assertEqual({row["name_en"]: (row["activities"], row["employees"]) for row in data["by_type"]},
                         {"Workshop": (2, 3), "Conference": (1, 1)})
        self.assertEqual(data["top_employees"][0]["id"], self.alice.pk)
        self.assertEqual(data["top_employees"][0]["activities"], 2)

    def test_years_and_months_follow_the_activity_date_with_exact_edges(self):
        data = self.report()
        self.assertEqual(data["by_year"], [{"year": 2025, "activities": 1}, {"year": 2026, "activities": 2}])
        self.assertEqual(data["by_month"], [{"year": 2025, "month": 12, "activities": 1}, {"year": 2026, "month": 1, "activities": 2}])
        self.assertEqual(self.report(year="2025")["totals"]["activities"], 1)
        self.assertEqual(self.report(**{"from": "2025-12-31", "to": "2025-12-31"})["totals"]["activities"], 1)
        self.assertEqual(self.report(**{"from": "2026-01-01", "to": "2026-01-14"})["totals"]["activities"], 1)
        self.assertEqual(self.report(**{"from": "2026-01-02", "to": "2026-01-14"})["totals"]["activities"], 0)
        self.assertEqual(self.report(year="2026", month="1")["totals"]["activities"], 2)

    def test_units_roll_up_to_the_college_and_a_unit_filter_counts_its_people_only(self):
        by_unit = {row["id"]: (row["activities"], row["employees"]) for row in self.report()["by_unit"]}
        self.assertEqual(by_unit, {self.finance.pk: (2, 2), self.it.pk: (1, 1)})
        self.assertEqual(self.report(unit=str(self.college.pk))["totals"]["employees"], 3)
        finance = self.report(unit=str(self.finance.pk))
        self.assertEqual((finance["totals"]["activities"], finance["totals"]["employees"]), (2, 2))
        self.assertEqual(self.report(unit=str(self.college.pk), subunits="false")["totals"]["activities"], 0)

    def test_filters_by_type_employee_role_and_missing_evidence(self):
        self.assertEqual(self.report(type=str(self.conference.pk))["totals"]["activities"], 1)
        self.assertEqual(self.report(employee=str(self.bob.pk))["totals"], {
            "activities": 1, "participations": 1, "employees": 1, "hours": 4.0, "without_evidence": 0})
        self.assertEqual(self.report(role="TRAINER")["totals"]["activities"], 1)
        self.assertEqual(self.report(no_attachment="true")["totals"]["activities"], 2)

    def test_reports_respect_the_scope_and_need_their_own_permission(self):
        self.grant(self.alice, self.role("finance-reports", [VIEW_REPORTS]), "UNIT", organisation_unit=self.finance)
        data = self.client_for(self.alice).get(f"{API}reports/").json()
        self.assertEqual(data["totals"]["activities"], 2)  # نشاط التقنيات خارج نطاقها
        self.assertEqual(self.client_for(self.bob).get(f"{API}reports/").status_code, 403)
        self.assertEqual(self.client_for(self.bob).get(f"{API}reports/export/").status_code, 403)

    def test_an_empty_selection_gives_zeros_not_invented_numbers(self):
        data = self.report(year="2019")
        self.assertEqual(data["totals"], {"activities": 0, "participations": 0, "employees": 0, "hours": 0.0, "without_evidence": 0})
        self.assertEqual((data["by_type"], data["by_month"], data["by_unit"]), ([], [], []))

    def test_detail_and_summary_exports_follow_the_filters_and_are_audited(self):
        response = self.client_for(self.registrar).get(f"{API}reports/export/", {"year": "2026"})
        self.assertEqual(response.status_code, 200)
        self.assertTrue(response.content.startswith("﻿".encode()))
        rows = list(csv.reader(io.StringIO(response.content.decode("utf-8-sig"))))
        self.assertEqual(rows[0], insights.DETAIL_HEADERS)
        self.assertEqual(sorted(row[0] for row in rows[1:]), sorted([str(self.jan.pk), str(self.it_one.pk)]))
        summary = self.client_for(self.registrar).get(f"{API}reports/export/", {"kind": "summary"}).content.decode("utf-8-sig")
        self.assertIn("الإجمالي,النشاطات,3,3", summary)
        self.assertEqual(AuditLog.objects.filter(changes__event="activities_exported").count(), 2)

    def test_the_list_counts_and_the_employee_record_with_yearly_totals(self):
        client = self.client_for(self.registrar)
        page = client.get(API, {"year": "2026"}).json()
        self.assertEqual(page["stats"], {"total": 2, "ACTIVE": 1, "CANCELLED": 1})
        record = client.get(f"{API}people/{self.alice.pk}/").json()
        self.assertEqual(record["yearly"], [{"year": 2026, "activities": 1, "hours": 2.0}, {"year": 2025, "activities": 1, "hours": 4.0}])
        self.assertEqual({row["role"] for row in record["results"]}, {"SPEAKER", "ATTENDEE"})


class TypeTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def test_types_are_managed_with_a_global_permission_only_and_audited(self):
        self.assertEqual(self.client_for(self.registrar).post(f"{API}types/", {"code": "course", "name_ar": "دورة"}).status_code, 403)
        self.grant(self.registrar, self.role("types", [MANAGE_TYPES]), "GLOBAL")
        response = self.client_for(self.registrar).post(f"{API}types/", {"code": "course", "name_ar": "دورة"})
        self.assertEqual(response.status_code, 201, response.content)
        self.client_for(self.registrar).post(f"{API}types/{response.json()['id']}/", {"is_active": "false"})
        self.assertFalse(ActivityType.objects.get(code="course").is_active)
        self.assertEqual(AuditLog.objects.filter(target_content_type__model="activitytype").count(), 2)

    def test_an_inactive_type_cannot_be_used_for_new_activities(self):
        self.workshop.is_active = False
        self.workshop.save()
        with self.assertRaises(ValidationError):
            self.add()
        self.assertEqual(ActivityParticipant.objects.count(), 0)


class ScopeLeakTests(World, TestCase):
    """نشاط مسجَّل في وحدة ضمن نطاقي، ومشارك فيه موظف خارج نطاقي: لا يظهر اسمه ولا يُعدّ في إحصاءاتي وتصديري."""

    def setUp(self):
        self.make_world()
        self.item = self.add([(self.alice.pk, "ATTENDEE"), (self.carol.pk, "SPEAKER")], actor=self.root_user)
        self.grant(self.bob, self.role("finance-reports", [VIEW_REPORTS]), "UNIT", organisation_unit=self.finance)

    def test_out_of_scope_participants_are_not_counted_named_or_exported(self):
        data = self.client_for(self.bob).get(f"{API}reports/").json()
        self.assertEqual(data["totals"]["activities"], 1)
        self.assertEqual((data["totals"]["employees"], data["totals"]["participations"]), (1, 1))
        self.assertEqual([row["id"] for row in data["top_employees"]], [self.alice.pk])
        self.assertEqual([row["id"] for row in data["by_unit"]], [self.finance.pk])
        self.assertEqual([row["employees"] for row in data["by_type"]], [1])
        body = self.client_for(self.bob).get(f"{API}reports/export/").content.decode("utf-8-sig")
        self.assertNotIn("carol", body)
        self.assertIn("alice", body)

    def test_a_global_reporter_still_sees_everyone(self):
        self.grant(self.bob, self.role("all-reports", [VIEW_REPORTS]), "GLOBAL")
        self.assertEqual(self.client_for(self.bob).get(f"{API}reports/").json()["totals"]["employees"], 2)


class HiddenParticipantTests(World, TestCase):
    """مسجّل المالية يدير نشاط وحدته، لكن لا يرى ولا يحذف ولا يغيّر مشاركاً من التقنيات."""

    def setUp(self):
        self.make_world()
        self.item = self.add([(self.alice.pk, "ATTENDEE"), (self.carol.pk, "SPEAKER")], actor=self.root_user)

    def detail(self, account):
        return self.client_for(account).get(f"{API}{self.item.pk}/").json()

    def test_the_detail_counts_out_of_scope_participants_without_any_of_their_data(self):
        data = self.detail(self.registrar)
        self.assertEqual([row["id"] for row in data["participants"]], [self.alice.pk])
        self.assertEqual((data["participants_count"], data["hidden_participants"]), (2, 1))
        self.assertNotIn("carol", str(data))
        self.assertTrue(data["can_edit"])
        everyone = self.detail(self.root_user)
        self.assertEqual((len(everyone["participants"]), everyone["hidden_participants"]), (2, 0))

    def test_editing_keeps_the_hidden_participant_untouched(self):
        services.update(actor=self.registrar, activity=self.item, values={"title": "عنوان جديد"},
                        participants=[(self.alice.pk, "PRESENTER"), (self.bob.pk, "ATTENDEE")])
        rows = dict(self.item.participants.values_list("user_id", "role"))
        self.assertEqual(rows, {self.alice.pk: "PRESENTER", self.bob.pk: "ATTENDEE", self.carol.pk: "SPEAKER"})
        services.update(actor=self.registrar, activity=self.item, values={"hours": "3"})
        self.assertEqual(self.item.participants.count(), 3)
        # إرسال الموظف الخفي صراحةً يمر بفحص النطاق فيُرفض.
        with self.assertRaises(PermissionDenied):
            services.update(actor=self.registrar, activity=self.item, values={}, participants=[(self.carol.pk, "ATTENDEE")])
        services.update(actor=self.registrar, activity=self.item, values={}, participants=[])
        self.assertEqual(list(self.item.participants.values_list("user_id", flat=True)), [self.carol.pk])

    def test_the_history_shows_no_ids_of_hidden_participants(self):
        services.update(actor=self.registrar, activity=self.item, values={}, participants=[(self.alice.pk, "TRAINER")])
        history = self.detail(self.registrar)["history"]
        values = [change for row in history for change in row["changes"] if change["field"] == "participants"]
        self.assertEqual(values, [{"field": "participants", "old": [[self.alice.pk, "ATTENDEE"]], "new": [[self.alice.pk, "TRAINER"]]}])
        self.assertNotIn(self.carol.pk, [entry[0] for change in values for entry in change["old"] + change["new"]])

    def test_the_employee_record_and_search_do_not_reveal_out_of_scope_staff(self):
        client = self.client_for(self.registrar)
        self.assertEqual(client.get(f"{API}people/{self.carol.pk}/").status_code, 404)
        self.assertEqual(client.get(f"{API}people/{self.alice.pk}/").status_code, 200)
        for params in ({"employee": "carol"}, {"employee": str(self.carol.pk)}, {"q": "carol"}, {"role": "SPEAKER"},
                       {"unit": str(self.it.pk)}):
            self.assertEqual(client.get(API, params).json()["count"], 0, params)
        self.assertEqual(client.get(API, {"employee": "alice"}).json()["count"], 1)
        self.assertEqual(self.client_for(self.root_user).get(API, {"employee": "carol"}).json()["count"], 1)


class CalendarSpanTests(World, TestCase):
    """التقويم يعرض النشاط في كل شهر تتقاطع معه أيامه؛ الإحصاءات تبقى على تاريخ البداية."""

    def setUp(self):
        self.make_world()
        self.grant(self.registrar, self.role("reports", [VIEW_REPORTS]), "UNIT", organisation_unit=self.finance)
        self.new_year = self.add(start_date=D(2025, 12, 30), end_date=D(2026, 1, 2), title="يمتد بين سنتين")
        self.feb = self.add(start_date=D(2026, 1, 31), end_date=D(2026, 2, 1), title="يمتد بين شهرين")
        self.single = self.add(start_date=D(2026, 2, 28), title="يوم واحد آخر الشهر")

    def month(self, start, end):
        rows = self.client_for(self.registrar).get(API, {"span_from": start, "span_to": end, "page_size": 200}).json()["results"]
        return sorted(row["id"] for row in rows)

    def test_activities_spanning_months_and_years_show_in_each_month_they_touch(self):
        self.assertEqual(self.month("2025-12-01", "2025-12-31"), [self.new_year.pk])
        self.assertEqual(self.month("2026-01-01", "2026-01-31"), sorted([self.new_year.pk, self.feb.pk]))
        self.assertEqual(self.month("2026-02-01", "2026-02-28"), sorted([self.feb.pk, self.single.pk]))
        self.assertEqual(self.month("2026-03-01", "2026-03-31"), [])
        self.assertEqual(self.month("2025-11-01", "2025-11-30"), [])

    def test_reports_still_count_each_activity_once_by_its_start_date(self):
        report = self.client_for(self.registrar).get(f"{API}reports/", {"span_from": "2026-01-01", "span_to": "2026-01-31"}).json()
        self.assertEqual(report["by_month"], [
            {"year": 2025, "month": 12, "activities": 1}, {"year": 2026, "month": 1, "activities": 1},
            {"year": 2026, "month": 2, "activities": 1}])
        january = self.client_for(self.registrar).get(f"{API}reports/", {"from": "2026-01-01", "to": "2026-01-31"}).json()
        self.assertEqual(january["totals"]["activities"], 1)


class NotifyTests(World, TestCase):
    """إضافة المشارك تُشعره، وإلغاء النشاط يُشعر المشاركين؛ والمسجِّل لا يُشعَر بعمله."""

    def setUp(self):
        self.make_world()

    def test_participants_are_told_when_added_and_when_cancelled(self):
        from apps.notifications.models import NotificationDelivery

        def titles(user):
            return list(NotificationDelivery.objects.filter(recipient=user).values_list("notification__title", flat=True))

        with self.captureOnCommitCallbacks(execute=True):
            item = self.add([(self.alice.pk, "ATTENDEE")])
        self.assertIn("سُجّلت مشاركتك في نشاط", titles(self.alice))
        self.assertNotIn("سُجّلت مشاركتك في نشاط", titles(self.bob))
        with self.captureOnCommitCallbacks(execute=True):
            services.update(actor=self.registrar, activity=item, values={}, participants=[(self.alice.pk, "ATTENDEE"), (self.bob.pk, "ATTENDEE")])
        self.assertEqual(titles(self.alice).count("سُجّلت مشاركتك في نشاط"), 1)
        self.assertIn("سُجّلت مشاركتك في نشاط", titles(self.bob))
        with self.captureOnCommitCallbacks(execute=True):
            services.cancel(actor=self.root_user, activity=item, reason="تأجيل")
        self.assertIn("أُلغي نشاط", titles(self.bob))


class ExportTests(World, TestCase):
    """تصدير النشاطات (CSV): بس لصاحب صلاحية التقارير، وينسجل بالتدقيق."""

    def setUp(self):
        self.make_world()
        self.grant(self.registrar, self.role("reports", [VIEW_REPORTS]), "SUBTREE", organisation_unit=self.college)
        self.add([(self.alice.pk, "SPEAKER"), (self.bob.pk, "ATTENDEE")], start_date=D(2026, 1, 10), title="ندوة التصدير")

    def export(self, account):
        return self.client_for(account).get(f"{API}reports/export/")

    def test_without_the_reports_permission_it_is_refused(self):
        self.assertEqual(self.export(self.outsider).status_code, 403)
        self.assertEqual(APIClient().get(f"{API}reports/export/").status_code, 401)

    def test_the_export_is_a_csv_with_one_row_per_participant(self):
        response = self.export(self.registrar)
        self.assertEqual(response.status_code, 200)
        self.assertIn("attachment;", response["Content-Disposition"])
        self.assertEqual(response["Cache-Control"], "private, no-store")
        rows = list(csv.reader(io.StringIO(response.content.decode("utf-8-sig"))))
        self.assertEqual(rows[0], insights.DETAIL_HEADERS)
        self.assertEqual(len(rows), 3)

    def test_every_export_is_recorded_in_the_audit_log(self):
        self.export(self.registrar)
        event = AuditLog.objects.get(changes__event="activities_exported")
        self.assertEqual((event.actor, event.changes["rows"]), (self.registrar, 2))
