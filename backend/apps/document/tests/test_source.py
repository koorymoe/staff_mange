import datetime
import io
import shutil
import tempfile

from django.contrib.auth import get_user_model
from django.core.exceptions import ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, override_settings
from django.utils import timezone
from PIL import Image

from apps.document import services
from apps.document import codes
from apps.document.codes import DOCUMENT_CODES
from apps.document.models import Document, DocumentType

from .helpers import grant

User = get_user_model()


class TemporaryMediaTestCase(TestCase):
    def setUp(self):
        media_root = tempfile.mkdtemp(prefix="document-source-tests-")
        self.addCleanup(shutil.rmtree, media_root, ignore_errors=True)
        media = override_settings(MEDIA_ROOT=media_root)
        media.enable()
        self.addCleanup(media.disable)
        super().setUp()


def _make_image(name="id.png", fmt="PNG", size=(10, 10), content_type="image/png"):
    buffer = io.BytesIO()
    Image.new("RGB", size, color="red").save(buffer, format=fmt)
    buffer.seek(0)
    return SimpleUploadedFile(name, buffer.read(), content_type=content_type)


def _make_pdf(name="cert.pdf"):
    return SimpleUploadedFile(name, b"%PDF-1.4\n%fake minimal pdf for tests\n", content_type="application/pdf")


class DocumentTypeModelTests(TestCase):
    def test_create_document_type(self):
        doc_type = DocumentType.objects.create(code="national-id", name_en="National ID")
        self.assertTrue(doc_type.is_active)

    def test_code_must_be_unique(self):
        DocumentType.objects.create(code="passport", name_en="Passport")
        from django.db import IntegrityError, transaction
        with self.assertRaises(IntegrityError):
            with transaction.atomic():
                DocumentType.objects.create(code="passport", name_en="Passport Duplicate")


class DocumentModelTests(TemporaryMediaTestCase):
    def setUp(self):
        super().setUp()
        self.user = User.objects.create_user(username="doc_model_user", password="pass12345")
        self.profile = self.user.profile
        grant(self.user, DOCUMENT_CODES)
        self.checker = User.objects.create_user(username="doc_model_checker", password="pass12345")
        grant(self.checker, [codes.VERIFY, codes.REJECT], "GLOBAL")
        self.doc_type = DocumentType.objects.create(code="national-id-model", name_en="National ID")

    def test_create_document(self):
        document = services.create_document(
            profile=self.profile, document_type=self.doc_type, file=_make_image(),
            actor=self.user, request=None,
        )
        self.assertEqual(document.verification_status, Document.VerificationStatus.PENDING)
        self.assertTrue(document.is_active)

    def test_expiry_before_issue_is_rejected(self):
        with self.assertRaises(ValidationError):
            services.create_document(
                profile=self.profile, document_type=self.doc_type, file=_make_image(),
                actor=self.user, request=None,
                issue_date=datetime.date(2024, 1, 10), expiry_date=datetime.date(2024, 1, 1),
            )

    def test_pending_document_cannot_carry_verified_fields(self):
        document = Document(profile=self.profile, document_type=self.doc_type, file=_make_image(),
                             verified_by=self.user, verified_at=timezone.now())
        with self.assertRaises(ValidationError):
            document.full_clean()

    def test_verified_document_without_verified_at_is_rejected(self):
        document = Document(profile=self.profile, document_type=self.doc_type, file=_make_image(),
                             verification_status=Document.VerificationStatus.VERIFIED)
        with self.assertRaises(ValidationError):
            document.full_clean()

    def test_delete_removes_the_document(self):
        document = services.create_document(
            profile=self.profile, document_type=self.doc_type, file=_make_image(),
            actor=self.user, request=None,
        )
        document.delete()
        self.assertFalse(Document.objects.filter(pk=document.pk).exists())

    def test_queryset_bulk_delete_removes_documents(self):
        services.create_document(profile=self.profile, document_type=self.doc_type, file=_make_image(),
                                  actor=self.user, request=None)
        Document.objects.all().delete()
        self.assertFalse(Document.objects.exists())

    def test_verify_document(self):
        document = services.create_document(profile=self.profile, document_type=self.doc_type, file=_make_image(),
                                              actor=self.user, request=None)
        verified = services.verify_document(document=document, actor=self.checker, request=None, note="looks good")
        self.assertEqual(verified.verification_status, Document.VerificationStatus.VERIFIED)
        self.assertEqual(verified.verified_by, self.checker)
        self.assertIsNotNone(verified.verified_at)

    def test_reject_document(self):
        document = services.create_document(profile=self.profile, document_type=self.doc_type, file=_make_image(),
                                              actor=self.user, request=None)
        rejected = services.reject_document(document=document, actor=self.checker, request=None, note="blurry")
        self.assertEqual(rejected.verification_status, Document.VerificationStatus.REJECTED)

    def test_archive_and_restore(self):
        document = services.create_document(profile=self.profile, document_type=self.doc_type, file=_make_image(),
                                              actor=self.user, request=None)
        archived = services.archive_document(document=document, actor=self.user, request=None)
        self.assertFalse(archived.is_active)
        restored = services.restore_document(document=archived, actor=self.user, request=None)
        self.assertTrue(restored.is_active)

    def test_cannot_replace_file_after_review(self):
        document = services.create_document(profile=self.profile, document_type=self.doc_type, file=_make_image(),
                                              actor=self.user, request=None)
        services.verify_document(document=document, actor=self.checker, request=None)
        with self.assertRaises(ValueError):
            services.update_document(document=document, actor=self.user, request=None, file=_make_image(name="new.png"))


class DocumentFileValidationTests(TemporaryMediaTestCase):
    def setUp(self):
        super().setUp()
        self.user = User.objects.create_user(username="doc_file_user", password="pass12345")
        self.profile = self.user.profile
        grant(self.user, DOCUMENT_CODES)
        self.doc_type = DocumentType.objects.create(code="doc-file-test", name_en="Test Doc")

    def _create(self, file):
        return services.create_document(profile=self.profile, document_type=self.doc_type, file=file,
                                          actor=self.user, request=None)

    def test_valid_png_is_accepted(self):
        document = self._create(_make_image(name="id.png", fmt="PNG"))
        self.assertTrue(document.file.name.endswith(".png"))

    def test_valid_jpeg_is_accepted(self):
        document = self._create(_make_image(name="id.jpg", fmt="JPEG", content_type="image/jpeg"))
        self.assertTrue(document.file.name.endswith(".jpg"))

    def test_valid_pdf_is_accepted(self):
        document = self._create(_make_pdf())
        self.assertTrue(document.file.name.endswith(".pdf"))

    def test_renamed_bmp_as_png_is_rejected(self):
        buffer = io.BytesIO()
        Image.new("RGB", (5, 5), color="blue").save(buffer, format="BMP")
        buffer.seek(0)
        bmp_as_png = SimpleUploadedFile("fake.png", buffer.read(), content_type="image/png")
        with self.assertRaises(ValidationError):
            self._create(bmp_as_png)

    def test_fake_pdf_without_magic_header_is_rejected(self):
        fake_pdf = SimpleUploadedFile("fake.pdf", b"this is not a real pdf", content_type="application/pdf")
        with self.assertRaises(ValidationError):
            self._create(fake_pdf)

    def test_oversized_file_is_rejected(self):
        oversized = SimpleUploadedFile("big.pdf", b"%PDF-" + b"\x00" * (21 * 1024 * 1024), content_type="application/pdf")
        with self.assertRaises(ValidationError):
            self._create(oversized)

    def test_disallowed_extension_is_rejected(self):
        exe = SimpleUploadedFile("virus.exe", b"MZ fake binary", content_type="application/octet-stream")
        with self.assertRaises(ValidationError):
            self._create(exe)
