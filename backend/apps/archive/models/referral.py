from django.conf import settings
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel

from .letter import ArchiveLetter


class Tracking(models.TextChoices):
    """مسار المعاملة للكتاب الوارد، من وروده إلى إغلاقه. يُحسب من الإحالات عدا الإغلاق فهو قرار صريح."""
    NEW = "NEW", "جديد"
    REFERRED = "REFERRED", "محال"
    IN_PROGRESS = "IN_PROGRESS", "قيد التنفيذ"
    ANSWERED = "ANSWERED", "تمت الإجابة"
    CLOSED = "CLOSED", "مغلق"


class ArchiveReferral(TimeStampedModel):
    """إحالة كتاب إلى شخص أو إلى وحدة (يستلمها رئيسها الحالي). الإحالة من مستلم إحالة سابقة تحمل parent."""

    class Status(models.TextChoices):
        PENDING = "PENDING", "بانتظار الاستلام"
        ACKNOWLEDGED = "ACKNOWLEDGED", "مستلمة"
        FORWARDED = "FORWARDED", "أُحيلت إلى غيره"
        ANSWERED = "ANSWERED", "أُجيبت"
        WITHDRAWN = "WITHDRAWN", "سُحبت"

    OPEN = ("PENDING", "ACKNOWLEDGED")

    letter = models.ForeignKey(ArchiveLetter, on_delete=models.PROTECT, related_name="referrals", verbose_name="الكتاب")
    parent = models.ForeignKey("self", on_delete=models.PROTECT, null=True, blank=True, related_name="children",
                               verbose_name="الإحالة السابقة")
    from_user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+",
                                  verbose_name="المُحيل")
    to_user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                related_name="+", verbose_name="المُحال إليه")
    to_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True,
                                related_name="+", verbose_name="الوحدة المُحال إليها")
    instruction = models.TextField("التوجيه")
    due_date = models.DateField("موعد الإنجاز", null=True, blank=True)
    status = models.CharField("الحالة", max_length=16, choices=Status.choices, default=Status.PENDING)
    acknowledged_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                        related_name="+", verbose_name="استلمها")
    acknowledged_at = models.DateTimeField("وقت الاستلام", null=True, blank=True)
    answer = models.TextField("الإجابة", blank=True)
    answered_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                    related_name="+", verbose_name="أجابها")
    answered_at = models.DateTimeField("وقت الإجابة", null=True, blank=True)
    closed_at = models.DateTimeField("انتهت في", null=True, blank=True)
    escalated_at = models.DateTimeField("رُفعت في", null=True, blank=True)
    escalated_to = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                     related_name="+", verbose_name="رُفعت إلى")

    class Meta:
        verbose_name = "إحالة كتاب"
        verbose_name_plural = "إحالات الكتب"
        ordering = ["created_at", "pk"]
        indexes = [
            models.Index(fields=["to_user", "status"], name="archive_referral_user_idx"),
            models.Index(fields=["to_unit", "status"], name="archive_referral_unit_idx"),
            models.Index(fields=["letter", "status"], name="archive_referral_letter_idx"),
        ]
        constraints = [
            models.CheckConstraint(
                condition=(Q(to_user__isnull=False) & Q(to_unit__isnull=True))
                | (Q(to_user__isnull=True) & Q(to_unit__isnull=False)),
                name="archive_referral_one_recipient",
            ),
            models.CheckConstraint(condition=~Q(instruction=""), name="archive_referral_has_instruction"),
            models.CheckConstraint(
                condition=~Q(status="ANSWERED") | (~Q(answer="") & Q(answered_at__isnull=False, answered_by__isnull=False)),
                name="archive_referral_answer_complete",
            ),
            models.CheckConstraint(
                condition=Q(status__in=["PENDING", "ACKNOWLEDGED"], closed_at__isnull=True)
                | (~Q(status__in=["PENDING", "ACKNOWLEDGED"]) & Q(closed_at__isnull=False)),
                name="archive_referral_closed_matches_status",
            ),
        ]

    def __str__(self):
        return f"{self.letter} → {self.to_user or self.to_unit}"


SINGLE = "default"


class TrackingSettings(TimeStampedModel):
    """إعدادات المواعيد والتنبيه والتصعيد (صف واحد). التصعيد التلقائي معطّل حتى يفعّله المسؤول."""

    key = models.CharField(max_length=16, default=SINGLE, unique=True, editable=False)
    default_days = models.PositiveIntegerField("مدة المعاملة الافتراضية (يوم)", null=True, blank=True)
    ministry_days = models.PositiveIntegerField("مدة كتب الوزارات (يوم)", null=True, blank=True)
    urgent_days = models.PositiveIntegerField("مدة الكتب العاجلة (يوم)", null=True, blank=True)
    remind_days_before = models.PositiveIntegerField("التذكير قبل الموعد (يوم)", default=2)
    notify_on_due_day = models.BooleanField("تنبيه يوم الاستحقاق", default=True)
    notify_referrer_when_late = models.BooleanField("إعلام المُحيل عند التأخير", default=True)
    escalation_enabled = models.BooleanField("التصعيد التلقائي", default=False)
    escalate_after_days = models.PositiveIntegerField("التصعيد بعد تأخير (يوم)", default=2)

    class Meta:
        verbose_name = "إعدادات التتبّع"
        verbose_name_plural = "إعدادات التتبّع"
        constraints = [models.CheckConstraint(condition=Q(key="default"), name="archive_tracking_settings_single")]

    @classmethod
    def current(cls):
        return cls.objects.get_or_create(key=SINGLE)[0]
