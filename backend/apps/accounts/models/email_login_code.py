from django.db import models

from core.models import TimeStampedModel


class EmailLoginCode(TimeStampedModel):
    email = models.EmailField("البريد الإلكتروني", db_index=True)
    code_hash = models.CharField("بصمة الرمز", max_length=64)
    expires_at = models.DateTimeField("ينتهي في")
    attempts = models.PositiveSmallIntegerField("المحاولات الخاطئة", default=0)
    used_at = models.DateTimeField("استُخدم في", null=True, blank=True)

    class Meta:
        db_table = "accounts_email_login_code"
        verbose_name = "رمز دخول بالبريد"
        verbose_name_plural = "رموز الدخول بالبريد"
        ordering = ["-created_at"]

    def __str__(self):
        return self.email
