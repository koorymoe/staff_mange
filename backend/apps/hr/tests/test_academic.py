"""التطوير الأكاديمي: الصلاحيات والسياسة، الحسابات (بلا تداخل ولا عدّ مزدوج)، والتحقق عبر وثائق الإثبات."""

import datetime
import shutil
import tempfile

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import SimpleTestCase, override_settings
from django.utils import timezone

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.hr import codes
from apps.hr.academic import merged_days
from apps.hr.models import Publication, Qualification, SectionPolicy, TeachingExperience
from core.system_actor import system_actor

from .test_personal_record import HrFixture

PDF = b"%PDF-1.4\n%test\n"
D = datetime.date


def url(user, section, item=None):
    base = f"/api/hr/staff/{user.pk}/academic/{section}/"
    return base if item is None else f"{base}{item}/"


class MergeTests(SimpleTestCase):
    def test_overlapping_and_touching_periods_count_once(self):
        today = D(2026, 12, 31)
        self.assertEqual(merged_days([(D(2020, 1, 1), D(2020, 12, 31)), (D(2020, 6, 1), D(2021, 6, 30))], today), 547)
        self.assertEqual(merged_days([(D(2020, 1, 1), D(2020, 1, 10)), (D(2020, 1, 11), D(2020, 1, 20))], today), 20)
        self.assertEqual(merged_days([(D(2020, 1, 1), D(2020, 1, 10)), (D(2020, 1, 1), D(2020, 1, 10))], today), 10)
        self.assertEqual(merged_days([(D(2026, 12, 1), None)], today), 31)
        self.assertEqual(merged_days([(D(2027, 1, 1), None)], today), 0)


class AcademicTests(HrFixture):
    def setUp(self):
        super().setUp()
        media = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, media, ignore_errors=True)
        self.enterContext(override_settings(MEDIA_ROOT=media))
        setup = system_actor("academic setup")
        for code in codes.SECTION_CODES:
            if code not in self.permissions:
                self.permissions[code] = authorization_services.create_permission(actor=setup, code=code, name_en=code)
        self.reviewer = create_account(username="hr.reviewer")
        self.grant(self.reviewer, codes.CHANGE_RECORD)

    def evidence(self, kind="experience_proof", by=None):
        response = self.client_for(by or self.hr_clerk).post(f"/api/hr/staff/{self.employee.pk}/documents/", {
            "kind": kind, "file": SimpleUploadedFile("p.pdf", PDF)})
        self.assertEqual(response.status_code, 201, response.data)
        return response.data["id"]

    def verify(self, doc_id):
        response = self.client_for(self.reviewer).post(f"/api/hr/staff/{self.employee.pk}/documents/{doc_id}/review/", {"decision": "VERIFIED"})
        self.assertEqual(response.status_code, 200, response.data)

    def test_permissions_section_codes_and_policy(self):
        body = {"institution": "جامعة بغداد", "start_date": "2015-09-01", "end_date": "2018-06-30", "kind": "university"}
        self.assertEqual(self.client_for(self.hr_viewer).post(url(self.employee, "teaching"), body, format="json").status_code, 403)
        teacher_hr = create_account(username="hr.teaching")
        self.grant(teacher_hr, "hr.change_teaching")
        made = self.client_for(teacher_hr).post(url(self.employee, "teaching"), body, format="json")
        self.assertEqual(made.status_code, 201, made.data)
        self.assertEqual(made.data["verification"], "UNVERIFIED")
        # رمز قسم آخر لا يكفي
        self.assertEqual(self.client_for(teacher_hr).post(url(self.employee, "research"), {"title": "x"}, format="json").status_code, 403)
        # الموظف: مقفول افتراضياً، ويفتح بالسياسة
        me = self.client_for(self.employee)
        self.assertEqual(me.post("/api/hr/me/academic/training/", {"title": "t", "organiser": "o", "start_date": "2024-01-01"},
                                 format="json").status_code, 403)
        SectionPolicy.objects.create(section="training", self_mode="direct")
        self.assertEqual(me.post("/api/hr/me/academic/training/", {"title": "t", "organiser": "o", "start_date": "2024-01-01"},
                                 format="json").status_code, 201)
        self.assertTrue(AuditLog.objects.filter(changes__event="academic_saved", changes__section="teaching").exists())
        self.assertEqual(self.client_for(self.employee).get("/api/hr/me/academic/nope/").status_code, 404)

    def test_evidence_must_belong_to_the_same_employee(self):
        other = self.client_for(self.hr_clerk).post(f"/api/hr/staff/{self.teacher.pk}/documents/", {
            "kind": "experience_proof", "file": SimpleUploadedFile("p.pdf", PDF)}).data["id"]
        response = self.client_for(self.hr_clerk).post(url(self.employee, "teaching"), {
            "institution": "x", "start_date": "2015-01-01", "evidence": other}, format="json")
        self.assertEqual(response.status_code, 400)

    def test_teaching_years_count_verified_periods_without_overlap(self):
        proof = self.evidence()
        client = self.client_for(self.hr_clerk)
        client.post(url(self.employee, "teaching"), {"institution": "A", "start_date": "2010-01-01", "end_date": "2011-12-31",
                                                    "evidence": proof}, format="json")
        client.post(url(self.employee, "teaching"), {"institution": "B", "start_date": "2011-01-01", "end_date": "2012-12-31"}, format="json")
        summary = self.client_for(self.hr_viewer).get(f"/api/hr/staff/{self.employee.pk}/academic/summary/").json()["teaching"]
        self.assertEqual((summary["verified_years"], summary["recorded_years"]), (0.0, 3.0))
        self.verify(proof)
        summary = self.client_for(self.hr_viewer).get(f"/api/hr/staff/{self.employee.pk}/academic/summary/").json()["teaching"]
        self.assertEqual((summary["verified_years"], summary["recorded_years"]), (2.0, 3.0))
        # الرافع لا يوثّق إثباته (القاعدة نفسها في الوثائق)
        self.assertEqual(TeachingExperience.objects.filter(user=self.employee).count(), 2)

    def test_research_is_not_counted_twice_and_drafts_are_separate(self):
        client = self.client_for(self.hr_clerk)
        first = client.post(url(self.employee, "research"), {"title": "Deep  Learning", "status": "published", "published_on": "2023-05-01",
                                                             "doi": "https://doi.org/10.1000/ABC"}, format="json")
        self.assertEqual(first.status_code, 201, first.data)
        self.assertEqual(first.data["doi"], "10.1000/abc")
        duplicate = client.post(url(self.employee, "research"), {"title": "x", "status": "published", "published_on": "2023-05-01",
                                                                 "doi": "10.1000/abc"}, format="json")
        self.assertEqual(duplicate.status_code, 400)
        client.post(url(self.employee, "research"), {"title": "deep learning", "status": "published", "published_on": "2023-06-01"}, format="json")
        client.post(url(self.employee, "research"), {"title": "مسودة", "status": "draft"}, format="json")
        self.assertEqual(client.post(url(self.employee, "research"), {"title": "y", "status": "published"}, format="json").status_code, 400)
        research = self.client_for(self.hr_viewer).get(f"/api/hr/staff/{self.employee.pk}/academic/summary/").json()["research"]
        self.assertEqual((research["published"], research["in_progress"]), (1, 1))
        self.assertEqual(Publication.objects.filter(user=self.employee).count(), 3)

    def test_ongoing_study_is_separate_and_latest_verified_qualification(self):
        client = self.client_for(self.hr_clerk)
        bachelor = client.post(f"/api/hr/staff/{self.employee.pk}/qualifications/", {
            "degree": "bachelor", "general_specialization": "حاسوب", "university": "بغداد", "graduation_year": 2010,
            "award_date": "2010-07-01", "certificate_number": "B-1"}, format="json")
        self.assertEqual(bachelor.status_code, 201, bachelor.data)
        client.post(f"/api/hr/staff/{self.employee.pk}/qualifications/", {
            "degree": "phd", "status": "in_progress", "general_specialization": "حاسوب", "university": "بغداد",
            "start_date": "2024-09-01", "expected_end_date": "2027-09-01", "current_stage": "كتابة الأطروحة"}, format="json")
        summary = self.client_for(self.hr_viewer).get(f"/api/hr/staff/{self.employee.pk}/academic/summary/").json()["qualifications"]
        self.assertEqual((summary["completed"], summary["ongoing"], summary["latest_verified"]), (1, 1, None))
        doc = self.client_for(self.hr_clerk).post(f"/api/hr/staff/{self.employee.pk}/documents/", {
            "kind": "graduation_certificate", "qualification": bachelor.data["id"], "file": SimpleUploadedFile("g.pdf", PDF)}).data["id"]
        self.verify(doc)
        summary = self.client_for(self.hr_viewer).get(f"/api/hr/staff/{self.employee.pk}/academic/summary/").json()["qualifications"]
        self.assertEqual(summary["latest_verified"]["degree"], Qualification.Degree.BACHELOR.label)

    def test_self_cannot_delete_verified_record_and_report_is_scoped(self):
        SectionPolicy.objects.create(section="training", self_mode="direct")
        proof = self.evidence(kind="training_certificate")
        made = self.client_for(self.hr_clerk).post(url(self.employee, "training"), {
            "title": "Python", "organiser": "x", "field": "برمجة", "start_date": str(timezone.localdate()), "hours": 20,
            "evidence": proof}, format="json").data
        self.verify(proof)
        self.assertEqual(self.client_for(self.employee).delete(f"/api/hr/me/academic/training/{made['id']}/").status_code, 403)
        report = self.client_for(self.hr_viewer).get("/api/hr/academic/report/").json()
        self.assertEqual((report["top_courses"][0]["title"], report["top_courses"][0]["count"]), ("Python", 1))
        self.assertEqual(self.client_for(self.stranger).get("/api/hr/academic/report/").status_code, 403)


class SelfQualificationTests(AcademicTests):
    def test_employee_adds_own_qualification_only_when_policy_allows(self):
        body = {"degree": "bachelor", "general_specialization": "حاسوب", "university": "جامعة بغداد", "country": "العراق", "graduation_year": 2012}
        me = self.client_for(self.employee)
        self.assertEqual(me.post("/api/hr/me/qualifications/", body, format="json").status_code, 403)
        SectionPolicy.objects.create(section="qualifications", self_mode="direct")
        made = me.post("/api/hr/me/qualifications/", body, format="json")
        self.assertEqual(made.status_code, 201, made.data)
        edited = me.patch(f"/api/hr/me/qualifications/{made.data['id']}/", {"department": "علوم"}, format="json")
        self.assertEqual(edited.status_code, 200, edited.data)
