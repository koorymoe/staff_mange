from django.db import models

from core.models import TimeStampedModel

from .phone_country import digits_only


class Extension(TimeStampedModel):
    extension_number = models.CharField("رقم التحويلة", max_length=10, unique=True, validators=[digits_only])
    name = models.CharField("الجهة أو المكتب", max_length=200, blank=True,
                            help_text="يظهر في دليل التحويلات. فارغ: رقم غير مخصص بعد (لا يظهر في الدليل).")
    sort_order = models.IntegerField("الترتيب", default=0)
    notes = models.CharField("ملاحظات", max_length=255, blank=True)
    is_active = models.BooleanField("فعّالة", default=True)

    class Meta:
        verbose_name = "تحويلة داخلية"
        verbose_name_plural = "التحويلات الداخلية"
        ordering = ["sort_order", "extension_number"]

    def __str__(self):
        return self.extension_number
