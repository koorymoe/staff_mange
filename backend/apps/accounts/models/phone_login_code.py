from django.db import models

from core.models import TimeStampedModel


class PhoneLoginCode(TimeStampedModel):
    phone = models.CharField("رقم الهاتف الدولي", max_length=16, db_index=True)
    code_hash = models.CharField("بصمة الرمز", max_length=64)
    expires_at = models.DateTimeField("ينتهي في")
    attempts = models.PositiveSmallIntegerField("المحاولات الخاطئة", default=0)
    used_at = models.DateTimeField("استُخدم في", null=True, blank=True)

    class Meta:
        db_table = "accounts_phone_login_code"
        verbose_name = "رمز دخول بالهاتف"
        verbose_name_plural = "رموز الدخول بالهاتف"
        ordering = ["-created_at"]

    def __str__(self):
        return self.phone
