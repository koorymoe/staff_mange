import io

from django.core.exceptions import ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import SimpleTestCase
from PIL import Image

from apps.document.models import Document
from apps.document.validators import validate_document_file_is_real
from apps.notifications.models import NotificationAttachment


def _image(fmt):
    buffer = io.BytesIO()
    Image.new("RGB", (4, 4), "white").save(buffer, format=fmt)
    return buffer.getvalue()


SAMPLES = {
    "letter.pdf": (b"%PDF-1.4\n%%EOF", None),
    "scan.png": (_image("PNG"), None),
    "scan.jpg": (_image("JPEG"), None),
    "scan.JPEG": (_image("JPEG"), None),
    "fake.pdf": (b"plain text", "Upload a valid PDF file. The file you uploaded was not a real PDF."),
    "fake.png": (b"%PDF-1.4", "Upload a valid image. The file you uploaded was not a valid image."),
    "anim.png": (_image("GIF"), "Unsupported image format: GIF. Allowed: JPEG, PNG."),
    "run.exe": (b"MZ", "Unsupported file type. Only JPG, PNG, and PDF are allowed."),
    "noext": (b"%PDF-1.4", "Unsupported file type. Only JPG, PNG, and PDF are allowed."),
}


def outcome(validator, name, content):
    upload = SimpleUploadedFile(name, content)
    try:
        validator(upload)
    except ValidationError as error:
        return error.messages[0], upload.tell()
    return None, upload.tell()


# --- التوافق قبل النقل وبعده ---
class ValidatorCompatibilityTests(SimpleTestCase):
    def test_document_validator_keeps_its_exact_outcomes(self):
        for name, (content, expected) in SAMPLES.items():
            with self.subTest(name=name):
                self.assertEqual(outcome(validate_document_file_is_real, name, content), (expected, 0))

    def test_models_and_migrations_still_reference_the_document_path(self):
        self.assertEqual(validate_document_file_is_real.__module__, "apps.document.validators")
        for model in (Document, NotificationAttachment):
            with self.subTest(model=model.__name__):
                self.assertIn(validate_document_file_is_real, model._meta.get_field("file").validators)
