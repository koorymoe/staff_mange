import uuid
from pathlib import Path

from django.conf import settings
from django.db import models

from core.models import TimeStampedModel

from .document import StockDocument


def attachment_path(instance, filename):
    """Stored under a random name so the original file name never reaches the disk path."""
    return f"inventory/attachments/{instance.document_id}/{uuid.uuid4().hex}{Path(filename).suffix.lower()}"


class AttachmentSource(models.TextChoices):
    UPLOAD = "UPLOAD", "رفع ملف"
    SCAN = "SCAN", "مسح بالسكنر"


class StockDocumentAttachment(TimeStampedModel):
    """A scanned copy kept with a stock document, such as the supplier's receipt for a receipt document.
    A purchase receipt creates a receipt document, so its scan is kept here too."""

    document = models.ForeignKey(
        StockDocument, on_delete=models.PROTECT, related_name="attachments", verbose_name="المستند"
    )
    file = models.FileField("الملف", upload_to=attachment_path)
    original_name = models.CharField("اسم الملف", max_length=255)
    content_type = models.CharField("نوع الملف", max_length=100)
    size = models.PositiveIntegerField("الحجم (بايت)")
    note = models.CharField("ملاحظة", max_length=255, blank=True)
    source = models.CharField("المصدر", max_length=10, choices=AttachmentSource.choices, default=AttachmentSource.UPLOAD)
    source_details = models.JSONField(
        "تفاصيل المسح", default=dict, blank=True,
        help_text="لقطة ثابتة عن المسح (الموصل، الدقة، عدد الصفحات…)، بالقيود نفسها في مسح الأرشيف.",
    )
    uploaded_by = models.ForeignKey(
        settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="رفعه"
    )

    class Meta:
        verbose_name = "مرفق مستند"
        verbose_name_plural = "مرفقات المستندات"
        ordering = ["id"]

    def __str__(self):
        return self.original_name
