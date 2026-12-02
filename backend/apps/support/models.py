from django.conf import settings
from django.db import models

from core.models import TimeStampedModel

from .storage import private_storage


class SupportTicket(TimeStampedModel):
    """بلاغ من موظف عن استخدام النظام: مشكلة أو اقتراح أو استفسار أو تقرير تجربة. صاحبه من الملف الشخصي."""

    class Kind(models.TextChoices):
        PROBLEM = "PROBLEM", "مشكلة"
        SUGGESTION = "SUGGESTION", "اقتراح"
        QUESTION = "QUESTION", "استفسار"
        REPORT = "REPORT", "تقرير تجربة"

    class Section(models.TextChoices):
        LOGIN = "LOGIN", "الدخول والحساب"
        PROFILE = "PROFILE", "الملف الشخصي"
        LEAVES = "LEAVES", "الإجازات"
        HR = "HR", "الموارد البشرية"
        ARCHIVE = "ARCHIVE", "الأرشيف والصادرة والواردة"
        INVENTORY = "INVENTORY", "المخزن والمشتريات"
        HALLS = "HALLS", "حجز القاعات"
        TASKS = "TASKS", "المهام والطلبات"
        NOTICES = "NOTICES", "التبليغات والإشعارات"
        OTHER = "OTHER", "أخرى"

    class Priority(models.TextChoices):
        URGENT = "URGENT", "عاجل"
        IMPORTANT = "IMPORTANT", "مهم"
        NORMAL = "NORMAL", "عادي"

    class Status(models.TextChoices):
        NEW = "NEW", "جديد"
        IN_PROGRESS = "IN_PROGRESS", "قيد المعالجة"
        RESOLVED = "RESOLVED", "تمت المعالجة"
        CLOSED = "CLOSED", "مغلق"

    requester = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="support_tickets",
                                  verbose_name="مقدّم البلاغ")
    kind = models.CharField("النوع", max_length=12, choices=Kind.choices)
    section = models.CharField("الجزء من النظام", max_length=12, choices=Section.choices)
    priority = models.CharField("الأولوية", max_length=10, choices=Priority.choices, default=Priority.NORMAL)
    title = models.CharField("العنوان", max_length=200)
    body = models.TextField("التفاصيل")
    page = models.CharField("الصفحة", max_length=300, blank=True)  # رابط الصفحة التي ظهرت فيها المشكلة
    status = models.CharField("الحالة", max_length=12, choices=Status.choices, default=Status.NEW, db_index=True)

    class Meta:
        ordering = ["created_at", "pk"]  # الأسبق أولاً
        verbose_name = "بلاغ دعم تقني"
        verbose_name_plural = "بلاغات الدعم التقني"

    def __str__(self):
        return f"#{self.pk} {self.title}"


class SupportReply(TimeStampedModel):
    """رد على البلاغ: من فريق الدعم أو من صاحب البلاغ. تغيير الحالة يُسجَّل معه."""

    ticket = models.ForeignKey(SupportTicket, on_delete=models.CASCADE, related_name="replies", verbose_name="البلاغ")
    author = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="الكاتب")
    body = models.TextField("الرد", blank=True)
    status_to = models.CharField("غيّر الحالة إلى", max_length=12, choices=SupportTicket.Status.choices, blank=True)

    class Meta:
        ordering = ["created_at", "pk"]
        verbose_name = "رد على بلاغ"
        verbose_name_plural = "الردود على البلاغات"


class SupportAttachment(TimeStampedModel):
    """صورة شاشة مرفقة بالبلاغ (خاصة: تُعرض لمن يرى البلاغ فقط)."""

    ticket = models.ForeignKey(SupportTicket, on_delete=models.CASCADE, related_name="attachments", verbose_name="البلاغ")
    image = models.ImageField("الصورة", upload_to="tickets/%Y/%m", storage=private_storage)
    content_type = models.CharField("نوع الملف", max_length=50)

    class Meta:
        ordering = ["pk"]
        verbose_name = "صورة بلاغ"
        verbose_name_plural = "صور البلاغات"
