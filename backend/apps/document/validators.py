import uuid
from pathlib import Path

from django.core.exceptions import ValidationError

from core.files import validate_real_file

ALLOWED_DOCUMENT_EXTENSIONS = ["jpg", "jpeg", "png", "pdf"]
MAX_DOCUMENT_SIZE_BYTES = 20 * 1024 * 1024


def document_file_upload_to(instance, filename):
    ext = Path(filename).suffix.lower()
    return f"documents/{uuid.uuid4().hex}{ext}"


def validate_document_file_size(file):
    if file.size > MAX_DOCUMENT_SIZE_BYTES:
        raise ValidationError(f"File must be at most {MAX_DOCUMENT_SIZE_BYTES // (1024 * 1024)}MB.")


def validate_document_file_is_real(file):
    validate_real_file(file)
