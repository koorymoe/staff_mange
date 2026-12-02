from django.conf import settings
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel


class PrintLayout(TimeStampedModel):
    """قالب ورقة الطباعة لكتب الأرشيف: الشعار والرأس والباركود والتذييل والشكل. واحد منها افتراضي.

    الإعدادات في config (يُتحقق منها في services/printing.py)؛ لا نصوص من الكتاب نفسه هنا.
    """

    name = models.CharField("اسم القالب", max_length=100, unique=True)
    is_default = models.BooleanField("الافتراضي", default=False)
    config = models.JSONField("الإعدادات", default=dict)
    updated_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True, related_name="+",
                                   verbose_name="آخر من عدّل")

    class Meta:
        verbose_name = "قالب ورقة الطباعة"
        verbose_name_plural = "قوالب ورقة الطباعة"
        ordering = ["-is_default", "name"]
        constraints = [models.UniqueConstraint(fields=["is_default"], condition=Q(is_default=True), name="archive_print_layout_one_default")]

    def __str__(self):
        return self.name
