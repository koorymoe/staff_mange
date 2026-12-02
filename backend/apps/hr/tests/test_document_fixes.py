"""إصلاحات تدقيق الوثائق: قراءة الوثائق بصلاحياتها فقط وبنطاقها، لا حذف نهائي، الرافع لا يوثّق، مصدر واحد للاكتمال،
عدّ وترقيم صحيحان، دقة النسخ السابقة، لا ملفات يتيمة، وخصوصية الملخص والسجل."""

import datetime
import shutil
import tempfile
from unittest import mock

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import override_settings
from django.utils import timezone

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.hr import codes, policy
from apps.hr.models import PersonalDocument, PersonalDocumentVersion, SectionPolicy

from .test_documents import PDF, PNG, docs_url  # noqa: F401 — ثوابت فقط
from . import test_scope
from .test_scope import STAFF

SEARCH = "/api/hr/documents/search/"


def upload(name="a.pdf", data=PDF):
    return SimpleUploadedFile(name, data)


class DocumentFixTests(test_scope.HrScopeTests):
    def setUp(self):
        super().setUp()
        media = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, media, ignore_errors=True)
        self.enterContext(override_settings(MEDIA_ROOT=media))
        for code in (*codes.SECTION_CODES, policy.MANAGE_POLICY):
            if code not in self.permissions:
                self.permissions[code] = authorization_services.create_permission(actor=self._setup(), code=code, name_en=code)
        self.reviewer = create_account(username="hr.reviewer")
        self.grant(self.reviewer, codes.CHANGE_RECORD)
        self.belong(self.employee, self.finance)
        self.belong(self.teacher, self.it)

    def _setup(self):
        from core.system_actor import system_actor
        return system_actor("document fixes setup")

    def add_doc(self, kind="national_id", target=None, by=None, data=PDF, name="a.pdf"):
        response = self.client_for(by or self.hr_clerk).post(docs_url(target or self.employee), {"kind": kind, "file": upload(name, data)})
        self.assertEqual(response.status_code, 201, response.data)
        return response.data

    # ---------- 1) قراءة الوثائق ----------
    def test_a_section_only_grant_cannot_read_documents_anywhere(self):
        doc = self.add_doc()
        health = create_account(username="hr.health")
        self.grant(health, "hr.change_health")
        client = self.client_for(health)
        for path in (docs_url(self.employee), docs_url(self.employee, doc["id"], file=True),
                     docs_url(self.employee, doc["id"]) + "versions/", f"{STAFF}{self.employee.pk}/documents/history/"):
            self.assertEqual(client.get(path).status_code, 403, path)
        self.assertEqual(client.get(SEARCH).status_code, 403)
        self.assertEqual(client.get(f"{SEARCH}?missing=identity").status_code, 403)
        self.assertIsNone(client.get(f"{STAFF}{self.employee.pk}/summary/").json()["documents"])
        # وما زال يعدّل قسمه
        self.assertEqual(client.put(f"{STAFF}{self.employee.pk}/record/", {"health_notes": "x"}, format="json").status_code, 200)

    def test_each_approved_read_grant_reads_within_its_scope_only(self):
        doc = self.add_doc()
        other = self.add_doc(target=self.teacher)
        for code in (codes.VIEW_RECORD, codes.CHANGE_RECORD, "hr.change_documents"):
            with self.subTest(code=code):
                reader = create_account(username=f"reader.{code}")
                self.grant_in(reader, code, "UNIT", self.finance)
                client = self.client_for(reader)
                self.assertEqual(client.get(docs_url(self.employee)).status_code, 200)
                self.assertEqual(client.get(docs_url(self.employee, doc["id"], file=True)).status_code, 200)
                # خارج النطاق: كأنه غير موجود، ولا يظهر في البحث ولا في عدّ النواقص
                self.assertEqual(client.get(docs_url(self.teacher)).status_code, 404)
                self.assertEqual(client.get(docs_url(self.teacher, other["id"], file=True)).status_code, 404)
                found = client.get(SEARCH).json()
                self.assertEqual({row["person"]["id"] for row in found["results"]}, {self.employee.pk})
                self.assertNotIn(self.teacher.pk, {row["person"]["id"] for row in client.get(f"{SEARCH}?missing=residence").json()["results"]})

    def test_swapping_ids_never_reaches_another_document_or_version(self):
        mine = self.add_doc()
        theirs = self.add_doc(target=self.teacher)
        self.client_for(self.hr_clerk).patch(docs_url(self.teacher, theirs["id"]), {"file": upload("b.png", PNG)})
        version = PersonalDocumentVersion.objects.get(document_id=theirs["id"])
        client = self.client_for(self.hr_viewer)
        # وثيقة موظف آخر تحت معرّف هذا الموظف
        self.assertEqual(client.get(docs_url(self.employee, theirs["id"], file=True)).status_code, 404)
        self.assertEqual(client.get(docs_url(self.employee, theirs["id"]) + "versions/").status_code, 404)
        # نسخة وثيقة أخرى عبر وثيقتي
        self.assertEqual(client.get(docs_url(self.employee, mine["id"], file=True) + f"?version={version.pk}").status_code, 404)
        # الموظف عبر /me لا يصل إلى غير وثائقه
        self.assertEqual(self.client_for(self.employee).get(f"/api/hr/me/documents/{theirs['id']}/file/").status_code, 404)

    def test_downloads_are_audited(self):
        from apps.audit.models import AuditLog

        doc = self.add_doc()
        self.client_for(self.hr_viewer).get(docs_url(self.employee, doc["id"], file=True))
        event = AuditLog.objects.filter(changes__event="document_downloaded").get()
        self.assertEqual((event.actor_id, event.target_object_id), (self.hr_viewer.pk, doc["id"]))

    # ---------- 2) لا حذف نهائي ----------
    def test_no_final_delete_from_api_or_service(self):
        from django.core.exceptions import PermissionDenied

        from apps.hr import records

        doc = self.add_doc()
        with self.assertRaises(PermissionDenied):
            records.delete_document(actor=self.reviewer, user=self.employee, item_id=doc["id"])
        self.assertTrue(PersonalDocument.objects.filter(pk=doc["id"]).exists())

    # ---------- 2ب) الأرشفة والاسترجاع ----------
    def test_archive_hides_document_and_hr_restores_it(self):
        from apps.audit.models import AuditLog

        doc = self.add_doc()
        base = docs_url(self.employee)
        archived = self.client_for(self.reviewer).delete(docs_url(self.employee, doc["id"]), {"reason": "مكررة"}, format="json")
        self.assertEqual(archived.status_code, 204)
        ids = [row["id"] for row in self.client_for(self.hr_viewer).get(base).json()["results"]]
        self.assertNotIn(doc["id"], ids)
        listing = self.client_for(self.reviewer).get(base + "archived/")
        self.assertEqual((listing.status_code, listing.json()[0]["reason"]), (200, "مكررة"))
        # المشاهد فقط لا يرى المؤرشفة ولا يسترجعها
        self.assertEqual(self.client_for(self.hr_viewer).get(base + "archived/").status_code, 403)
        self.assertEqual(self.client_for(self.hr_viewer).post(docs_url(self.employee, doc["id"]) + "restore/").status_code, 403)
        self.assertEqual(self.client_for(self.reviewer).post(base + f"{doc['id']}/restore/").status_code, 200)
        self.assertTrue(PersonalDocument.objects.filter(pk=doc["id"]).exists())
        self.assertTrue(AuditLog.objects.filter(changes__event="document_archived").exists())
        self.assertTrue(AuditLog.objects.filter(changes__event="document_restored").exists())

    # ---------- 3) الرافع لا يوثّق ----------
    def test_the_uploader_cannot_review_even_with_the_permission(self):
        doc = self.add_doc()
        # بعد تعديل بيانات الوثيقة على يد غيره يبقى الرافع هو الرافع
        self.client_for(self.reviewer).patch(docs_url(self.employee, doc["id"]), {"number": "9"}, format="json")
        url = docs_url(self.employee, doc["id"]) + "review/"
        self.assertEqual(self.client_for(self.hr_clerk).post(url, {"decision": "VERIFIED"}).status_code, 403)
        self.assertEqual(self.client_for(self.reviewer).post(url, {"decision": "VERIFIED"}).status_code, 200)
        # من يستبدل الملف يصير رافعه، فلا يوثّقه
        self.client_for(self.reviewer).patch(docs_url(self.employee, doc["id"]), {"file": upload("b.png", PNG)})
        self.assertEqual(self.client_for(self.reviewer).post(url, {"decision": "VERIFIED"}).status_code, 403)
        self.assertEqual(self.client_for(self.hr_clerk).post(url, {"decision": "VERIFIED"}).status_code, 200)

    # ---------- 4) مصدر واحد للاكتمال ----------
    def test_cards_percent_and_missing_search_agree(self):
        yesterday = timezone.localdate() - datetime.timedelta(days=1)
        # المكتملة فقط: بملف، موثّقة، غير منتهية. «بانتظار التوثيق» تُعرض بحالتها ولا تُحسب.
        cases = {
            "verified": {"kind": "residence_card", "verify": True},
            "pending": {"kind": "residence_card"},
            "rejected": {"kind": "residence_card", "reject": True},
            "expired": {"kind": "residence_card", "verify": True, "expiry": yesterday},
            "no_file": {"kind": "residence_card", "bare": True},
        }
        states = {"verified": "VERIFIED", "pending": "PENDING", "rejected": "REJECTED", "expired": "VERIFIED", "no_file": "NO_FILE"}
        teacher_type = UserType.objects.get(code="teaching_staff")
        people = {}
        for name, case in cases.items():
            person = create_account(username=f"case.{name}", user_types=[teacher_type])
            self.belong(person, self.finance)
            people[name] = person
            if case.get("bare"):
                PersonalDocument.objects.create(user=person, kind=case["kind"])
                continue
            doc = self.add_doc(kind=case["kind"], target=person)
            if case.get("expiry"):
                PersonalDocument.objects.filter(pk=doc["id"]).update(expiry_date=case["expiry"])
            if case.get("reject"):
                self.client_for(self.reviewer).post(docs_url(person, doc["id"]) + "review/", {"decision": "REJECTED", "reason": "x"})
            if case.get("verify"):
                self.assertEqual(self.client_for(self.reviewer).post(docs_url(person, doc["id"]) + "review/", {"decision": "VERIFIED"}).status_code, 200)
        missing = {row["person"]["id"] for row in self.client_for(self.hr_viewer).get(f"{SEARCH}?missing=residence&page_size=200").json()["results"]}
        for name, person in people.items():
            with self.subTest(case=name):
                ok = name == "verified"
                summary = self.client_for(self.hr_viewer).get(f"{STAFF}{person.pk}/summary/").json()
                self.assertEqual("residence" not in {row["key"] for row in summary["completeness"]["missing"]}, ok)
                self.assertEqual(summary["documents"]["done"], 1 if ok else 0)
                listing = self.client_for(self.hr_viewer).get(docs_url(person)).json()["checklist"]
                self.assertEqual(listing["done"], 1 if ok else 0)
                residence = next(row for row in listing["items"] if row["key"] == "residence")
                self.assertEqual(residence["state"], states[name])
                self.assertEqual(person.pk not in missing, ok)

    def test_national_id_covers_nationality_everywhere(self):
        doc = self.add_doc(kind="national_id")
        # قبل التوثيق: لا تكفي ولا تُحسب
        pending = self.client_for(self.hr_viewer).get(docs_url(self.employee)).json()["checklist"]
        self.assertEqual((pending["done"], next(r for r in pending["items"] if r["key"] == "nationality")["state"]), (0, "PENDING"))
        self.assertIn(self.employee.pk, {row["person"]["id"] for row in self.client_for(self.hr_viewer).get(f"{SEARCH}?missing=nationality").json()["results"]})
        self.client_for(self.reviewer).post(docs_url(self.employee, doc["id"]) + "review/", {"decision": "VERIFIED"})
        listing = self.client_for(self.hr_viewer).get(docs_url(self.employee)).json()["checklist"]
        nationality = next(row for row in listing["items"] if row["key"] == "nationality")
        self.assertEqual(nationality["state"], "COVERED")
        self.assertEqual(listing["done"], 2)
        missing = {row["person"]["id"] for row in self.client_for(self.hr_viewer).get(f"{SEARCH}?missing=nationality").json()["results"]}
        self.assertNotIn(self.employee.pk, missing)

    # ---------- 5) العدّ والترقيم ----------
    def test_350_missing_are_counted_and_reachable_by_pages(self):
        employee_type = UserType.objects.get(code="employee")
        for index in range(350):
            create_account(username=f"bulk.{index:03d}", user_types=[employee_type])
        client = self.client_for(self.hr_viewer)
        first = client.get(f"{SEARCH}?missing=photo&page_size=200").json()
        everyone = first["count"]
        self.assertGreaterEqual(everyone, 350)
        self.assertEqual(len(first["results"]), 200)
        second = client.get(f"{SEARCH}?missing=photo&page_size=200&page=2").json()
        self.assertEqual(second["count"], everyone)
        seen = {row["person"]["id"] for row in first["results"]} | {row["person"]["id"] for row in second["results"]}
        self.assertEqual(len(seen), everyone)
        self.assertEqual(client.get(f"{SEARCH}?page_size=0").status_code, 400)
        self.assertEqual(len(client.get(f"{SEARCH}?missing=photo&page_size=5000").json()["results"]), 200)

    # ---------- 6) دقة النسخ وسلامة الملفات ----------
    def test_previous_version_keeps_its_real_uploader(self):
        doc = self.add_doc(by=self.hr_clerk)
        created = PersonalDocument.objects.get(pk=doc["id"]).created_at
        self.client_for(self.reviewer).post(docs_url(self.employee, doc["id"]) + "review/", {"decision": "VERIFIED"})
        self.client_for(self.reviewer).patch(docs_url(self.employee, doc["id"]), {"number": "7"}, format="json")
        self.client_for(self.reviewer).patch(docs_url(self.employee, doc["id"]), {"file": upload("b.png", PNG)})
        version = PersonalDocumentVersion.objects.get(document_id=doc["id"])
        self.assertEqual((version.uploaded_by_id, version.replaced_by_id), (self.hr_clerk.pk, self.reviewer.pk))
        self.assertLess(abs((version.uploaded_at - created).total_seconds()), 5)

    def test_a_failed_save_leaves_no_new_file_and_keeps_the_old(self):
        doc = self.add_doc()
        item = PersonalDocument.objects.get(pk=doc["id"])
        storage, old_name = item.file.storage, item.file.name
        before = set(storage.listdir(old_name.rsplit("/", 1)[0])[1])
        with mock.patch("apps.hr.records.record_event", side_effect=RuntimeError("audit down")):
            with self.assertRaises(RuntimeError):
                from apps.hr import records
                records.save_document(actor=self.hr_clerk, user=self.employee, item_id=item.pk, upload=upload("b.png", PNG))
        item.refresh_from_db()
        self.assertEqual(item.file.name, old_name)
        self.assertTrue(storage.exists(old_name))
        self.assertFalse(PersonalDocumentVersion.objects.filter(document=item).exists())
        self.assertEqual(set(storage.listdir(old_name.rsplit("/", 1)[0])[1]), before)

    # ---------- 7) خصوصية الملخص والسجل ----------
    def test_hidden_documents_section_hides_counts_in_own_summary(self):
        self.add_doc()
        me = self.client_for(self.employee)
        self.assertIsNotNone(me.get("/api/hr/me/summary/").json()["documents"])
        SectionPolicy.objects.create(section="documents", self_mode="hidden")
        data = me.get("/api/hr/me/summary/").json()
        self.assertIsNone(data["documents"])
        self.assertFalse({"documents", "residence"} & {row["key"] for row in data["completeness"]["missing"]})

    def test_timeline_strips_field_names_the_viewer_may_not_see(self):
        self.client_for(self.hr_clerk).put(f"{STAFF}{self.employee.pk}/record/", {"health_notes": "x", "first_name_ar": "علي"}, format="json")
        docs_only = create_account(username="hr.docs")
        self.grant(docs_only, "hr.change_documents")
        events = self.client_for(docs_only).get(f"{STAFF}{self.employee.pk}/documents/history/?area=record").json()
        self.assertTrue(events)
        self.assertEqual([field for row in events for field in row["fields"]], [])
        full = self.client_for(self.hr_viewer).get(f"{STAFF}{self.employee.pk}/documents/history/?area=record").json()
        self.assertIn("health_notes", [field for row in full for field in row["fields"]])


# اختبارات النطاق الموروثة تعمل في ملفها؛ هنا نستعمل أدواتها فقط.
for _name in [name for name in vars(test_scope.HrScopeTests) if name.startswith("test_")]:
    setattr(DocumentFixTests, _name, None)
