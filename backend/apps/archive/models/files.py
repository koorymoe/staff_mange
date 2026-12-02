import uuid
from pathlib import Path

from django.conf import settings
from django.db import models
from django.db.models import Q
from django.utils import timezone

from core.models import TimeStampedModel

from ..storage import private_storage
from .letter import ArchiveLetter

CURRENT_FIELDS = {"is_current", "updated_at", "text", "text_source", "purged_at", "file"}


def attachment_upload_to(instance, filename):
    return f"{timezone.now():%Y/%m}/{uuid.uuid4().hex}{Path(filename).suffix.lower()}"


class FileImmutable(ValueError):
    pass


SINGLETON = "default"


class AttachmentPolicy(TimeStampedModel):
    key = models.CharField(max_length=16, default=SINGLETON, unique=True, editable=False)
    max_file_bytes = models.PositiveBigIntegerField("أقصى حجم للملف (بايت)")
    max_pages = models.PositiveIntegerField("أقصى عدد صفحات PDF", help_text="الصورة تُحسب صفحة واحدة.")
    accept_images = models.BooleanField("قبول الصور (JPG/PNG)", default=True)

    class Meta:
        verbose_name = "سياسة المرفقات"
        verbose_name_plural = "سياسة المرفقات"
        constraints = [
            models.CheckConstraint(condition=Q(key=SINGLETON), name="archive_attachment_policy_single_row"),
            models.CheckConstraint(condition=Q(max_file_bytes__gte=1), name="archive_attachment_policy_bytes_positive"),
            models.CheckConstraint(condition=Q(max_pages__gte=1), name="archive_attachment_policy_pages_positive"),
        ]

    def __str__(self):
        return "سياسة المرفقات"


class ArchiveFileQuerySet(models.QuerySet):
    def update(self, **kwargs):
        raise FileImmutable("مرفقات الأرشيف لا تُعدَّل جماعياً؛ يمر التغيير عبر خدمات الأرشيف.")

    def bulk_update(self, objs, fields, batch_size=None):
        raise FileImmutable("مرفقات الأرشيف لا تُعدَّل جماعياً؛ يمر التغيير عبر خدمات الأرشيف.")

    def delete(self):
        raise FileImmutable("مرفقات الأرشيف لا تُحذف؛ تُستبدل بنسخة تصحيحية.")


class ArchiveFile(TimeStampedModel):

    class Source(models.TextChoices):
        UPLOAD = "UPLOAD", "رفع ملف"
        SCAN = "SCAN", "مسح ضوئي"

    class Kind(models.TextChoices):
        PDF = "application/pdf", "PDF"
        JPEG = "image/jpeg", "JPEG"
        PNG = "image/png", "PNG"

    letter = models.ForeignKey(ArchiveLetter, on_delete=models.PROTECT, related_name="files", verbose_name="الكتاب")
    file = models.FileField("الملف", upload_to=attachment_upload_to, storage=private_storage, max_length=255)
    original_name = models.CharField("الاسم الأصلي", max_length=255)
    size = models.PositiveBigIntegerField("الحجم (بايت)")
    content_type = models.CharField("النوع المتحقَّق منه", max_length=32, choices=Kind.choices)
    page_count = models.PositiveIntegerField("عدد الصفحات")
    sha256 = models.CharField("بصمة المحتوى", max_length=64)
    source = models.CharField("المصدر", max_length=8, choices=Source.choices, default=Source.UPLOAD)
    source_details = models.JSONField("تفاصيل المصدر", default=dict, blank=True,
                                      help_text="لقطة ثابتة عن مصدر الإدخال، مثل محطة المسح، لا تتغير لاحقاً.")
    upload_id = models.UUIDField("معرّف الرفع", unique=True)
    uploaded_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+",
                                    verbose_name="رفعه")
    supersedes = models.OneToOneField("self", on_delete=models.PROTECT, null=True, blank=True,
                                      related_name="superseded_by", verbose_name="يحل محل")
    replace_reason = models.TextField("سبب الاستبدال", blank=True)
    is_current = models.BooleanField("النسخة الحالية", default=True)
    text = models.TextField("النص المستخرج", blank=True, help_text="نص طبقة PDF، أو ناتج OCR إن كان مفعّلاً.")
    text_source = models.CharField("مصدر النص", max_length=8, blank=True,
                                   choices=[("PDF", "طبقة النص في PDF"), ("OCR", "تعرّف ضوئي"), ("WAIT", "بانتظار OCR"), ("NONE", "لا نص")])
    purged_at = models.DateTimeField("حُذف محتواه في", null=True, blank=True,
                                     help_text="إتلاف نظامي: يبقى السجل والبصمة، ويُحذف الملف من التخزين.")
    referral = models.ForeignKey("archive.ArchiveReferral", on_delete=models.PROTECT, null=True, blank=True,
                                 related_name="files", verbose_name="مرفق إجابة الإحالة")

    objects = ArchiveFileQuerySet.as_manager()

    class Meta:
        verbose_name = "مرفق كتاب"
        verbose_name_plural = "مرفقات الكتب"
        ordering = ["created_at", "pk"]
        indexes = [models.Index(fields=["letter", "is_current"], name="archive_file_current_idx")]
        constraints = [
            models.UniqueConstraint(fields=["letter", "sha256"], condition=Q(is_current=True),
                                    name="archive_file_unique_current_content"),
            models.CheckConstraint(condition=Q(supersedes__isnull=True) | ~Q(replace_reason=""),
                                   name="archive_file_replacement_has_reason"),
            models.CheckConstraint(condition=~Q(supersedes=models.F("id")), name="archive_file_not_self"),
            models.CheckConstraint(condition=Q(page_count__gte=1) & Q(size__gte=1),
                                   name="archive_file_has_content"),
            models.CheckConstraint(condition=Q(sha256__regex=r"^[0-9a-f]{64}$"), name="archive_file_sha256_hex"),
        ]

    def __str__(self):
        return self.original_name

    def save(self, *args, **kwargs):
        fields = kwargs.get("update_fields")
        if self.pk is not None and (not fields or set(fields) - CURRENT_FIELDS):
            raise FileImmutable("المرفق المحفوظ لا يُعدَّل؛ يُستبدل بنسخة تصحيحية.")
        super().save(*args, **kwargs)

    def delete(self, *args, **kwargs):
        raise FileImmutable("مرفقات الأرشيف لا تُحذف؛ تُستبدل بنسخة تصحيحية.")
