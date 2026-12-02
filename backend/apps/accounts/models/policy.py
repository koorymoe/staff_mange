from django.db import models

from core.models import TimeStampedModel


class Policy(TimeStampedModel):
    code = models.SlugField("الرمز", max_length=64)
    title = models.CharField("العنوان", max_length=200)
    content = models.TextField("النص")
    version = models.PositiveIntegerField("الإصدار", default=1)
    is_required = models.BooleanField("إلزامية", default=True)
    is_active = models.BooleanField("فعّالة", default=True)
    published_at = models.DateTimeField("تاريخ النشر", null=True, blank=True)

    class Meta:
        verbose_name = "سياسة"
        verbose_name_plural = "السياسات"
        ordering = ["code", "-version"]
        constraints = [
            models.UniqueConstraint(fields=["code", "version"], name="unique_policy_code_version"),
            models.CheckConstraint(condition=models.Q(version__gte=1), name="policy_version_gte_1"),
        ]

    def __str__(self):
        return f"{self.title} (v{self.version})"
