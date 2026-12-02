from django.conf import settings
from django.db import models

from core.models import TimeStampedModel


class Profile(TimeStampedModel):
    user = models.OneToOneField(
        settings.AUTH_USER_MODEL,
        on_delete=models.PROTECT,
        primary_key=True,
        related_name="profile",
        verbose_name="الحساب",
    )

    first_name_ar = models.CharField("الاسم الأول (عربي)", max_length=100, blank=True)
    second_name_ar = models.CharField("اسم الأب (عربي)", max_length=100, blank=True)
    third_name_ar = models.CharField("اسم الجد (عربي)", max_length=100, blank=True)
    fourth_name_ar = models.CharField("الاسم الرابع (عربي)", max_length=100, blank=True)
    family_name_ar = models.CharField("اللقب (عربي)", max_length=100, blank=True)


    first_name_en = models.CharField("الاسم الأول (إنكليزي)", max_length=100, blank=True)
    second_name_en = models.CharField("اسم الأب (إنكليزي)", max_length=100, blank=True)
    third_name_en = models.CharField("اسم الجد (إنكليزي)", max_length=100, blank=True)
    fourth_name_en = models.CharField("الاسم الرابع (إنكليزي)", max_length=100, blank=True)
    family_name_en = models.CharField("اللقب (إنكليزي)", max_length=100, blank=True)

    mother_name_ar = models.CharField("اسم الأم (عربي)", max_length=255, blank=True)
    mother_name_en = models.CharField("اسم الأم (إنكليزي)", max_length=255, blank=True)


    class Meta:
        verbose_name = "ملف شخصي"
        verbose_name_plural = "الملفات الشخصية"
        ordering = ["user_id"]

    def __str__(self):
        return self.name

    @property
    def full_name_ar(self):
        parts = (self.first_name_ar, self.second_name_ar, self.third_name_ar, self.fourth_name_ar, self.family_name_ar)
        return " ".join(part for part in parts if part)

    @property
    def full_name_en(self):
        parts = (self.first_name_en, self.second_name_en, self.third_name_en, self.fourth_name_en, self.family_name_en)
        return " ".join(part for part in parts if part)

    @property
    def name(self):
        return self.full_name_ar or self.full_name_en or self.user.username
