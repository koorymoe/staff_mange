from django.conf import settings
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel


class PhoneNumber(TimeStampedModel):
    user = models.ForeignKey(
        settings.AUTH_USER_MODEL,
        on_delete=models.PROTECT,
        related_name="phone_numbers",
        verbose_name="الحساب",
    )
    country = models.ForeignKey(
        "accounts.PhoneCountry", on_delete=models.PROTECT, related_name="phone_numbers", verbose_name="الدولة"
    )
    operator = models.ForeignKey(
        "accounts.PhoneOperator",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="phone_numbers",
        verbose_name="الشركة",
    )
    number = models.CharField("الرقم كما أُدخل", max_length=32)
    normalized_number = models.CharField("الرقم الدولي", max_length=16)
    is_verified = models.BooleanField("موثّق", default=False)
    verified_at = models.DateTimeField("تاريخ التوثيق", null=True, blank=True)
    is_primary = models.BooleanField("أساسي", default=False)
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "رقم هاتف"
        verbose_name_plural = "أرقام الهواتف"
        ordering = ["-is_primary", "created_at"]
        indexes = [models.Index(fields=["normalized_number"], name="phone_normalized_idx")]
        constraints = [
            models.UniqueConstraint(
                fields=["normalized_number"], condition=Q(is_active=True), name="unique_active_phone_number"
            ),
            models.UniqueConstraint(fields=["user"], condition=Q(is_primary=True), name="single_primary_phone"),
            models.CheckConstraint(
                condition=Q(is_verified=False) | Q(verified_at__isnull=False), name="verified_phone_has_timestamp"
            ),
            models.CheckConstraint(condition=Q(is_primary=False) | Q(is_active=True), name="primary_phone_is_active"),
        ]

    def __str__(self):
        return self.normalized_number
