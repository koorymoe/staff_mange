from django.core.exceptions import ValidationError
from django.db import models

from core.models import TimeStampedModel

from .phone_country import digits_only


class PhonePrefix(TimeStampedModel):
    country = models.ForeignKey(
        "accounts.PhoneCountry", on_delete=models.PROTECT, related_name="prefixes", verbose_name="الدولة"
    )
    operator = models.ForeignKey(
        "accounts.PhoneOperator", on_delete=models.PROTECT, related_name="prefixes", verbose_name="الشركة"
    )
    prefix = models.CharField(
        "البادئة",
        max_length=8,
        validators=[digits_only],
        help_text="بداية الرقم الوطني بدون رمز الدولة وبدون بادئة الاتصال المحلي.",
    )
    is_active = models.BooleanField("فعّالة", default=True)
    notes = models.TextField("ملاحظات", blank=True)

    class Meta:
        verbose_name = "بادئة رقم"
        verbose_name_plural = "بادئات الأرقام"
        ordering = ["country", "prefix"]
        constraints = [
            models.UniqueConstraint(fields=["country", "prefix"], name="unique_prefix_per_country"),
        ]

    def __str__(self):
        return f"{self.prefix} - {self.operator}"

    def clean(self):
        super().clean()
        if self.operator_id and self.country_id and self.operator.country_id != self.country_id:
            raise ValidationError({"operator": "الشركة لا تتبع هذه الدولة."})
