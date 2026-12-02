import uuid
from unittest import mock

from django.core.exceptions import PermissionDenied
from django.test import TestCase

from apps.audit.models import AuditLog

from .. import codes
from ..models import ArchiveFile, ArchiveLetter, FileImmutable, NumberingPolicy, PolicyImmutable
from ..services import files, letters, numbering
from ..storage import PrivateArchiveStorage
from .test_files import isolate_media, pdf_bytes, upload
from .test_letters import LettersFixture

FILE_CODES = (codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.ADD_FILE, codes.REPLACE_FILE, codes.DOWNLOAD_FILE)


class HardeningFixture(LettersFixture):
    def make_hardening_world(self):
        isolate_media(self)
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", *FILE_CODES, at=self.dept)
        self.letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))
        self.record = files.add_file(actor=self.clerk, letter=self.letter, upload=upload(), upload_id=uuid.uuid4())


class BulkWriteTests(HardeningFixture, TestCase):
    def setUp(self):
        self.make_hardening_world()

    # --- C5: لا تعديل جماعي ---
    def test_attachments_refuse_bulk_update(self):
        original = ArchiveFile.objects.values_list("sha256", "is_current", "file").get(pk=self.record.pk)
        self.record.sha256 = "0" * 64
        for attempt in (lambda: ArchiveFile.objects.filter(pk=self.record.pk).update(sha256="0" * 64),
                        lambda: ArchiveFile.objects.bulk_update([self.record], ["sha256"]),
                        lambda: ArchiveFile.objects.all().delete()):
            with self.subTest(attempt=attempt), self.assertRaises(FileImmutable):
                attempt()
        self.assertEqual(ArchiveFile.objects.values_list("sha256", "is_current", "file").get(pk=self.record.pk),
                         original)

    def test_policies_refuse_bulk_update_and_delete(self):
        policy = NumberingPolicy.objects.get(direction="IN", is_current=True)
        policy.prefix = "X"
        for attempt in (lambda: NumberingPolicy.objects.filter(pk=policy.pk).update(prefix="X"),
                        lambda: NumberingPolicy.objects.bulk_update([policy], ["prefix"]),
                        lambda: NumberingPolicy.objects.filter(direction="IN").delete()):
            with self.subTest(attempt=attempt), self.assertRaises(PolicyImmutable):
                attempt()
        self.assertEqual(NumberingPolicy.objects.get(pk=policy.pk).prefix, "IN")

    def test_services_that_save_single_fields_still_work(self):
        admin = self.person("settings.admin", "GLOBAL", codes.MANAGE_SETTINGS)
        new = numbering.publish_policy(actor=admin, direction="IN", padding=6)
        self.assertEqual(list(NumberingPolicy.objects.filter(direction="IN").values_list("version", "is_current")),
                         [(2, True), (1, False)])
        replaced = files.replace_file(actor=self.clerk, attachment=self.record, upload=upload("c.pdf", pdf_bytes(2)),
                                      upload_id=uuid.uuid4(), reason="تصحيح")
        self.record.refresh_from_db()
        self.assertEqual((self.record.is_current, replaced.is_current, new.padding), (False, True, 6))


class DownloadClosingTests(HardeningFixture, TestCase):
    def setUp(self):
        self.make_hardening_world()

    def downloads(self):
        return AuditLog.objects.filter(changes__event="file_downloaded").count()

    # --- C6: إغلاق الملف ---
    def test_a_failing_audit_closes_the_file_and_keeps_the_error(self):
        opened = []
        original_open = PrivateArchiveStorage.open

        def tracking_open(storage, name, mode="rb"):
            handle = original_open(storage, name, mode)
            opened.append(handle)
            return handle

        error = RuntimeError("audit down")
        with mock.patch.object(PrivateArchiveStorage, "open", tracking_open), \
                mock.patch("apps.archive.services.files.record_event", side_effect=error), \
                self.assertRaises(RuntimeError) as caught:
            files.open_file(actor=self.clerk, file_id=self.record.pk)
        self.assertIs(caught.exception, error)
        self.assertEqual(len(opened), 1)
        self.assertTrue(opened[0].closed)

    def test_a_file_that_cannot_be_opened_records_no_download(self):
        with mock.patch.object(PrivateArchiveStorage, "open", side_effect=OSError("io")), \
                self.assertRaises(OSError):
            files.open_file(actor=self.clerk, file_id=self.record.pk)
        self.assertEqual(self.downloads(), 0)

    def test_a_successful_download_is_recorded_once_and_stays_open(self):
        handle, _record = files.open_file(actor=self.clerk, file_id=self.record.pk)
        with handle:
            self.assertFalse(handle.closed)
            self.assertEqual(handle.read(5), b"%PDF-")
        self.assertEqual(self.downloads(), 1)


class RetryAccessTests(HardeningFixture, TestCase):
    def setUp(self):
        self.make_hardening_world()

    # --- C8: الوصول قبل إعادة الرفع السابق ---
    def test_a_normal_retry_still_returns_the_same_record(self):
        upload_id = uuid.uuid4()
        first = files.add_file(actor=self.clerk, letter=self.letter, upload=upload("b.pdf", pdf_bytes(2)),
                               upload_id=upload_id)
        again = files.add_file(actor=self.clerk, letter=self.letter, upload=upload("b.pdf", pdf_bytes(2)),
                               upload_id=upload_id)
        self.assertEqual(again.pk, first.pk)

    def test_losing_sight_of_the_letter_hides_the_earlier_upload(self):
        upload_id = uuid.uuid4()
        files.add_file(actor=self.clerk, letter=self.letter, upload=upload("b.pdf", pdf_bytes(2)), upload_id=upload_id)
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["secret"])
        with self.assertRaises(files.AttachmentNotFound):
            files.add_file(actor=self.clerk, letter=self.letter, upload=upload("b.pdf", pdf_bytes(2)),
                           upload_id=upload_id)

    def test_an_upload_id_is_never_returned_without_the_add_permission(self):
        upload_id = uuid.uuid4()
        uploader = self.person("uploader", "UNIT", codes.VIEW_LETTER, codes.ADD_FILE, at=self.dept)
        files.add_file(actor=uploader, letter=self.letter, upload=upload("b.pdf", pdf_bytes(2)), upload_id=upload_id)
        reader = self.person("reader", "UNIT", codes.VIEW_LETTER, at=self.dept)
        with self.assertRaises(PermissionDenied):
            files.add_file(actor=reader, letter=self.letter, upload=upload("b.pdf", pdf_bytes(2)), upload_id=upload_id)

    def test_a_replacement_retry_also_checks_access_first(self):
        upload_id = uuid.uuid4()
        replaced = files.replace_file(actor=self.clerk, attachment=self.record, upload=upload("c.pdf", pdf_bytes(3)),
                                      upload_id=upload_id, reason="تصحيح")
        again = files.replace_file(actor=self.clerk, attachment=self.record, upload=upload("c.pdf", pdf_bytes(3)),
                                   upload_id=upload_id, reason="تصحيح")
        self.assertEqual(again.pk, replaced.pk)
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["secret"])
        with self.assertRaises(files.AttachmentNotFound):
            files.replace_file(actor=self.clerk, attachment=self.record, upload=upload("c.pdf", pdf_bytes(3)),
                               upload_id=upload_id, reason="تصحيح")
        adder = self.person("adder", "UNIT", codes.VIEW_LETTER, codes.ADD_FILE, at=self.dept)
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["normal"])
        with self.assertRaises(PermissionDenied):
            files.replace_file(actor=adder, attachment=self.record, upload=upload("c.pdf", pdf_bytes(3)),
                               upload_id=upload_id, reason="تصحيح")
