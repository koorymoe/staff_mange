import uuid
from pathlib import Path

from django.conf import settings
from django.core.exceptions import ValidationError
from django.core.validators import FileExtensionValidator
from django.db import models
from django.db.models import Q
from django.utils import timezone

from apps.document.validators import validate_document_file_is_real
from core.models import TimeStampedModel

ATTACHMENT_EXTENSIONS = ["pdf", "jpg", "jpeg", "png"]
MAX_ATTACHMENT_BYTES = 10 * 1024 * 1024
MAX_ATTACHMENTS = 5


def attachment_upload_to(instance, filename):
    return f"notifications/{uuid.uuid4().hex}{Path(filename).suffix.lower()}"


def validate_attachment_size(file):
    if file.size > MAX_ATTACHMENT_BYTES:
        raise ValidationError("حجم المرفق يجب ألا يتجاوز 10 ميغابايت.")


class Notification(TimeStampedModel):

    class Priority(models.TextChoices):
        NORMAL = "NORMAL", "عادي"
        IMPORTANT = "IMPORTANT", "مهم"
        URGENT = "URGENT", "عاجل"

    class Category(models.TextChoices):
        ANNOUNCEMENT = "ANNOUNCEMENT", "تبليغ"
        CIRCULAR = "CIRCULAR", "تعميم إداري"
        MEETING = "MEETING", "اجتماع"
        REMINDER = "REMINDER", "تذكير"
        SYSTEM = "SYSTEM", "إشعار نظام"

    class Status(models.TextChoices):
        SCHEDULED = "SCHEDULED", "مجدول"
        PUBLISHED = "PUBLISHED", "منشور"
        EXPIRED = "EXPIRED", "منتهٍ"
        WITHDRAWN = "WITHDRAWN", "مسحوب"

    title = models.CharField("العنوان", max_length=200)
    body = models.TextField("النص")
    priority = models.CharField("الأولوية", max_length=16, choices=Priority.choices, default=Priority.NORMAL)
    category = models.CharField("النوع", max_length=16, choices=Category.choices, default=Category.ANNOUNCEMENT)
    sender = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="sent_notifications",
                               verbose_name="المرسل")
    sender_title = models.CharField("صفة المرسل", max_length=255, blank=True)
    requires_acknowledgement = models.BooleanField("يتطلب إقراراً بالاستلام", default=False)
    send_email = models.BooleanField("إرسال بالبريد الإلكتروني", default=False)
    publish_at = models.DateTimeField("وقت النشر", default=timezone.now)
    expires_at = models.DateTimeField("ينتهي في", null=True, blank=True)
    withdrawn_at = models.DateTimeField("سُحب في", null=True, blank=True)
    withdrawn_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                     related_name="withdrawn_notifications", verbose_name="سحبه")
    # إشعار النظام: يرسله الكود عند حدث (تكليف، تأخر…) لأشخاص محددين، دون صلاحية «إرسال التبليغات» ودون بريد.
    # المرسل فيه هو صاحب الحدث (للعرض فقط)، ولا يظهر في «المرسَلة» لأحد. event_key يمنع تكرار الحدث نفسه.
    is_system = models.BooleanField("إشعار نظام", default=False, editable=False)
    event_key = models.CharField("مفتاح الحدث", max_length=200, blank=True, editable=False)
    # لإشعارات النظام: القسم الذي أرسلها (مثل halls) ورابط الشيء المعني داخل النظام (مثل /halls/bookings/12).
    source = models.CharField("المصدر", max_length=30, blank=True, db_index=True, editable=False)
    link = models.CharField("الرابط", max_length=300, blank=True, editable=False)

    class Meta:
        verbose_name = "تبليغ"
        verbose_name_plural = "التبليغات"
        ordering = ["-publish_at", "-pk"]
        indexes = [models.Index(fields=["publish_at"], name="notificatio_publish_6a1f0c_idx"),
                   models.Index(fields=["sender", "-publish_at"], name="notificatio_sender__b7d2e1_idx")]
        constraints = [
            models.CheckConstraint(condition=Q(expires_at__isnull=True) | Q(expires_at__gt=models.F("publish_at")),
                                   name="notification_expires_after_publish"),
            models.UniqueConstraint(fields=["event_key"], condition=~Q(event_key=""), name="notification_event_once"),
            models.CheckConstraint(condition=Q(is_system=True) | Q(event_key=""), name="notification_event_key_system_only"),
            models.CheckConstraint(condition=Q(withdrawn_at__isnull=True, withdrawn_by__isnull=True)
                                   | Q(withdrawn_at__isnull=False, withdrawn_by__isnull=False),
                                   name="notification_withdrawal_consistent"),
        ]

    def __str__(self):
        return self.title

    @property
    def status(self):
        now = timezone.now()
        if self.withdrawn_at is not None:
            return self.Status.WITHDRAWN
        if self.publish_at > now:
            return self.Status.SCHEDULED
        if self.expires_at is not None and self.expires_at <= now:
            return self.Status.EXPIRED
        return self.Status.PUBLISHED


class NotificationAudience(TimeStampedModel):

    class Kind(models.TextChoices):
        ALL = "ALL", "الجميع"
        UNIT = "UNIT", "وحدة تنظيمية"
        POSITION = "POSITION", "منصب"
        USER_TYPE = "USER_TYPE", "نوع مستخدم"
        USER = "USER", "شخص محدد"

    notification = models.ForeignKey(Notification, on_delete=models.CASCADE, related_name="audiences")
    kind = models.CharField("النوع", max_length=16, choices=Kind.choices)
    unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True,
                             related_name="+")
    include_descendants = models.BooleanField("تشمل الوحدات التابعة", default=True)
    position = models.ForeignKey("organisation.Position", on_delete=models.PROTECT, null=True, blank=True,
                                 related_name="+")
    user_type = models.ForeignKey("accounts.UserType", on_delete=models.PROTECT, null=True, blank=True,
                                  related_name="+")
    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                             related_name="+")

    class Meta:
        verbose_name = "جمهور تبليغ"
        verbose_name_plural = "جمهور التبليغات"
        constraints = [
            models.CheckConstraint(
                condition=(
                    Q(kind="ALL", unit__isnull=True, position__isnull=True, user_type__isnull=True, user__isnull=True)
                    | Q(kind="UNIT", unit__isnull=False, position__isnull=True, user_type__isnull=True, user__isnull=True)
                    | Q(kind="POSITION", unit__isnull=True, position__isnull=False, user_type__isnull=True, user__isnull=True)
                    | Q(kind="USER_TYPE", unit__isnull=True, position__isnull=True, user_type__isnull=False, user__isnull=True)
                    | Q(kind="USER", unit__isnull=True, position__isnull=True, user_type__isnull=True, user__isnull=False)
                ),
                name="notification_audience_matches_kind",
            ),
        ]

    def __str__(self):
        return f"{self.notification} → {self.get_kind_display()}"


class NotificationDelivery(TimeStampedModel):

    class Email(models.TextChoices):
        NONE = "NONE", "بدون بريد"
        PENDING = "PENDING", "بالانتظار"
        SENT = "SENT", "أُرسل"
        FAILED = "FAILED", "فشل"
        NOT_AVAILABLE = "NOT_AVAILABLE", "لا يوجد بريد"

    notification = models.ForeignKey(Notification, on_delete=models.CASCADE, related_name="deliveries")
    recipient = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.CASCADE,
                                  related_name="notification_deliveries")
    read_at = models.DateTimeField("قُرئ في", null=True, blank=True)
    acknowledged_at = models.DateTimeField("أُقرّ في", null=True, blank=True)
    email = models.EmailField("البريد وقت الإرسال", blank=True)
    email_status = models.CharField("حالة البريد", max_length=16, choices=Email.choices, default=Email.NONE)
    email_sent_at = models.DateTimeField(null=True, blank=True)
    email_attempts = models.PositiveSmallIntegerField(default=0)
    email_error = models.CharField(max_length=255, blank=True)

    class Meta:
        verbose_name = "استلام تبليغ"
        verbose_name_plural = "استلام التبليغات"
        constraints = [models.UniqueConstraint(fields=["notification", "recipient"], name="unique_notification_recipient")]
        indexes = [
            models.Index(fields=["recipient", "read_at"], name="notificatio_recipie_4c9e2a_idx"),
            models.Index(fields=["email_status"], name="notificatio_email_s_8f3b5d_idx"),
        ]

    def __str__(self):
        return f"{self.notification} → {self.recipient}"


class NotificationAttachment(TimeStampedModel):
    notification = models.ForeignKey(Notification, on_delete=models.CASCADE, related_name="attachments")
    file = models.FileField(upload_to=attachment_upload_to, validators=[
        FileExtensionValidator(allowed_extensions=ATTACHMENT_EXTENSIONS),
        validate_attachment_size,
        validate_document_file_is_real,
    ])
    name = models.CharField("اسم الملف", max_length=255)
    size = models.PositiveIntegerField("الحجم")

    class Meta:
        verbose_name = "مرفق تبليغ"
        verbose_name_plural = "مرفقات التبليغات"
        ordering = ["pk"]

    def __str__(self):
        return self.name

    @property
    def is_image(self):
        return Path(self.file.name).suffix.lower() in {".jpg", ".jpeg", ".png"}
