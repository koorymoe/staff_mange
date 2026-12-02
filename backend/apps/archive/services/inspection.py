import hashlib
import logging
from dataclasses import dataclass

from django.core.exceptions import ValidationError

from core.files import extension_of, validate_real_file

from ..models import ArchiveFile

logger = logging.getLogger(__name__)

EMPTY = "الملف فارغ."
NOT_VALID = "الملف ليس PDF أو صورة صالحة."
BROKEN_PDF = "ملف PDF تالف أو غير قابل للقراءة."
ENCRYPTED_PDF = "ملفات PDF المحمية بكلمة مرور غير مقبولة؛ ارفع نسخة غير محمية."
NO_PAGES = "ملف PDF لا يحتوي على صفحات."
IMAGES_OFF = "سياسة المرفقات الحالية لا تقبل الصور؛ ارفع ملف PDF."
IMAGE_KINDS = {"JPEG": ArchiveFile.Kind.JPEG, "PNG": ArchiveFile.Kind.PNG}
CHUNK = 1024 * 1024


@dataclass(frozen=True)
class Inspection:
    kind: str
    page_count: int
    sha256: str
    size: int


def _fail(message):
    raise ValidationError({"file": message})


def _digest(upload):
    digest = hashlib.sha256()
    upload.seek(0)
    for chunk in upload.chunks(CHUNK):
        digest.update(chunk)
    upload.seek(0)
    return digest.hexdigest()


# --- فحص PDF ---

def _pdf_pages(upload):
    from pypdf import PdfReader

    upload.seek(0)
    try:
        reader = PdfReader(upload, strict=False)
        if reader.is_encrypted:
            _fail(ENCRYPTED_PDF)
        count = len(reader.pages)
        for page in reader.pages:
            page.mediabox
    except ValidationError:
        raise
    except Exception as error:
        logger.info("Archive PDF rejected: %s", type(error).__name__)
        _fail(BROKEN_PDF)
    finally:
        upload.seek(0)
    if count < 1:
        _fail(NO_PAGES)
    return count


# --- فحص الصورة ---

def _image_kind(upload):
    from PIL import Image

    upload.seek(0)
    try:
        detected = Image.open(upload).format
    except Exception:
        _fail(NOT_VALID)
    finally:
        upload.seek(0)
    if detected not in IMAGE_KINDS:
        _fail(NOT_VALID)
    return IMAGE_KINDS[detected]


# --- الفحص الكامل ---

def check_size(upload, policy):
    size = getattr(upload, "size", None) or 0
    if size < 1:
        _fail(EMPTY)
    if size > policy.max_file_bytes:
        _fail(f"حجم الملف يتجاوز الحد المعتمد ({policy.max_file_bytes} بايت).")
    return size


def inspect(upload, policy):
    size = check_size(upload, policy)
    try:
        validate_real_file(upload)
    except ValidationError:
        _fail(NOT_VALID)
    if extension_of(upload) == "pdf":
        kind, pages = ArchiveFile.Kind.PDF, _pdf_pages(upload)
    else:
        if not policy.accept_images:
            _fail(IMAGES_OFF)
        kind, pages = _image_kind(upload), 1
    if pages > policy.max_pages:
        _fail(f"عدد الصفحات يتجاوز الحد المعتمد ({policy.max_pages}).")
    return Inspection(kind=kind, page_count=pages, sha256=_digest(upload), size=size)
