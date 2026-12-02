import datetime

from django.core.cache import cache
from django.test import TestCase
from django.utils import timezone
from rest_framework.test import APIClient

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.geo.tests.helpers import continent, country, division, division_type
from apps.hr import codes
from apps.hr.models import PersonalRecord
from core.system_actor import system_actor

SETUP = system_actor("hr test setup")


def record_url(user):
    return f"/api/hr/staff/{user.pk}/record/"


class HrFixture(TestCase):
    def setUp(self):
        cache.clear()
        self.permissions = {code: authorization_services.create_permission(actor=SETUP, code=code, name_en=code)
                            for code in codes.HR_CODES}
        employee, teacher, student = (UserType.objects.get(code=code) for code in ("employee", "teaching_staff", "student"))
        self.employee = create_account(username="emp.one", user_types=[employee], employee_number="E-1")
        self.teacher = create_account(username="teach.one", user_types=[teacher])
        self.student = create_account(username="stud.one", user_types=[student], student_number="S-1")
        self.hr_clerk = create_account(username="hr.clerk")
        self.hr_viewer = create_account(username="hr.viewer")
        self.stranger = create_account(username="stranger")
        self.roles = 0
        self.grant(self.hr_clerk, codes.CHANGE_RECORD)
        self.grant(self.hr_viewer, codes.VIEW_RECORD)
        iraq = country(continent("AS", "آسيا"), "IQ", "العراق")
        governorate, district = division_type("governorate", "محافظة"), division_type("district", "قضاء")
        self.baghdad = division(iraq, "baghdad", "بغداد", kind=governorate)
        self.karkh = division(iraq, "karkh", "الكرخ", parent=self.baghdad, kind=district)
        self.basra = division(iraq, "basra", "البصرة", kind=governorate)
        self.zubair = division(iraq, "zubair", "الزبير", parent=self.basra, kind=district)

    def grant(self, account, code):
        self.roles += 1
        role = authorization_services.create_role(actor=SETUP, code=f"hr-{self.roles}", name_en="HR")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.permissions[code])
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type="GLOBAL")[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope)

    def client_for(self, user=None):
        client = APIClient()
        if user is not None:
            client.force_authenticate(user)
        return client


class PersonalRecordTests(HrFixture):
    FULL = {
        "first_name_ar": "علي", "second_name_ar": "حسن", "third_name_ar": "كاظم", "fourth_name_ar": "جواد", "surname_ar": "الربيعي",
        "first_name_en": "Ali", "surname_en": "Alrubaie",
        "mother_first_name_ar": "زينب", "mother_second_name_ar": "محمد", "mother_third_name_ar": "صالح",
        "has_chronic_disease": True, "chronic_disease_name": "السكري", "needs_treatment": True, "is_contagious": False, "health_notes": "ضغط",
        "birth_date": "1990-05-17", "nearest_landmark": "قرب جامع",
    }

    def save(self, user=None, target=None, **data):
        return self.client_for(user or self.hr_clerk).put(record_url(target or self.employee), data, format="json")

    # --- الحفظ للموارد البشرية فقط ---
    def test_hr_saves_the_full_record_and_it_is_audited(self):
        response = self.save(**self.FULL, birth_governorate=self.baghdad.pk, birth_district=self.karkh.pk)
        self.assertEqual(response.status_code, 200, response.data)
        record = response.data["record"]
        self.assertEqual((record["first_name_ar"], record["birth_district"]["name_ar"], record["has_chronic_disease"]),
                         ("علي", "الكرخ", True))
        entry = AuditLog.objects.filter(changes__event="personal_record_saved").get()
        self.assertEqual(entry.changes["changed"]["first_name_ar"], {"old": "", "new": "علي"})
        self.assertEqual(entry.changes["changed"]["has_chronic_disease"], {"changed": True})
        self.assertNotIn("ضغط", str(entry.changes))

    def test_viewers_and_owners_cannot_edit(self):
        for user in (self.hr_viewer, self.employee, self.stranger):
            with self.subTest(user=user.username):
                self.assertEqual(self.save(user=user, first_name_ar="x").status_code, 403)
        self.assertFalse(PersonalRecord.objects.exists())

    def test_only_employees_and_teaching_staff_have_a_record(self):
        self.assertEqual(self.save(target=self.teacher, first_name_ar="م").status_code, 200)
        self.assertEqual(self.save(target=self.student, first_name_ar="ط").status_code, 404)
        self.assertEqual(self.save(target=self.stranger, first_name_ar="ط").status_code, 404)

    # --- التحقق ---
    def test_the_district_must_belong_to_the_governorate(self):
        response = self.save(birth_governorate=self.baghdad.pk, birth_district=self.zubair.pk)
        self.assertEqual(response.status_code, 400)
        self.assertIn("birth_district", response.data)
        self.assertEqual(self.save(birth_district=self.karkh.pk).status_code, 400)
        self.assertEqual(self.save(birth_governorate=self.karkh.pk).status_code, 400)

    def test_birth_date_must_be_sensible(self):
        tomorrow = (timezone.localdate() + datetime.timedelta(days=1)).isoformat()
        for value in (tomorrow, "1850-01-01", "1990-02-30"):
            with self.subTest(value=value):
                self.assertEqual(self.save(birth_date=value).status_code, 400)

    def test_unknown_fields_are_refused(self):
        self.assertEqual(self.save(salary=1).status_code, 400)

    # --- القراءة ---
    def test_hr_list_and_record_reading(self):
        self.save(**self.FULL)
        listed = self.client_for(self.hr_viewer).get("/api/hr/staff/").data
        self.assertEqual(sorted(row["username"] for row in listed["results"]), ["emp.one", "teach.one"])
        row = next(row for row in listed["results"] if row["username"] == "emp.one")
        self.assertTrue(row["has_record"])
        detail = self.client_for(self.hr_viewer).get(record_url(self.employee)).data
        self.assertEqual((detail["record"]["surname_ar"], detail["can_edit"]), ("الربيعي", False))
        self.assertTrue(self.client_for(self.hr_clerk).get(record_url(self.employee)).data["can_edit"])
        self.assertEqual(self.client_for(self.stranger).get("/api/hr/staff/").status_code, 403)
        self.assertEqual(self.client_for(self.stranger).get(record_url(self.employee)).status_code, 403)
        self.assertEqual(self.client_for().get("/api/hr/staff/").status_code, 401)

    def test_owner_reads_only_their_own_record(self):
        self.save(**self.FULL)
        mine = self.client_for(self.employee).get("/api/hr/me/")
        self.assertEqual(mine.status_code, 200)
        self.assertEqual((mine.data["record"]["health_notes"], mine.data["can_edit"]), ("ضغط", False))
        self.assertIsNone(self.client_for(self.teacher).get("/api/hr/me/").data["record"])
        self.assertEqual(self.client_for(self.student).get("/api/hr/me/").status_code, 404)
        self.assertEqual(self.client_for(self.employee).get(record_url(self.teacher)).status_code, 403)

    def test_a_chronic_disease_needs_its_name(self):
        response = self.save(has_chronic_disease=True)
        self.assertEqual(response.status_code, 400)
        self.assertIn("chronic_disease_name", response.data)
        self.assertEqual(self.save(has_chronic_disease=True, chronic_disease_name="الربو").status_code, 200)
        pending = self.save(has_chronic_disease=False).data["pending"]
        root = __import__("apps.accounts.services.account", fromlist=["create_account"]).create_account(
            username="hr.root", is_staff=True, is_superuser=True, actor=SETUP)
        cleared = self.client_for(root).post(f"{record_url(self.employee)}changes/{pending['id']}/approve/").data["record"]
        self.assertEqual((cleared["has_chronic_disease"], cleared["chronic_disease_name"]), (False, ""))


class ChangeRequestTests(HrFixture):
    def setUp(self):
        super().setUp()
        from apps.accounts.services.account import create_account

        self.root = create_account(username="hr.root", is_staff=True, is_superuser=True, actor=SETUP)
        self.client_for(self.hr_clerk).put(record_url(self.employee), {"first_name_ar": "علي", "surname_ar": "الربيعي"}, format="json")

    def test_first_entry_is_direct_and_later_edits_wait_for_approval(self):
        self.assertEqual(PersonalRecord.objects.get(user=self.employee).first_name_ar, "علي")
        response = self.client_for(self.hr_clerk).put(record_url(self.employee), {"first_name_ar": "عليّ"}, format="json")
        self.assertEqual(response.status_code, 200, response.data)
        self.assertEqual(response.data["record"]["first_name_ar"], "علي")
        self.assertEqual(response.data["pending"]["changes"], {"first_name_ar": "عليّ"})
        self.assertEqual(response.data["pending"]["previous"], {"first_name_ar": "علي"})

    def test_edits_merge_into_one_pending_request(self):
        client = self.client_for(self.hr_clerk)
        client.put(record_url(self.employee), {"first_name_ar": "عليّ"}, format="json")
        merged = client.put(record_url(self.employee), {"surname_ar": "الربيعيّ"}, format="json").data["pending"]
        self.assertEqual(set(merged["changes"]), {"first_name_ar", "surname_ar"})
        self.assertEqual(client.put(record_url(self.employee), {"first_name_ar": "علي", "surname_ar": "الربيعي"}, format="json").status_code, 400)

    def test_approve_and_reject_rules(self):
        pending = self.client_for(self.hr_clerk).put(record_url(self.employee), {"first_name_ar": "عليّ"}, format="json").data["pending"]
        base = f"{record_url(self.employee)}changes/{pending['id']}/"
        self.assertEqual(self.client_for(self.hr_clerk).post(base + "approve/").status_code, 403)
        self.assertEqual(self.client_for(self.root).post(base + "reject/", {}, format="json").status_code, 400)
        approved = self.client_for(self.root).post(base + "approve/")
        self.assertEqual(approved.status_code, 200, approved.data)
        self.assertEqual((approved.data["record"]["first_name_ar"], approved.data["pending"]), ("عليّ", None))
        self.assertEqual(self.client_for(self.root).post(base + "approve/").status_code, 404)

    def test_requester_cannot_approve_own_change(self):
        pending = self.client_for(self.root).put(record_url(self.employee), {"first_name_ar": "عليّ"}, format="json").data["pending"]
        self.assertEqual(self.client_for(self.root).post(f"{record_url(self.employee)}changes/{pending['id']}/approve/").status_code, 403)
