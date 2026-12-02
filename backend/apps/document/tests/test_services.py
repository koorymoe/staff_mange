from datetime import date
from pathlib import Path
from unittest import mock

from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.storage import FileSystemStorage
from django.core.files.uploadedfile import SimpleUploadedFile
from django.db import transaction

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization.models import Scope
from apps.document import codes, services
from apps.document.models import Document
from core.system_actor import system_actor

from .helpers import MediaTestCase, image_file, pdf_file

Status = Document.VerificationStatus


def logs():
    return AuditLog.objects.filter(target_content_type__app_label="document").order_by("id")


def failing_audit():
    return mock.patch("apps.document.services.record_event", side_effect=RuntimeError("audit write failed"))


class ServiceTestCase(MediaTestCase):
    def create(self, **fields):
        return services.create_document(
            profile=self.profile, document_type=self.passport, file=fields.pop("file", pdf_file()), actor=self.owner, **fields, request=None
        )

    def stored(self, document):
        return Path(self.media_root, document.file.name).exists()


class CreateTests(ServiceTestCase):
    def test_creates_a_pending_document_with_one_create_event(self):
        document = self.create(document_number="A123", issue_date=date(2024, 1, 1), issuing_authority="الجوازات")
        log = logs().get()
        self.assertEqual((log.action, log.target, log.actor, log.changes), (AuditLog.Action.CREATE, document, self.owner, None))
        self.assertRegex(document.file.name, r"^documents/[0-9a-f]{32}\.pdf$")
        self.assertTrue(self.stored(document))

    def test_an_invalid_document_saves_nothing_and_stores_nothing(self):
        for fields in (
            {"file": SimpleUploadedFile("fake.pdf", b"not a pdf")},
            {"issue_date": date(2025, 1, 1), "expiry_date": date(2024, 1, 1)},
        ):
            with self.subTest(fields=list(fields)), self.assertRaises(ValidationError):
                self.create(**fields)
        self.assertFalse(Document.objects.exists())
        self.assertFalse(logs().exists())
        self.assertEqual(self.stored_files(), [])

    def test_a_failed_audit_write_leaves_no_row_and_no_file(self):
        with failing_audit(), self.assertRaises(RuntimeError):
            self.create()
        self.assertFalse(Document.objects.exists())
        self.assertEqual(self.stored_files(), [])


class UpdateTests(ServiceTestCase):
    def test_changed_fields_are_recorded(self):
        document = self.create()
        services.update_document(document=document, actor=self.owner, document_number="B7", issuing_authority="", request=None)
        log = logs().last()
        self.assertEqual(log.action, AuditLog.Action.UPDATE)
        self.assertEqual(log.changes, {"document_number": {"old": None, "new": "B7"}})

    def test_an_edit_without_changes_records_no_diff(self):
        document = self.create(document_number="B7")
        services.update_document(document=document, actor=self.owner, document_number="B7", request=None)
        self.assertIsNone(logs().last().changes)

    def test_replacing_the_file_removes_the_old_one_only_after_commit(self):
        document = self.create()
        old_name = document.file.name
        with self.captureOnCommitCallbacks(execute=False) as pending:
            document = services.update_document(document=document, actor=self.owner, file=image_file("photo.png"), request=None)
            self.assertTrue(Path(self.media_root, old_name).exists())
        for callback in pending:
            callback()
        self.assertFalse(Path(self.media_root, old_name).exists())
        self.assertEqual(self.stored_files(), [document.file.name])
        self.assertRegex(document.file.name, r"^documents/[0-9a-f]{32}\.png$")

    def test_a_replaced_file_that_cannot_be_removed_is_logged_and_the_edit_stands(self):
        document = self.create()
        old_name = document.file.name
        with mock.patch.object(FileSystemStorage, "delete", side_effect=OSError("disk is read-only")):
            with self.assertLogs("apps.document.services", level="ERROR") as logged:
                with self.captureOnCommitCallbacks(execute=True):
                    edited = services.update_document(document=document, actor=self.owner, file=image_file("photo.png"), request=None)
        stored = Document.objects.get()
        self.assertEqual(stored.file.name, edited.file.name)
        self.assertNotEqual(stored.file.name, old_name)
        self.assertEqual(logs().last().action, AuditLog.Action.UPDATE)
        self.assertIn(f"Document {document.pk}: replace_file was saved, but file {old_name}", logged.output[0])
        self.assertEqual(sorted(self.stored_files()), sorted([old_name, stored.file.name]))

    def test_a_failed_audit_write_keeps_the_old_file_and_drops_the_new_one(self):
        document = self.create()
        old_name = document.file.name
        with self.captureOnCommitCallbacks(execute=True), failing_audit(), self.assertRaises(RuntimeError):
            services.update_document(document=document, actor=self.owner, file=image_file("photo.png"), request=None)
        self.assertEqual(Document.objects.get().file.name, old_name)
        self.assertEqual(self.stored_files(), [old_name])
        self.assertEqual(logs().count(), 1)

    def test_an_invalid_replacement_changes_nothing(self):
        document = self.create()
        old_name = document.file.name
        with self.assertRaises(ValidationError):
            services.update_document(document=document, actor=self.owner, file=SimpleUploadedFile("fake.png", b"no"), request=None)
        self.assertEqual(Document.objects.get().file.name, old_name)
        self.assertEqual(self.stored_files(), [old_name])
        self.assertEqual(logs().count(), 1)

    def test_only_the_document_data_can_be_edited_here(self):
        document = self.create()
        for fields in ({"verification_status": Status.VERIFIED}, {"is_active": False}, {"profile": None}, {"verified_by": self.owner}):
            with self.subTest(fields=list(fields)), self.assertRaises(ValueError) as refused:
                services.update_document(document=document, actor=self.owner, **fields, request=None)
            self.assertIn("not edited through update_document()", str(refused.exception))
        document.refresh_from_db()
        self.assertEqual((document.verification_status, document.is_active), (Status.PENDING, True))
        self.assertEqual(logs().count(), 1)


class ReviewedLockTests(ServiceTestCase):
    def test_a_reviewed_document_refuses_every_edit(self):
        for review in (services.verify_document, services.reject_document):
            document = review(document=self.create(document_number="R1"), actor=self.checker, request=None)
            stored = document.file.name
            for fields in (
                {"document_number": "R2"},
                {"issue_date": date(2020, 1, 1)},
                {"issuing_authority": "x"},
                {"file": pdf_file("other.pdf")},
            ):
                with self.subTest(review=review.__name__, fields=list(fields)), self.assertRaises(ValueError) as refused:
                    services.update_document(document=document, actor=self.owner, **fields, request=None)
                self.assertEqual(str(refused.exception), "Cannot edit a document that has already been reviewed.")
            document.refresh_from_db()
            self.assertEqual((document.document_number, document.issue_date, document.file.name), ("R1", None, stored))
        self.assertFalse(logs().filter(action=AuditLog.Action.UPDATE, changes__has_key="document_number").exists())
        self.assertEqual(len(self.stored_files()), 2)

    def test_a_stale_copy_cannot_edit_a_document_reviewed_since(self):
        stale = self.create()
        services.verify_document(document=Document.objects.get(pk=stale.pk), actor=self.checker, request=None)
        self.assertEqual(stale.verification_status, Status.PENDING)
        with self.assertRaises(ValueError):
            services.update_document(document=stale, actor=self.owner, document_number="late", request=None)
        self.assertEqual(Document.objects.get().document_number, "")


class ReviewTests(ServiceTestCase):
    def setUp(self):
        super().setUp()
        self.reviewer = create_account(username="document.reviewer")
        self.grant(self.reviewer, [codes.VERIFY, codes.REJECT], Scope.Type.GLOBAL)

    def test_verify_records_the_reviewer_time_note_and_event(self):
        document = services.verify_document(document=self.create(), actor=self.reviewer, note="مطابق", request=None)
        document.refresh_from_db()
        self.assertEqual(
            (document.verification_status, document.verified_by, document.verification_note),
            (Status.VERIFIED, self.reviewer, "مطابق"),
        )
        self.assertIsNotNone(document.verified_at)
        log = logs().last()
        self.assertEqual((log.action, log.actor), (AuditLog.Action.UPDATE, self.reviewer))
        self.assertEqual(log.changes, {"verification_status": {"old": "PENDING", "new": "VERIFIED"}})

    def test_reject_records_the_reason(self):
        document = services.reject_document(document=self.create(), actor=self.reviewer, note="الصورة غير واضحة", request=None)
        document.refresh_from_db()
        self.assertEqual((document.verification_status, document.verification_note), (Status.REJECTED, "الصورة غير واضحة"))
        self.assertEqual(logs().last().changes, {"verification_status": {"old": "PENDING", "new": "REJECTED"}})

    def test_a_failed_audit_write_keeps_the_document_pending(self):
        document = self.create()
        with failing_audit(), self.assertRaises(RuntimeError):
            services.verify_document(document=document, actor=self.reviewer, request=None)
        document = Document.objects.get()
        self.assertEqual((document.verification_status, document.verified_by, document.verified_at), (Status.PENDING, None, None))

    def test_a_document_is_reviewed_once(self):
        for first, second in (
            (services.verify_document, services.verify_document),
            (services.verify_document, services.reject_document),
            (services.reject_document, services.verify_document),
            (services.reject_document, services.reject_document),
        ):
            document = first(document=self.create(), actor=self.reviewer, note="first", request=None)
            with self.subTest(first=first.__name__, second=second.__name__), self.assertRaises(ValidationError) as refused:
                second(document=document, actor=self.reviewer, note="second", request=None)
            self.assertEqual(refused.exception.code, "already_reviewed")
            stored = Document.objects.get(pk=document.pk)
            self.assertEqual((stored.verification_status, stored.verification_note), (document.verification_status, "first"))
        self.assertEqual(logs().filter(changes__has_key="verification_status").count(), 4)

    def test_a_stale_pending_copy_cannot_review_again(self):
        stale = self.create()
        services.reject_document(document=Document.objects.get(pk=stale.pk), actor=self.reviewer, note="no", request=None)
        with self.assertRaises(ValidationError):
            services.verify_document(document=stale, actor=self.reviewer, request=None)
        self.assertEqual(Document.objects.get().verification_status, Status.REJECTED)

    def test_the_review_works_on_the_stored_row(self):
        stale = self.create()
        Document.objects.filter(pk=stale.pk).update(document_number="from-db")
        stale.document_number = "changed in memory"
        services.verify_document(document=stale, actor=self.reviewer, request=None)
        self.assertEqual(logs().last().changes, {"verification_status": {"old": "PENDING", "new": "VERIFIED"}})
        self.assertEqual(Document.objects.get().document_number, "from-db")


class ArchiveTests(ServiceTestCase):
    def test_archive_and_restore(self):
        document = services.archive_document(document=self.create(), actor=self.owner, request=None)
        self.assertFalse(Document.objects.get().is_active)
        services.restore_document(document=document, actor=self.owner, request=None)
        self.assertTrue(Document.objects.get().is_active)
        self.assertEqual(
            list(logs().values_list("action", flat=True)),
            [AuditLog.Action.CREATE, AuditLog.Action.SOFT_DELETE, AuditLog.Action.RESTORE],
        )
        self.assertTrue(self.stored(document))

    def test_a_failed_audit_write_keeps_the_document_active(self):
        document = self.create()
        with failing_audit(), self.assertRaises(RuntimeError):
            services.archive_document(document=document, actor=self.owner, request=None)
        self.assertTrue(Document.objects.get().is_active)


    def test_archiving_a_reviewed_document_keeps_its_review_and_data(self):
        document = services.verify_document(document=self.create(document_number="V1"), actor=self.checker, request=None)
        document.document_number = "changed in memory"
        services.archive_document(document=document, actor=self.owner, request=None)
        stored = Document.objects.get()
        self.assertEqual((stored.is_active, stored.verification_status, stored.document_number), (False, Status.VERIFIED, "V1"))
        restored = services.restore_document(document=stored, actor=self.owner, request=None)
        self.assertEqual((restored.is_active, restored.verification_status), (True, Status.VERIFIED))
        with self.assertRaises(ValidationError):
            services.reject_document(document=restored, actor=self.checker, request=None)
        with self.assertRaises(ValueError):
            services.update_document(document=restored, actor=self.owner, document_number="V2", request=None)


class RepeatedTransitionTests(ServiceTestCase):
    def test_archiving_an_archived_document_is_refused(self):
        document = services.archive_document(document=self.create(), actor=self.owner, request=None)
        before = logs().count()
        with self.assertRaises(ValidationError) as refused:
            services.archive_document(document=document, actor=self.owner, request=None)
        self.assertEqual(refused.exception.code, "already_archived")
        self.assertFalse(Document.objects.get().is_active)
        self.assertEqual(logs().count(), before)

    def test_restoring_an_active_document_is_refused(self):
        document = self.create()
        with self.assertRaises(ValidationError) as refused:
            services.restore_document(document=document, actor=self.owner, request=None)
        self.assertEqual(refused.exception.code, "already_active")
        self.assertTrue(Document.objects.get().is_active)
        self.assertEqual(list(logs().values_list("action", flat=True)), [AuditLog.Action.CREATE])

    def test_the_stored_state_decides_not_a_stale_copy(self):
        stale = self.create()
        services.archive_document(document=Document.objects.get(pk=stale.pk), actor=self.owner, request=None)
        self.assertTrue(stale.is_active)
        with self.assertRaises(ValidationError):
            services.archive_document(document=stale, actor=self.owner, request=None)
        stale.is_active = False
        restored = services.restore_document(document=stale, actor=self.owner, request=None)
        self.assertTrue(restored.is_active)
        self.assertEqual(
            list(logs().values_list("action", flat=True)),
            [AuditLog.Action.CREATE, AuditLog.Action.SOFT_DELETE, AuditLog.Action.RESTORE],
        )

    def test_a_refused_transition_does_not_open_the_review_lock(self):
        document = services.verify_document(document=self.create(document_number="V1"), actor=self.checker, request=None)
        document.document_number = "changed in memory"
        with self.assertRaises(ValidationError):
            services.restore_document(document=document, actor=self.owner, request=None)
        stored = Document.objects.get()
        self.assertEqual((stored.document_number, stored.verification_status, stored.is_active), ("V1", Status.VERIFIED, True))


class DeleteTests(ServiceTestCase):
    def setUp(self):
        super().setUp()
        self.root = create_account(username="root.deleter", is_staff=True, is_superuser=True, actor=system_actor("test setup"))

    def test_a_superuser_deletes_the_row_then_the_file_after_commit(self):
        document = self.create(document_number="D1")
        document_id, stored = document.pk, document.file.name
        with self.captureOnCommitCallbacks(execute=False) as pending:
            services.delete_document(document=document, actor=self.root, request=None)
            self.assertFalse(Document.objects.exists())
            self.assertTrue(Path(self.media_root, stored).exists())
        for callback in pending:
            callback()
        self.assertEqual(self.stored_files(), [])
        log = logs().get(action=AuditLog.Action.DELETE)
        self.assertEqual((log.actor, log.target_object_id, log.target), (self.root, document_id, None))
        self.assertEqual(
            log.changes,
            {"profile": self.profile.pk, "document_type": self.passport.pk, "verification_status": "PENDING", "is_active": True},
        )

    def test_reviewed_and_archived_documents_can_be_deleted(self):
        reviewed = services.verify_document(document=self.create(), actor=self.root, request=None)
        document = services.archive_document(document=reviewed, actor=self.root, request=None)
        with self.captureOnCommitCallbacks(execute=True):
            services.delete_document(document=document, actor=self.root, request=None)
        self.assertEqual(logs().get(action=AuditLog.Action.DELETE).changes["verification_status"], "VERIFIED")
        self.assertEqual(self.stored_files(), [])

    def test_only_an_active_superuser_may_delete(self):
        document = self.create()
        staff = create_account(username="staff.deleter", is_staff=True, actor=system_actor("test setup"))
        inactive_root = create_account(username="root.inactive", is_staff=True, is_superuser=True, is_active=False, actor=system_actor("test setup"))
        for actor in (None, self.owner, staff, inactive_root):
            with self.subTest(actor=actor), self.assertRaises(PermissionDenied):
                services.delete_document(document=document, actor=actor, request=None)
        self.assertTrue(Document.objects.exists())
        self.assertEqual(len(self.stored_files()), 1)
        self.assertFalse(logs().filter(action=AuditLog.Action.DELETE).exists())
        with self.captureOnCommitCallbacks(execute=True):
            services.delete_document(document=document, actor=self.root, request=None)
        self.assertFalse(Document.objects.exists())
        self.assertEqual(logs().get(action=AuditLog.Action.DELETE).actor, self.root)

    def test_a_failed_audit_write_keeps_the_row_and_the_file(self):
        document = self.create()
        with self.captureOnCommitCallbacks(execute=True) as pending, failing_audit(), self.assertRaises(RuntimeError):
            services.delete_document(document=document, actor=self.root, request=None)
        self.assertEqual(pending, [])
        self.assertTrue(Document.objects.exists())
        self.assertEqual(len(self.stored_files()), 1)

    def test_a_rolled_back_transaction_keeps_the_file(self):
        document = self.create()
        with self.captureOnCommitCallbacks(execute=True) as pending:
            with self.assertRaises(RuntimeError), transaction.atomic():
                services.delete_document(document=document, actor=self.root, request=None)
                raise RuntimeError("the surrounding work failed")
        self.assertEqual(pending, [])
        self.assertTrue(Document.objects.exists())
        self.assertEqual(len(self.stored_files()), 1)

    def test_a_file_that_cannot_be_removed_is_logged_and_the_deletion_stands(self):
        document = self.create()
        with mock.patch.object(FileSystemStorage, "delete", side_effect=OSError("disk is read-only")):
            with self.assertLogs("apps.document.services", level="ERROR") as logged:
                with self.captureOnCommitCallbacks(execute=True):
                    services.delete_document(document=document, actor=self.root, request=None)
        self.assertFalse(Document.objects.exists())
        self.assertTrue(logs().filter(action=AuditLog.Action.DELETE).exists())
        self.assertIn(f"Document {document.pk}: delete was saved, but file", logged.output[0])

    def test_a_document_whose_file_is_already_gone_is_deleted(self):
        document = self.create()
        Path(self.media_root, document.file.name).unlink()
        with self.captureOnCommitCallbacks(execute=True):
            services.delete_document(document=document, actor=self.root, request=None)
        self.assertFalse(Document.objects.exists())

    def test_a_document_without_a_stored_file_is_deleted_without_touching_storage(self):
        document = self.create()
        Path(self.media_root, document.file.name).unlink()
        Document.objects.filter(pk=document.pk).update(file="")
        with self.captureOnCommitCallbacks(execute=True) as pending:
            services.delete_document(document=document, actor=self.root, request=None)
        self.assertEqual(pending, [])
        self.assertFalse(Document.objects.exists())


class LookupAuditTests(ServiceTestCase):
    def test_record_lookup_save(self):
        services.record_lookup_save(instance=self.passport, is_create=True, actor=self.owner)
        services.record_lookup_save(instance=self.passport, is_create=False, actor=self.owner)
        self.assertEqual(
            list(logs().values_list("action", "changes")), [(AuditLog.Action.CREATE, None), (AuditLog.Action.UPDATE, None)]
        )

    def test_record_event_is_the_audit_entry_point(self):
        self.assertIs(services.record_event, record_event)
