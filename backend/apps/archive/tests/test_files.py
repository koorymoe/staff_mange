import io
import shutil
import tempfile
import threading
import uuid
from pathlib import Path
from unittest import mock

from django.conf import settings
from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, TransactionTestCase, override_settings
from django.utils import timezone
from PIL import Image
from pypdf import PdfWriter

from apps.audit.models import AuditLog

from .. import codes
from ..models import ArchiveEvent, ArchiveFile, ArchiveLetter, AttachmentPolicy, FileImmutable
from ..services import files, inspection, letters
from ..storage import FOLDER, PrivateArchiveStorage
from .test_letters import SUBJECT, LettersFixture



# --- ملفات الاختبار ---

def pdf_bytes(pages=1, password=None, marker=""):
    writer = PdfWriter()
    for _ in range(pages):
        writer.add_blank_page(width=200, height=200)
    if marker:
        writer.add_metadata({"/Subject": marker})
    if password:
        writer.encrypt(user_password=password, owner_password=password, algorithm="RC4-128")
    buffer = io.BytesIO()
    writer.write(buffer)
    return buffer.getvalue()


def image_bytes(fmt="PNG", colour="white"):
    buffer = io.BytesIO()
    Image.new("RGB", (8, 8), colour).save(buffer, format=fmt)
    return buffer.getvalue()


def upload(name="كتاب رسمي.pdf", content=None):
    return SimpleUploadedFile(name, pdf_bytes() if content is None else content)


def stored_files():
    root = Path(settings.MEDIA_ROOT) / FOLDER
    return sorted(str(path.relative_to(root)) for path in root.rglob("*") if path.is_file()) if root.exists() else []


TEST_LIMITS = {"max_file_bytes": 5 * 1024 * 1024, "max_pages": 50}


def limits_policy(**overrides):
    return AttachmentPolicy(**{**TEST_LIMITS, **overrides})


def configure_policy(**overrides):
    return AttachmentPolicy.objects.create(**{**TEST_LIMITS, **overrides})


def isolate_media(test, *, policy=True):
    media = tempfile.mkdtemp(prefix="archive-files-")
    test.addCleanup(shutil.rmtree, media, True)
    test.enterContext(override_settings(MEDIA_ROOT=media))
    if policy:
        configure_policy()


class FilesFixture(LettersFixture):

    def make_files_world(self):
        isolate_media(self)
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.ADD_FILE,
                                 codes.REPLACE_FILE, codes.DOWNLOAD_FILE, at=self.dept)
        self.letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))

    def add(self, actor=None, content=None, name="كتاب رسمي.pdf", letter=None, upload_id=None):
        return files.add_file(actor=actor or self.clerk, letter=letter or self.letter,
                              upload=upload(name, content), upload_id=upload_id or uuid.uuid4())


class InspectionTests(TestCase):

    def setUp(self):
        isolate_media(self, policy=False)

    def failure(self, name, content, policy=None):
        with self.assertRaises(ValidationError) as caught:
            inspection.inspect(SimpleUploadedFile(name, content), policy or limits_policy())
        return caught.exception.message_dict["file"][0]

    # --- فحص المحتوى ---
    def test_a_valid_pdf_is_measured_and_fingerprinted(self):
        content = pdf_bytes(pages=3)
        result = inspection.inspect(SimpleUploadedFile("a.pdf", content), limits_policy())
        self.assertEqual((result.kind, result.page_count, result.size), ("application/pdf", 3, len(content)))
        self.assertRegex(result.sha256, r"^[0-9a-f]{64}$")

    def test_bad_inputs_are_refused_with_safe_messages(self):
        cases = {
            "empty": ("a.pdf", b"", inspection.EMPTY),
            "broken pdf": ("a.pdf", b"%PDF-1.7\n1 0 obj << /Type /Catalog >> broken", inspection.BROKEN_PDF),
            "text named pdf": ("a.pdf", b"hello", inspection.NOT_VALID),
            "pdf named png": ("a.png", pdf_bytes(), inspection.NOT_VALID),
            "executable": ("a.exe", b"MZ\x90\x00", inspection.NOT_VALID),
            "encrypted": ("a.pdf", pdf_bytes(password="secret"), inspection.ENCRYPTED_PDF),
        }
        for label, (name, content, expected) in cases.items():
            with self.subTest(label=label):
                message = self.failure(name, content)
                self.assertEqual(message, expected)
                self.assertNotIn("/", message.replace("JPG/PNG", ""))

    def test_scanner_style_images_are_accepted_as_one_page(self):
        for fmt, kind in (("PNG", "image/png"), ("JPEG", "image/jpeg")):
            with self.subTest(fmt=fmt):
                result = inspection.inspect(SimpleUploadedFile(f"scan.{fmt.lower()}", image_bytes(fmt)),
                                            limits_policy())
                self.assertEqual((result.kind, result.page_count), (kind, 1))

    def test_configured_limits_are_enforced_and_none_are_invented(self):
        content = pdf_bytes(pages=4)
        self.assertEqual(inspection.inspect(SimpleUploadedFile("a.pdf", content), limits_policy()).page_count, 4)
        self.assertIn("حجم", self.failure("a.pdf", content, limits_policy(max_file_bytes=len(content) - 1)))
        self.assertIn("الصفحات", self.failure("a.pdf", content, limits_policy(max_pages=3)))
        self.assertEqual(self.failure("a.png", image_bytes(), limits_policy(accept_images=False)),
                         inspection.IMAGES_OFF)


class AddFileTests(FilesFixture, TestCase):
    def setUp(self):
        self.make_files_world()

    # --- الإضافة ---
    def test_an_authorised_upload_is_stored_privately_and_audited(self):
        record = self.add()
        self.assertEqual((record.page_count, record.content_type, record.is_current), (1, "application/pdf", True))
        self.assertEqual(stored_files(), [record.file.name])
        self.assertTrue(record.file.name.endswith(".pdf"))
        self.assertNotIn("كتاب", record.file.name)
        with self.assertRaises(ValueError):
            record.file.url
        self.assertEqual(list(self.letter.events.values_list("kind", flat=True))[-1], "FILE_ADDED")
        entry = AuditLog.objects.get(changes__event="file_added")
        self.assertNotIn(record.file.name, str(entry.changes))
        self.assertNotIn("كتاب رسمي", str(entry.changes))
        self.assertNotIn(SUBJECT, str(entry.changes))

    def test_without_add_file_it_is_refused_and_nothing_is_stored(self):
        viewer = self.person("viewer", "UNIT", codes.VIEW_LETTER, at=self.dept)
        with self.assertRaises(PermissionDenied):
            self.add(actor=viewer)
        self.assertEqual((ArchiveFile.objects.count(), stored_files()), (0, []))

    def test_a_stranger_cannot_learn_the_letter_exists(self):
        stranger = self.person("stranger", "UNIT", codes.ADD_FILE, codes.VIEW_LETTER, at=self.other)
        with self.assertRaises(files.AttachmentNotFound):
            self.add(actor=stranger)
        self.assertFalse(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, target_object_id=self.letter.pk,
                                                 actor=stranger).exists())

    def test_duplicates_and_retries(self):
        upload_id = uuid.uuid4()
        first = self.add(upload_id=upload_id)
        self.assertEqual(self.add(upload_id=upload_id).pk, first.pk)
        with self.assertRaises(ValidationError):
            self.add()
        other = self.person("other.clerk", "UNIT", codes.ADD_FILE, codes.VIEW_LETTER, at=self.dept)
        with self.assertRaises(ValidationError):
            self.add(actor=other, upload_id=upload_id, content=pdf_bytes(pages=2))
        self.assertEqual((ArchiveFile.objects.count(), len(stored_files())), (1, 1))

    def test_an_archived_letter_takes_no_new_files(self):
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(state="ARCHIVED", archived_at=timezone.now(), archived_by=self.clerk, archived_from_state="REGISTERED")
        with self.assertRaises(ValidationError):
            self.add()
        self.assertEqual(stored_files(), [])

    def test_a_confidential_letter_needs_the_level_code(self):
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["confidential"])
        with self.assertRaises(files.AttachmentNotFound):
            self.add()
        self.scoped(self.clerk, "UNIT", codes.VIEW_CONFIDENTIAL, organisation_unit=self.dept)
        self.assertEqual(self.add().letter_id, self.letter.pk)

    # --- الفشل الجزئي ---
    def test_a_storage_failure_leaves_no_record(self):
        with mock.patch.object(PrivateArchiveStorage, "_save", side_effect=OSError("disk full")), \
                self.assertRaises(OSError):
            self.add()
        self.assertEqual((ArchiveFile.objects.count(), stored_files()), (0, []))
        self.assertFalse(ArchiveEvent.objects.filter(kind="FILE_ADDED").exists())

    def test_a_failure_after_storing_removes_the_stored_file(self):
        with mock.patch("apps.archive.services.files.record_event", side_effect=RuntimeError("audit down")), \
                self.assertRaises(RuntimeError):
            self.add()
        self.assertEqual((ArchiveFile.objects.count(), stored_files()), (0, []))
        self.assertFalse(ArchiveEvent.objects.filter(kind="FILE_ADDED").exists())

    def test_records_cannot_be_edited_or_deleted(self):
        record = self.add()
        record.original_name = "x.pdf"
        for attempt in (record.save, record.delete, ArchiveFile.objects.all().delete):
            with self.subTest(attempt=attempt), self.assertRaises(FileImmutable):
                attempt()


class ReplaceFileTests(FilesFixture, TestCase):
    def setUp(self):
        self.make_files_world()
        self.original = self.add()

    def replace(self, actor=None, reason="تصحيح صفحة مقلوبة", content=None, attachment=None, upload_id=None):
        return files.replace_file(actor=actor or self.clerk, attachment=attachment or self.original,
                                  upload=upload("corrected.pdf", content or pdf_bytes(pages=2)),
                                  upload_id=upload_id or uuid.uuid4(), reason=reason)

    # --- الاستبدال ---
    def test_a_replacement_keeps_the_old_version_and_its_reason(self):
        new = self.replace()
        self.original.refresh_from_db()
        self.assertEqual((self.original.is_current, new.is_current, new.supersedes_id), (False, True, self.original.pk))
        self.assertEqual(len(stored_files()), 2)
        event = self.letter.events.get(kind="FILE_REPLACED")
        self.assertEqual(event.details["reason"], "تصحيح صفحة مقلوبة")
        entry = AuditLog.objects.get(changes__event="file_replaced")
        self.assertNotIn("تصحيح", str(entry.changes))

    def test_reason_permission_and_content_rules(self):
        for reason in ("", "   "):
            with self.subTest(reason=reason), self.assertRaises(ValidationError):
                self.replace(reason=reason)
        adder = self.person("adder", "UNIT", codes.ADD_FILE, codes.VIEW_LETTER, at=self.dept)
        with self.assertRaises(PermissionDenied):
            self.replace(actor=adder)
        with self.assertRaises(ValidationError):
            self.replace(content=pdf_bytes())
        self.assertEqual((ArchiveFile.objects.count(), len(stored_files())), (1, 1))

    def test_only_the_current_version_can_be_replaced_once(self):
        self.replace()
        with self.assertRaises(ValidationError):
            self.replace(content=pdf_bytes(pages=3))

    def test_an_archived_letter_refuses_replacement(self):
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(state="ARCHIVED", archived_at=timezone.now(), archived_by=self.clerk, archived_from_state="REGISTERED")
        with self.assertRaises(ValidationError):
            self.replace()
        self.original.refresh_from_db()
        self.assertTrue(self.original.is_current)

    def test_a_failed_replacement_leaves_the_original_current(self):
        with mock.patch("apps.archive.services.files.record_event", side_effect=RuntimeError("audit down")), \
                self.assertRaises(RuntimeError):
            self.replace()
        self.original.refresh_from_db()
        self.assertTrue(self.original.is_current)
        self.assertEqual(stored_files(), [self.original.file.name])


class DownloadTests(FilesFixture, TestCase):
    def setUp(self):
        self.make_files_world()
        self.record = self.add()

    def read(self, actor):
        handle, record = files.open_file(actor=actor, file_id=self.record.pk)
        with handle:
            return handle.read(), record

    # --- التنزيل ---
    def test_download_returns_the_exact_content_and_is_audited(self):
        content, record = self.read(self.clerk)
        self.assertEqual(content[:5], b"%PDF-")
        self.assertEqual(len(content), record.size)
        entry = AuditLog.objects.get(changes__event="file_downloaded")
        self.assertNotIn(record.file.name, str(entry.changes))

    def test_download_needs_view_download_scope_and_level(self):
        viewer = self.person("viewer", "UNIT", codes.VIEW_LETTER, at=self.dept)
        with self.assertRaises(PermissionDenied):
            self.read(viewer)
        sibling = self.person("sibling", "UNIT", codes.VIEW_LETTER, codes.DOWNLOAD_FILE, at=self.other)
        with self.assertRaises(files.AttachmentNotFound):
            self.read(sibling)
        parent = self.person("parent", "SUBTREE", codes.VIEW_LETTER, codes.DOWNLOAD_FILE, at=self.college)
        self.assertEqual(self.read(parent)[1].pk, self.record.pk)
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["secret"])
        for actor in (parent, self.clerk):
            with self.subTest(actor=actor.username), self.assertRaises(files.AttachmentNotFound):
                self.read(actor)
        self.assertEqual(self.read(self.root)[1].pk, self.record.pk)

    def test_unknown_and_hidden_files_look_the_same(self):
        stranger = self.person("stranger", "UNIT", codes.VIEW_LETTER, codes.DOWNLOAD_FILE, at=self.other)
        for file_id in (self.record.pk, 999999):
            with self.subTest(file_id=file_id), self.assertRaises(files.AttachmentNotFound):
                files.open_file(actor=stranger, file_id=file_id)

    def test_knowing_the_storage_path_gives_no_url(self):
        with self.assertRaises(ValueError):
            self.record.file.storage.url(self.record.file.name)
        self.assertTrue(Path(self.record.file.storage.path(self.record.file.name)).is_relative_to(Path(settings.MEDIA_ROOT) / FOLDER))

    def test_a_missing_stored_file_is_reported_not_served(self):
        Path(self.record.file.storage.path(self.record.file.name)).unlink()
        with self.assertRaises(files.StoredFileMissing):
            self.read(self.clerk)


class FilesRaceTests(FilesFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_files_world()

    def race(self, work, count):
        from apps.organisation.tests import RaceWorker

        start = threading.Barrier(count)
        workers = [RaceWorker(f"w{index}", lambda: (start.wait(10), work())[1]) for index in range(count)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(30)
        return workers

    # --- التزامن ---
    def test_the_same_upload_retried_at_once_is_stored_once(self):
        upload_id = uuid.uuid4()
        workers = self.race(lambda: self.add(upload_id=upload_id).pk, 4)
        self.assertEqual([worker.error for worker in workers], [None] * 4)
        self.assertEqual(len({worker.result for worker in workers}), 1)
        self.assertEqual((ArchiveFile.objects.count(), len(stored_files())), (1, 1))

    def test_two_replacements_at_once_leave_one_current_version(self):
        original = self.add()
        contents = iter([pdf_bytes(pages=2), pdf_bytes(pages=3)])
        lock = threading.Lock()

        def work():
            with lock:
                content = next(contents)
            return files.replace_file(actor=self.clerk, attachment=original, upload=upload("c.pdf", content),
                                      upload_id=uuid.uuid4(), reason="تصحيح").pk

        workers = self.race(work, 2)
        errors = [worker.error for worker in workers if worker.error is not None]
        self.assertEqual(len(errors), 1)
        self.assertIsInstance(errors[0], ValidationError)
        self.assertEqual(ArchiveFile.objects.filter(letter=self.letter, is_current=True).count(), 1)
        self.assertEqual(len(stored_files()), ArchiveFile.objects.count())
