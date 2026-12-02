import io
import re

from django.core.exceptions import ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import SimpleTestCase
from PIL import Image

from apps.document.models import Document
from apps.document.validators import (
    MAX_DOCUMENT_SIZE_BYTES,
    document_file_upload_to,
    validate_document_file_is_real,
)

from .helpers import PDF_BYTES, image_file, pdf_file


def file_errors(upload):
    try:
        Document._meta.get_field("file").run_validators(upload)
    except ValidationError as error:
        return error.messages
    return []


def message_of(upload):
    try:
        validate_document_file_is_real(upload)
    except ValidationError as error:
        return error.messages[0]
    return None


INVALID_PDF = "Upload a valid PDF file. The file you uploaded was not a real PDF."
INVALID_IMAGE = "Upload a valid image. The file you uploaded was not a valid image."
UNSUPPORTED_TYPE = "Unsupported file type. Only JPG, PNG, and PDF are allowed."


class RealContentTests(SimpleTestCase):
    def test_real_pdf_png_and_jpeg_are_accepted(self):
        for upload in (pdf_file(), image_file("scan.png", "PNG"), image_file("scan.jpg", "JPEG"), image_file("scan.JPEG", "JPEG")):
            with self.subTest(name=upload.name):
                self.assertEqual(file_errors(upload), [])

    def test_a_pdf_name_without_pdf_content_is_rejected(self):
        self.assertEqual(message_of(SimpleUploadedFile("fake.pdf", b"just some text")), INVALID_PDF)

    def test_an_image_name_without_image_content_is_rejected(self):
        self.assertEqual(message_of(SimpleUploadedFile("fake.png", b"%PDF-1.4 not an image")), INVALID_IMAGE)

    def test_a_truncated_image_is_rejected(self):
        broken = image_file().read()[:20]
        self.assertEqual(message_of(SimpleUploadedFile("broken.png", broken)), INVALID_IMAGE)

    def test_a_real_image_in_another_format_is_rejected(self):
        buffer = io.BytesIO()
        Image.new("RGB", (8, 8)).save(buffer, format="GIF")
        self.assertEqual(message_of(SimpleUploadedFile("animated.png", buffer.getvalue())), "Unsupported image format: GIF. Allowed: JPEG, PNG.")

    def test_a_png_named_jpg_is_still_accepted(self):
        self.assertIsNone(message_of(image_file("scan.jpg", "PNG")))

    def test_other_extensions_are_refused_whatever_the_content(self):
        for name in ("notes.txt", "program.exe", "scan.gif", "archive.pdf.zip", "noextension"):
            with self.subTest(name=name):
                self.assertTrue(file_errors(SimpleUploadedFile(name, PDF_BYTES)))
                self.assertEqual(message_of(SimpleUploadedFile(name, PDF_BYTES)), UNSUPPORTED_TYPE)

    def test_reading_leaves_the_file_at_its_start(self):
        upload = pdf_file()
        validate_document_file_is_real(upload)
        self.assertEqual(upload.tell(), 0)


def pdf_of_size(size):
    return SimpleUploadedFile("scan.pdf", PDF_BYTES + b"0" * (size - len(PDF_BYTES)), content_type="application/pdf")


class SizeTests(SimpleTestCase):
    def test_the_limit_is_twenty_megabytes(self):
        self.assertEqual(MAX_DOCUMENT_SIZE_BYTES, 20_971_520)

    def test_a_file_under_the_limit_is_accepted(self):
        self.assertEqual(file_errors(pdf_of_size(15 * 1024 * 1024)), [])

    def test_a_file_of_exactly_twenty_megabytes_is_accepted(self):
        self.assertEqual(file_errors(pdf_of_size(MAX_DOCUMENT_SIZE_BYTES)), [])

    def test_one_byte_over_twenty_megabytes_is_refused(self):
        self.assertEqual(file_errors(pdf_of_size(MAX_DOCUMENT_SIZE_BYTES + 1)), ["File must be at most 20MB."])

    def test_an_empty_file_is_still_refused(self):
        self.assertTrue(file_errors(SimpleUploadedFile("empty.pdf", b"", content_type="application/pdf")))


class UploadNameTests(SimpleTestCase):
    def test_the_stored_name_is_random_and_keeps_only_the_extension(self):
        names = {document_file_upload_to(None, "../../etc/My Passport.PDF") for _ in range(3)}
        self.assertEqual(len(names), 3)
        for name in names:
            self.assertRegex(name, r"^documents/[0-9a-f]{32}\.pdf$")
            self.assertNotIn("Passport", name)
            self.assertIsNone(re.search(r"\.\.", name))
