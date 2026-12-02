import shutil
import tempfile

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import override_settings

from apps.audit.models import AuditLog
from apps.hr.models import PersonalDocument, Qualification

from apps.hr import codes

from .test_personal_record import HrFixture

PDF = b"%PDF-1.4\n%test\n"
PNG = b"\x89PNG\r\n\x1a\n" + b"\x00" * 16


def docs_url(user, item=None, file=False):
    base = f"/api/hr/staff/{user.pk}/documents/"
    return base if item is None else f"{base}{item}/" + ("file/" if file else "")


def quals_url(user, item=None):
    base = f"/api/hr/staff/{user.pk}/qualifications/"
    return base if item is None else f"{base}{item}/"


QUAL = {"degree": "bachelor", "general_specialization": "علوم الحاسوب", "specific_specialization": "ذكاء اصطناعي",
        "university": "جامعة بغداد", "country": "العراق", "graduation_year": 2015, "gpa": "78.50", "grade": "very_good"}


class DocumentTests(HrFixture):
    def setUp(self):
        super().setUp()
        media = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, media, ignore_errors=True)
        self.enterContext(override_settings(MEDIA_ROOT=media))
        # مراجِع ثانٍ مخوّل: الرافع لا يوثّق ما رفعه
        from apps.accounts.services.account import create_account
        self.reviewer = create_account(username="hr.reviewer")
        self.grant(self.reviewer, codes.CHANGE_RECORD)

    def test_hr_adds_qualification_and_audits(self):
        response = self.client_for(self.hr_clerk).post(quals_url(self.employee), QUAL, format="json")
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["degree_label"], "البكالوريوس")
        self.assertTrue(AuditLog.objects.filter(changes__event="qualification_saved").exists())

    def test_qualification_validation(self):
        bad = {**QUAL, "graduation_year": 1800, "gpa": "120"}
        response = self.client_for(self.hr_clerk).post(quals_url(self.employee), bad, format="json")
        self.assertEqual(response.status_code, 400)
        self.assertIn("graduation_year", response.data)

    def test_viewer_and_stranger_cannot_write(self):
        self.assertEqual(self.client_for(self.hr_viewer).post(quals_url(self.employee), QUAL, format="json").status_code, 403)
        self.assertEqual(self.client_for(self.stranger).get(quals_url(self.employee)).status_code, 403)
        self.assertEqual(self.client_for(self.hr_viewer).get(quals_url(self.employee)).status_code, 200)

    def test_upload_document_and_download(self):
        upload = SimpleUploadedFile("id.pdf", PDF, content_type="application/pdf")
        response = self.client_for(self.hr_clerk).post(docs_url(self.employee),
                                                       {"kind": "national_id", "number": "1999", "file": upload})
        self.assertEqual(response.status_code, 201, response.data)
        self.assertTrue(response.data["has_file"])
        self.assertEqual(response.data["category"], "identity")
        download = self.client_for(self.hr_viewer).get(docs_url(self.employee, response.data["id"], file=True))
        self.assertEqual(download.status_code, 200)
        self.assertEqual(b"".join(download.streaming_content), PDF)

    def test_rejects_fake_file(self):
        upload = SimpleUploadedFile("id.pdf", b"MZ not a pdf", content_type="application/pdf")
        response = self.client_for(self.hr_clerk).post(docs_url(self.employee), {"kind": "national_id", "file": upload})
        self.assertEqual(response.status_code, 400)
        self.assertFalse(PersonalDocument.objects.exists())

    def test_link_education_document_to_own_qualification_only(self):
        mine = Qualification.objects.create(user=self.employee, degree="bachelor", general_specialization="x",
                                            university="y", graduation_year=2010)
        other = Qualification.objects.create(user=self.teacher, degree="bachelor", general_specialization="x",
                                             university="y", graduation_year=2010)
        client = self.client_for(self.hr_clerk)
        ok = client.post(docs_url(self.employee), {"kind": "graduation_confirmation", "qualification": mine.pk}, format="json")
        self.assertEqual(ok.status_code, 201, ok.data)
        bad = client.post(docs_url(self.employee), {"kind": "graduation_confirmation", "qualification": other.pk}, format="json")
        self.assertEqual(bad.status_code, 400)
        wrong = client.post(docs_url(self.employee), {"kind": "national_id", "qualification": mine.pk}, format="json")
        self.assertEqual(wrong.status_code, 400)

    def test_replace_and_delete_document(self):
        client = self.client_for(self.hr_clerk)
        created = client.post(docs_url(self.employee), {"kind": "residence_card",
                                                        "file": SimpleUploadedFile("a.pdf", PDF)}).data
        replaced = client.patch(docs_url(self.employee, created["id"]), {"file": SimpleUploadedFile("b.png", PNG)})
        self.assertEqual(replaced.status_code, 200, replaced.data)
        self.assertEqual(replaced.data["content_type"], "image/png")
        # «الحذف» = أرشفة بسبب: الوثيقة ونسختها السابقة وملفاها باقية
        self.assertEqual(client.delete(docs_url(self.employee, created["id"])).status_code, 400)
        self.assertEqual(client.delete(docs_url(self.employee, created["id"]), {"reason": "رُفعت خطأ"}, format="json").status_code, 204)
        self.assertFalse(PersonalDocument.objects.filter(pk=created["id"]).exists())
        doc = PersonalDocument.all_objects.get(pk=created["id"])
        self.assertIsNotNone(doc.archived_at)
        self.assertEqual(doc.versions.count(), 1)
        self.assertTrue(doc.file.storage.exists(doc.file.name))
        self.assertTrue(doc.file.storage.exists(doc.versions.get().file.name))

    def test_owner_reads_own_documents(self):
        PersonalDocument.objects.create(user=self.employee, kind="passport")
        response = self.client_for(self.employee).get("/api/hr/me/documents/")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(len(response.data["results"]), 1)
        self.assertFalse(response.data["can_edit"])
        self.assertEqual(self.client_for(self.employee).post("/api/hr/me/documents/", {"kind": "passport"}).status_code, 403)


class ReviewTests(DocumentTests):
    def review(self, user, doc, **body):
        return self.client_for(user).post(docs_url(self.employee, doc) + "review/", body, format="json")

    def test_verify_reject_and_reset(self):
        client = self.client_for(self.hr_clerk)
        doc = client.post(docs_url(self.employee), {"kind": "national_id", "file": SimpleUploadedFile("a.pdf", PDF)}).data
        self.assertEqual(doc["verification_status"], "PENDING")
        # الرافع (ولو يملك صلاحية التوثيق) لا يوثّق ولا يرفض، ولا يتغير شيء ولا يُسجَّل حدث مراجعة
        self.assertEqual(self.review(self.hr_clerk, doc["id"], decision="VERIFIED").status_code, 403)
        self.assertEqual(PersonalDocument.objects.get(pk=doc["id"]).verification_status, "PENDING")
        self.assertFalse(AuditLog.objects.filter(changes__event="document_reviewed").exists())
        self.assertEqual(self.review(self.reviewer, doc["id"], decision="REJECTED").status_code, 400)
        rejected = self.review(self.reviewer, doc["id"], decision="REJECTED", reason="الصورة غير واضحة")
        self.assertEqual((rejected.data["verification_status"], rejected.data["rejection_reason"]), ("REJECTED", "الصورة غير واضحة"))
        verified = self.review(self.reviewer, doc["id"], decision="VERIFIED")
        self.assertEqual((verified.data["verification_status"], verified.data["rejection_reason"]), ("VERIFIED", ""))
        self.assertEqual(verified.data["verified_by"]["id"], self.reviewer.pk)
        edited = client.patch(docs_url(self.employee, doc["id"]), {"number": "123"}, format="json")
        self.assertEqual(edited.data["verification_status"], "PENDING")
        self.assertTrue(AuditLog.objects.filter(changes__event="document_reviewed").exists())

    def test_review_rules(self):
        bare = PersonalDocument.objects.create(user=self.employee, kind="passport")
        self.assertEqual(self.review(self.hr_clerk, bare.pk, decision="VERIFIED").status_code, 400)
        self.assertEqual(self.review(self.hr_viewer, bare.pk, decision="REJECTED", reason="x").status_code, 403)
        self.grant(self.employee, "hr.change_personal_record")
        self.assertEqual(self.review(self.employee, bare.pk, decision="REJECTED", reason="x").status_code, 403)

    def test_qualification_shows_documentation_state(self):
        item = Qualification.objects.create(user=self.employee, degree="bachelor", general_specialization="x", university="y",
                                            graduation_year=2010)
        PersonalDocument.objects.create(user=self.employee, kind="graduation_certificate", qualification=item,
                                        verification_status="VERIFIED")
        data = self.client_for(self.hr_viewer).get(quals_url(self.employee)).data["results"][0]
        self.assertEqual(data["verification"], "VERIFIED")


class QualificationFieldTests(HrFixture):
    def post(self, **body):
        return self.client_for(self.hr_clerk).post(quals_url(self.employee), {**QUAL, **body}, format="json")

    def test_status_and_year(self):
        self.assertEqual(self.post(status="graduated", graduation_year=None).status_code, 400)
        ongoing = self.post(status="in_progress", graduation_year=None, degree="phd")
        self.assertEqual(ongoing.status_code, 201, ongoing.data)
        self.assertEqual(ongoing.data["status_label"], "مستمر بالدراسة")

    def test_gpa_scale_and_rank(self):
        self.assertEqual(self.post(gpa="3.9", gpa_scale=4).status_code, 201)
        self.assertEqual(self.post(gpa="4.5", gpa_scale=4).status_code, 400)
        self.assertEqual(self.post(academic_rank=0).status_code, 400)
        ok = self.post(academic_rank=1, department="هندسة البرمجيات")
        self.assertEqual((ok.data["academic_rank"], ok.data["department"]), (1, "هندسة البرمجيات"))

    def test_institution_link(self):
        from apps.institution.models import Institution, InstitutionType

        kind = InstitutionType.objects.create(code="university", name_ar="جامعة", name_en="University")
        place = Institution.objects.create(institution_type=kind, name_ar="جامعة بغداد", name_en="University of Baghdad",
                                           established_year=1957, country=self.baghdad.country)
        linked = self.post(institution=place.pk, university="", graduation_year=2015)
        self.assertEqual(linked.status_code, 201, linked.data)
        self.assertEqual(linked.data["institution_name"], "جامعة بغداد")
        self.assertEqual(self.post(institution=place.pk, university="", graduation_year=1950).status_code, 400)
        self.assertEqual(self.post(university="").status_code, 400)


class IssuerTests(DocumentTests):
    def test_issuer_from_institutions(self):
        from apps.institution.models import Institution, InstitutionType

        kind = InstitutionType.objects.create(code="ministry", name_ar="وزارة", name_en="Ministry")
        ministry = Institution.objects.create(institution_type=kind, name_ar="وزارة الداخلية", name_en="Interior")
        office = Institution.objects.create(institution_type=kind, name_ar="مديرية الأحوال المدنية", name_en="Civil", parent=ministry)
        created = self.client_for(self.hr_clerk).post(docs_url(self.employee), {"kind": "national_id", "issuing_institution": office.pk}, format="json")
        self.assertEqual(created.status_code, 201, created.data)
        self.assertEqual(created.data["issuing_institution"]["path"], "وزارة الداخلية ← مديرية الأحوال المدنية")
        office.is_active = False
        office.save()
        refused = self.client_for(self.hr_clerk).post(docs_url(self.employee), {"kind": "passport", "issuing_institution": office.pk}, format="json")
        self.assertEqual(refused.status_code, 400)


class SelfDocumentTests(DocumentTests):
    """الموظف يرفع وثائقه بنفسه حين تسمح السياسة؛ تبقى «بانتظار التوثيق» ولا يوثّقها هو."""

    def test_self_upload_follows_policy_and_checklist(self):
        from apps.hr.models import SectionPolicy

        me = self.client_for(self.employee)
        listing = me.get("/api/hr/me/documents/").json()
        self.assertEqual(listing["checklist"]["done"], 0)
        self.assertEqual({row["state"] for row in listing["checklist"]["items"]}, {"MISSING"})
        upload = SimpleUploadedFile("photo.png", PNG, content_type="image/png")
        self.assertEqual(me.post("/api/hr/me/documents/", {"kind": "personal_photo", "file": upload}).status_code, 403)

        SectionPolicy.objects.create(section="documents", self_mode="direct")
        upload = SimpleUploadedFile("id.pdf", PDF, content_type="application/pdf")
        made = me.post("/api/hr/me/documents/", {"kind": "civil_id", "file": upload})
        self.assertEqual(made.status_code, 201, made.data)
        self.assertEqual((made.data["verification_status"], made.data["category"]), ("PENDING", "identity"))
        checklist = me.get("/api/hr/me/documents/").json()["checklist"]
        identity = next(row for row in checklist["items"] if row["key"] == "identity")
        # بانتظار التوثيق: تُعرض بحالتها ولا تُحسب مكتملة
        self.assertEqual((identity["state"], checklist["done"]), ("PENDING", 0))
        # لا يوثّق وثيقته، والموارد البشرية توثّقها
        self.assertEqual(me.post(f"/api/hr/staff/{self.employee.pk}/documents/{made.data['id']}/review/",
                                 {"decision": "VERIFIED"}).status_code in (403, 404), True)
        verified = self.client_for(self.hr_clerk).post(docs_url(self.employee, made.data["id"]) + "review/", {"decision": "VERIFIED"})
        self.assertEqual(verified.status_code, 200, verified.data)
        self.assertEqual(me.get("/api/hr/me/documents/").json()["checklist"]["done"], 1)
        # الموثّقة لا يحذفها صاحبها
        self.assertEqual(me.delete(f"/api/hr/me/documents/{made.data['id']}/").status_code, 403)
        appointment = SimpleUploadedFile("order.pdf", PDF, content_type="application/pdf")
        self.assertEqual(me.post("/api/hr/me/documents/", {"kind": "appointment_order", "file": appointment}).data["category"], "employment")


class VersionsAndHistoryTests(DocumentTests):
    def test_replacing_keeps_the_old_file_and_history_tells_the_story(self):
        made = self.client_for(self.hr_clerk).post(docs_url(self.employee), {
            "kind": "national_id", "file": SimpleUploadedFile("a.pdf", PDF, content_type="application/pdf")}).data
        self.client_for(self.reviewer).post(docs_url(self.employee, made["id"]) + "review/", {"decision": "VERIFIED"})
        replaced = self.client_for(self.hr_clerk).patch(docs_url(self.employee, made["id"]), {
            "file": SimpleUploadedFile("b.png", PNG, content_type="image/png")}, format="multipart")
        self.assertEqual(replaced.status_code, 200, replaced.data)
        versions = self.client_for(self.hr_viewer).get(docs_url(self.employee, made["id"]) + "versions/").json()
        self.assertEqual([(row["original_name"], row["verification_status"]) for row in versions], [("a.pdf", "VERIFIED")])
        old = self.client_for(self.hr_viewer).get(docs_url(self.employee, made["id"], file=True) + f"?version={versions[0]['id']}")
        self.assertEqual(b"".join(old.streaming_content), PDF)
        current = self.client_for(self.hr_viewer).get(docs_url(self.employee, made["id"], file=True))
        self.assertEqual(b"".join(current.streaming_content), PNG)
        history = self.client_for(self.hr_viewer).get(f"/api/hr/staff/{self.employee.pk}/documents/history/?area=documents").json()
        self.assertEqual([row["kind"] for row in history], ["replaced", "verified", "added"])
        summary = self.client_for(self.employee).get("/api/hr/me/documents/").json()["checklist"]
        identity = next(row for row in summary["items"] if row["key"] == "identity")
        self.assertEqual((identity["document"], identity["state"]), (made["id"], "PENDING"))
        self.assertIn("profile_percent", summary)
        self.assertIsNotNone(summary["last_updated"])


class SummaryAndSearchTests(DocumentTests):
    def test_summary_for_self_and_hr(self):
        mine = self.client_for(self.employee).get("/api/hr/me/summary/")
        self.assertEqual(mine.status_code, 200, mine.content)
        data = mine.json()
        self.assertEqual(data["documents"]["total"], 6)
        self.assertIsNotNone(data["leaves"])
        hr = self.client_for(self.hr_viewer).get(f"/api/hr/staff/{self.employee.pk}/summary/").json()
        self.assertIsNone(hr["leaves"])
        self.assertEqual(self.client_for(self.stranger).get(f"/api/hr/staff/{self.employee.pk}/summary/").status_code, 403)

    def test_search_documents_and_missing(self):
        self.client_for(self.hr_clerk).post(docs_url(self.employee), {
            "kind": "national_id", "file": SimpleUploadedFile("a.pdf", PDF, content_type="application/pdf")})
        found = self.client_for(self.hr_viewer).get("/api/hr/documents/search/?kind=national_id&status=PENDING").json()
        self.assertEqual((found["count"], found["results"][0]["person"]["id"]), (1, self.employee.pk))
        missing = self.client_for(self.hr_viewer).get("/api/hr/documents/search/?missing=identity").json()
        # بانتظار التوثيق: ما زال ضمن النواقص حتى تُوثَّق
        self.assertIn(self.employee.pk, {row["person"]["id"] for row in missing["results"]})
        self.client_for(self.reviewer).post(docs_url(self.employee, found["results"][0]["id"]) + "review/", {"decision": "VERIFIED"})
        missing = self.client_for(self.hr_viewer).get("/api/hr/documents/search/?missing=identity").json()
        ids = {row["person"]["id"] for row in missing["results"]}
        self.assertNotIn(self.employee.pk, ids)
        self.assertIn(self.teacher.pk, ids)
        self.assertEqual(self.client_for(self.stranger).get("/api/hr/documents/search/").status_code, 403)
        self.assertEqual(self.client_for(self.hr_viewer).get("/api/hr/documents/search/?missing=x").status_code, 400)
