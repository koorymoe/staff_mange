from django.db import models

from core.models import TimeStampedModel


class PhoneOperator(TimeStampedModel):
    country = models.ForeignKey(
        "accounts.PhoneCountry", on_delete=models.PROTECT, related_name="operators", verbose_name="الدولة"
    )
    code = models.SlugField("الرمز", max_length=50)
    name = models.CharField("الاسم", max_length=100)
    is_active = models.BooleanField("فعّالة", default=True)

    class Meta:
        verbose_name = "شركة اتصالات"
        verbose_name_plural = "شركات الاتصالات"
        ordering = ["country", "name"]
        constraints = [
            models.UniqueConstraint(fields=["country", "code"], name="unique_operator_per_country"),
        ]

    def __str__(self):
        return self.name
