from django.db import models

from core.models import TimeStampedModel


class UserType(TimeStampedModel):
    code = models.SlugField("الرمز", max_length=50, unique=True)
    name = models.CharField("الاسم", max_length=100)
    description = models.TextField("الوصف", blank=True)
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "نوع مستخدم"
        verbose_name_plural = "أنواع المستخدمين"
        ordering = ["name"]

    def __str__(self):
        return self.name
