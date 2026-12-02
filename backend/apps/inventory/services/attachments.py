from pathlib import Path

from django.core.exceptions import ValidationError
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from core.files import validate_real_file

from .. import codes
from ..models.attachment import AttachmentSource, StockDocumentAttachment
from ..models.choices import DocumentState

MAX_SIZE = 10 * 1024 * 1024
CONTENT_TYPES = {"pdf": "application/pdf", "jpg": "image/jpeg", "jpeg": "image/jpeg", "png": "image/png"}


def add_attachment(*, document, file, actor, note="", request=None, scan=None):
    """Keep a scanned copy with a draft or approved document. Only PDF, JPG and PNG, up to 10 MB.
    scan: تفاصيل المسح من معالج السكنر (نفسه في الأرشيف)؛ تُنظَّف بدالة الأرشيف، والملف حينها PDF فقط."""
    engine.require(actor, codes.CREATE_DOCUMENT, document.warehouse, request=request)
    if document.state == DocumentState.CANCELLED:
        raise ValidationError("لا يمكن إرفاق ملف بمستند ملغى.")
    if file.size > MAX_SIZE:
        raise ValidationError("حجم الملف أكبر من الحد المسموح (10 ميغابايت).")
    try:
        validate_real_file(file)
    except ValidationError:
        raise ValidationError("الملف غير صالح. يُقبل ملف PDF أو صورة JPG أو PNG فقط.")
    extension = Path(file.name).suffix.lower().lstrip(".")
    details = {}
    if scan is not None:
        from .scan import clean_details

        try:
            details = clean_details(scan)
        except ValidationError:
            raise ValidationError("تفاصيل المسح غير صالحة.")
        if extension != "pdf":
            raise ValidationError("المسح بالسكنر يُرفق ملف PDF فقط.")
    with transaction.atomic():
        attachment = StockDocumentAttachment.objects.create(
            document=document,
            file=file,
            original_name=Path(file.name).name[:255],
            content_type=CONTENT_TYPES[extension],
            size=file.size,
            note=note[:255],
            source=AttachmentSource.SCAN if scan is not None else AttachmentSource.UPLOAD,
            source_details=details,
            uploaded_by=actor,
        )
        record_event(AuditLog.Action.CREATE, actor=actor, target=attachment, request=request)
    return attachment


def delete_attachment(*, attachment, actor, request=None):
    """Only while the document is a draft: once approved, its scans stay with it, like the paper archive."""
    document = attachment.document
    engine.require(actor, codes.CREATE_DOCUMENT, document.warehouse, request=request)
    if document.state != DocumentState.DRAFT:
        raise ValidationError("لا يُحذف مرفق مستند معتمد أو ملغى.")
    with transaction.atomic():
        record_event(AuditLog.Action.DELETE, actor=actor, target=attachment, request=request)
        stored = attachment.file
        attachment.delete()
        transaction.on_commit(lambda: stored.delete(save=False))
