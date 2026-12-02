from pathlib import Path
from unittest import mock

from django.contrib.admin.models import ADDITION, LogEntry
from django.contrib.auth.models import Permission
from django.core.exceptions import PermissionDenied
from django.core.files.uploadedfile import SimpleUploadedFile
from django.urls import reverse

from apps.accounts.models import User
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.document import services
from apps.document.models import Document, DocumentType
from core.system_actor import system_actor

from .helpers import MediaTestCase, image_file, pdf_file


def url(model, view, *args):
    return reverse(f"admin:document_{model}_{view}", args=args)


def logs():
    return AuditLog.objects.filter(target_content_type__app_label="document").order_by("id")


class AdminTestCase(MediaTestCase):
    def setUp(self):
        super().setUp()
        self.admin = User.objects.create_superuser(username="root", password="Asbat-Admin-2026")
        self.client.force_login(self.admin)

    def add_form(self, **changes):
        return {
            "profile": self.profile.pk,
            "document_type": self.passport.pk,
            "document_number": "P-1",
            "file": pdf_file(),
            "issue_date": "2024-01-01",
            "expiry_date": "2034-01-01",
            "issuing_authority": "مديرية الجوازات",
            "verification_status": "PENDING",
            "is_active": "on",
            **changes,
        }

    def change_form(self, document, **changes):
        return {
            "profile": document.profile_id,
            "document_type": document.document_type_id,
            "verification_status": document.verification_status,
            "is_active": "on" if document.is_active else "",
            "document_number": document.document_number,
            "issue_date": document.issue_date.isoformat() if document.issue_date else "",
            "expiry_date": document.expiry_date.isoformat() if document.expiry_date else "",
            "issuing_authority": document.issuing_authority,
            **changes,
        }

    def create(self):
        return services.create_document(
            profile=self.profile, document_type=self.passport, file=pdf_file(), actor=self.owner, document_number="P-1", request=None
        )


class PagesTests(AdminTestCase):
    def test_pages_render(self):
        document = self.create()
        for model in ("documenttype", "document"):
            with self.subTest(model=model):
                self.assertEqual(self.client.get(url(model, "changelist")).status_code, 200)
                self.assertEqual(self.client.get(url(model, "add")).status_code, 200)
        self.assertEqual(self.client.get(url("document", "change", document.pk)).status_code, 200)


class DocumentTypeAdminTests(AdminTestCase):
    def test_add_change_and_list_edit_are_recorded_without_a_diff(self):
        form = {"code": "national-id", "name_ar": "البطاقة الوطنية", "name_en": "National ID", "is_active": "on"}
        self.assertEqual(self.client.post(url("documenttype", "add"), form).status_code, 302)
        created = DocumentType.objects.get(code="national-id")
        self.assertEqual(self.client.post(url("documenttype", "change", created.pk), {**form, "name_en": "ID card"}).status_code, 302)
        response = self.client.post(
            url("documenttype", "changelist"),
            {"form-TOTAL_FORMS": 2, "form-INITIAL_FORMS": 2, "form-0-id": created.pk, "form-0-is_active": "on",
             "form-1-id": self.passport.pk, "_save": "Save"},
        )
        self.assertEqual(response.status_code, 302)
        self.assertEqual(
            list(logs().values_list("action", "target_object_id", "changes", "actor")),
            [
                (AuditLog.Action.CREATE, created.pk, None, self.admin.pk),
                (AuditLog.Action.UPDATE, created.pk, None, self.admin.pk),
                (AuditLog.Action.UPDATE, self.passport.pk, None, self.admin.pk),
            ],
        )
        self.passport.refresh_from_db()
        self.assertFalse(self.passport.is_active)


class DocumentAddTests(AdminTestCase):
    def test_adding_goes_through_the_service(self):
        response = self.client.post(url("document", "add"), self.add_form())
        self.assertEqual(response.status_code, 302)
        document = Document.objects.get()
        self.assertEqual((document.verification_status, document.is_active), (Document.VerificationStatus.PENDING, True))
        log = logs().get()
        self.assertEqual((log.action, log.target, log.actor), (AuditLog.Action.CREATE, document, self.admin))
        self.assertEqual(LogEntry.objects.get(action_flag=ADDITION).object_id, str(document.pk))
        self.assertEqual(self.stored_files(), [document.file.name])

    def test_a_fake_file_is_a_form_error_and_nothing_is_kept(self):
        for upload in (SimpleUploadedFile("fake.pdf", b"text"), SimpleUploadedFile("notes.txt", b"%PDF-1.4")):
            with self.subTest(name=upload.name):
                response = self.client.post(url("document", "add"), self.add_form(file=upload))
                self.assertEqual(response.status_code, 200)
                self.assertIn("file", response.context["adminform"].form.errors)
        self.assertFalse(Document.objects.exists())
        self.assertFalse(logs().exists())
        self.assertEqual(self.stored_files(), [])

    def test_the_add_form_is_the_sources(self):
        form = self.client.get(url("document", "add")).context["adminform"].form
        self.assertEqual(
            set(form.fields),
            {"profile", "document_type", "document_number", "file", "issue_date", "expiry_date", "issuing_authority",
             "verification_status", "is_active"},
        )

    def test_source_behaviour_a_new_document_is_always_pending_and_active(self):
        response = self.client.post(url("document", "add"), self.add_form(is_active=""))
        self.assertEqual(response.status_code, 302)
        self.assertEqual(Document.objects.get().is_active, True)
        response = self.client.post(url("document", "add"), self.add_form(verification_status="VERIFIED"))
        self.assertEqual(response.status_code, 200)
        self.assertEqual(Document.objects.count(), 1)

    def test_a_failed_audit_write_keeps_no_row_and_no_file(self):
        with mock.patch("apps.document.services.record_event", side_effect=RuntimeError("audit write failed")):
            with self.assertRaises(RuntimeError):
                self.client.post(url("document", "add"), self.add_form())
        self.assertFalse(Document.objects.exists())
        self.assertEqual(self.stored_files(), [])


class DocumentChangeTests(AdminTestCase):
    def test_an_edit_records_the_changed_fields(self):
        document = self.create()
        response = self.client.post(url("document", "change", document.pk), self.change_form(document, document_number="P-2"))
        self.assertEqual(response.status_code, 302)
        self.assertEqual(logs().last().changes, {"document_number": {"old": "P-1", "new": "P-2"}})

    def test_an_unchanged_save_records_nothing(self):
        document = self.create()
        self.client.post(url("document", "change", document.pk), self.change_form(document))
        self.assertEqual(logs().count(), 1)

    def test_source_behaviour_fields_outside_the_edit_are_not_applied(self):
        document = self.create()
        other = create_account(username="someone.else")
        self.client.post(
            url("document", "change", document.pk),
            self.change_form(document, profile=other.profile.pk, is_active=""),
        )
        document.refresh_from_db()
        self.assertEqual((document.profile, document.is_active), (self.profile, True))
        self.assertEqual(logs().count(), 1)

    def test_replacing_the_file_of_a_pending_document(self):
        document = self.create()
        old_name = document.file.name
        with self.captureOnCommitCallbacks(execute=True):
            response = self.client.post(
                url("document", "change", document.pk), self.change_form(document, file=image_file("scan.png"))
            )
        self.assertEqual(response.status_code, 302)
        document.refresh_from_db()
        self.assertTrue(document.file.name.endswith(".png"))
        self.assertEqual(self.stored_files(), [document.file.name])
        self.assertFalse(Path(self.media_root, old_name).exists())

    def test_a_reviewed_document_is_read_only(self):
        for review in (services.verify_document, services.reject_document):
            document = review(document=self.create(), actor=self.admin, request=None)
            form = self.client.get(url("document", "change", document.pk)).context["adminform"].form
            with self.subTest(review=review.__name__):
                self.assertEqual(set(form.fields), {"profile", "document_type", "verification_status", "is_active"})
            self.client.post(
                url("document", "change", document.pk),
                self.change_form(document, document_number="forged", file=pdf_file("new.pdf"), verification_status="PENDING"),
            )
            stored = Document.objects.get(pk=document.pk)
            self.assertEqual((stored.document_number, stored.file.name, stored.verification_status),
                             ("P-1", document.file.name, document.verification_status))
        self.assertFalse(logs().filter(changes__has_key="document_number").exists())

    def test_a_form_opened_before_the_review_cannot_save_over_it(self):
        document = self.create()
        self.assertIn("document_number", self.client.get(url("document", "change", document.pk)).context["adminform"].form.fields)
        services.verify_document(document=document, actor=self.admin, request=None)
        self.client.post(url("document", "change", document.pk), self.change_form(document, document_number="late"))
        self.assertEqual(Document.objects.get().document_number, "P-1")
        self.assertFalse(logs().filter(changes__has_key="document_number").exists())


class DeletionTests(AdminTestCase):
    def test_even_a_superuser_cannot_delete(self):
        # سياسة النظام: لا حذف نهائي للوثائق، حتى للسوبر أدمن
        document = self.create()
        response = self.client.post(url("document", "delete", document.pk), {"post": "yes"})
        self.assertEqual(response.status_code, 403)
        self.assertTrue(Document.objects.filter(pk=document.pk).exists())
        self.assertEqual(self.stored_files(), [document.file.name])

    def test_staff_with_the_delete_permission_still_cannot_delete(self):
        document = self.create()
        staff = create_account(username="document.manager", is_staff=True, actor=system_actor("test setup"))
        staff.user_permissions.add(
            *Permission.objects.filter(codename__in=["view_document", "change_document", "delete_document"])
        )
        self.client.force_login(staff)
        self.assertEqual(self.client.get(url("document", "delete", document.pk)).status_code, 403)
        self.assertEqual(self.client.post(url("document", "delete", document.pk), {"post": "yes"}).status_code, 403)
        changelist = self.client.get(url("document", "changelist"))
        self.assertNotIn("delete_selected", changelist.context["cl"].model_admin.get_actions(changelist.wsgi_request))
        self.client.post(
            url("document", "changelist"), {"action": "delete_selected", "_selected_action": [document.pk], "post": "yes"}
        )
        self.assertTrue(Document.objects.exists())
        self.assertEqual(self.stored_files(), [document.file.name])
        self.assertFalse(logs().filter(action=AuditLog.Action.DELETE).exists())


class PermissionTests(AdminTestCase):
    def test_staff_without_permission_is_refused_and_nothing_is_recorded(self):
        staff = create_account(username="staff.only", is_staff=True, actor=system_actor("test setup"))
        self.client.force_login(staff)
        self.assertEqual(self.client.post(url("document", "add"), self.add_form()).status_code, 403)
        self.assertEqual(self.client.get(url("documenttype", "changelist")).status_code, 403)
        self.assertFalse(Document.objects.exists())
        self.assertFalse(logs().exists())

    def test_a_django_permission_alone_does_not_add_a_document(self):
        staff = create_account(username="document.clerk", is_staff=True, actor=system_actor("test setup"))
        staff.user_permissions.add(*Permission.objects.filter(codename__in=["add_document", "view_document"]))
        self.client.force_login(staff)
        self.assertEqual(self.client.post(url("document", "add"), self.add_form()).status_code, 403)
        self.assertFalse(Document.objects.exists())
        self.assertEqual(self.stored_files(), [])
        refusal = AuditLog.objects.get(action=AuditLog.Action.AUTHZ_DECISION)
        self.assertEqual((refusal.actor, refusal.changes["code"], refusal.target_object_id), (staff, "document.add_document", None))

    def test_staff_with_an_engine_grant_is_recorded_as_the_actor(self):
        staff = create_account(username="document.clerk", is_staff=True, actor=system_actor("test setup"))
        staff.user_permissions.add(*Permission.objects.filter(codename__in=["add_document", "view_document"]))
        self.grant(staff, ["document.add_document"], "GLOBAL")
        self.client.force_login(staff)
        self.assertEqual(self.client.post(url("document", "add"), self.add_form()).status_code, 302)
        self.assertEqual(logs().get().actor, staff)


class AdminRefusalTests(AdminTestCase):

    def setUp(self):
        super().setUp()
        self.clerk = create_account(username="document.editor", is_staff=True, actor=system_actor("test setup"))
        self.clerk.user_permissions.add(*Permission.objects.filter(codename__in=["view_document", "change_document"]))
        self.client.force_login(self.clerk)
        self.document = self.create()

    def refusals(self):
        return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION)

    def test_a_refused_edit_is_recorded_and_not_saved(self):
        old_name = self.document.file.name
        response = self.client.post(url("document", "change", self.document.pk),
                                    self.change_form(self.document, document_number="P-2", file=image_file("new.png")))
        self.assertEqual(response.status_code, 403)
        stored = Document.objects.get(pk=self.document.pk)
        self.assertEqual((stored.document_number, stored.file.name), ("P-1", old_name))
        self.assertEqual(self.stored_files(), [old_name])
        self.assertFalse(logs().filter(action=AuditLog.Action.UPDATE).exists())
        self.assertFalse(LogEntry.objects.exists())
        refusal = self.refusals().get()
        self.assertEqual((refusal.actor, refusal.changes["code"], refusal.target_object_id),
                         (self.clerk, "document.change_document", self.document.pk))

    def test_with_the_engine_grant_the_same_edit_is_saved(self):
        self.grant(self.clerk, ["document.change_document"], "GLOBAL")
        response = self.client.post(url("document", "change", self.document.pk), self.change_form(self.document, document_number="P-2"))
        self.assertEqual(response.status_code, 302)
        self.assertEqual(Document.objects.get(pk=self.document.pk).document_number, "P-2")
        self.assertFalse(self.refusals().exists())

    def test_an_error_that_is_not_a_refusal_still_rolls_the_form_back_and_records_nothing(self):
        self.grant(self.clerk, ["document.change_document"], "GLOBAL")
        with mock.patch("apps.document.services.record_event", side_effect=RuntimeError("audit write failed")), \
                self.assertRaises(RuntimeError):
            self.client.post(url("document", "change", self.document.pk), self.change_form(self.document, document_number="P-2"))
        self.assertEqual(Document.objects.get(pk=self.document.pk).document_number, "P-1")
        self.assertFalse(self.refusals().exists())
        self.assertFalse(services._deciding.get())

    def test_only_the_document_form_is_changed(self):
        from django.contrib import admin as django_admin

        from apps.document.admin import DocumentAdmin

        for model, model_admin in django_admin.site._registry.items():
            if model is Document:
                continue
            with self.subTest(model=model._meta.label):
                self.assertIsNot(type(model_admin).changeform_view, DocumentAdmin.changeform_view)
        from django.db import transaction

        from apps.authorization import engine

        with self.assertRaises(PermissionDenied), transaction.atomic():
            engine.require(self.clerk, "document.change_document", self.document)
        self.assertFalse(self.refusals().exists())
