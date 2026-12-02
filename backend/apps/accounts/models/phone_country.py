from django.core.validators import RegexValidator
from django.db import models

from core.models import TimeStampedModel

digits_only = RegexValidator(r"^\d+$", "أرقام فقط.")


class PhoneCountry(TimeStampedModel):
    code = models.CharField("رمز الدولة (ISO)", max_length=2, unique=True, validators=[RegexValidator(r"^[A-Z]{2}$")])
    name = models.CharField("الاسم", max_length=100)
    calling_code = models.CharField("رمز الاتصال الدولي", max_length=4, validators=[digits_only])
    trunk_prefix = models.CharField("بادئة الاتصال المحلي", max_length=2, blank=True, validators=[digits_only])
    min_length = models.PositiveSmallIntegerField("أقل طول للرقم الوطني")
    max_length = models.PositiveSmallIntegerField("أكبر طول للرقم الوطني")
    require_known_prefix = models.BooleanField("يشترط بادئة معروفة", default=False)
    is_default = models.BooleanField("الدولة الافتراضية", default=False)
    is_active = models.BooleanField("فعّالة", default=True)

    class Meta:
        verbose_name = "دولة"
        verbose_name_plural = "الدول"
        ordering = ["name"]
        constraints = [
            models.CheckConstraint(
                condition=models.Q(min_length__gte=1, max_length__gte=models.F("min_length")),
                name="phone_country_valid_lengths",
            ),
            models.UniqueConstraint(
                fields=["is_default"], condition=models.Q(is_default=True), name="single_default_phone_country"
            ),
        ]

    def __str__(self):
        return f"{self.name} (+{self.calling_code})"
