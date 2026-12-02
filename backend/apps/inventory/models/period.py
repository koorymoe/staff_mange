from django.conf import settings
from django.db import models

from core.models import TimeStampedModel

from .warehouse import Warehouse


class PeriodClose(TimeStampedModel):
    warehouse = models.ForeignKey(
        Warehouse, on_delete=models.PROTECT, related_name="period_closes", verbose_name="المخزن"
    )
    closed_until = models.DateField("مغلق لغاية")
    notes = models.TextField("ملاحظات", blank=True)
    closed_by = models.ForeignKey(
        settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="أغلقه", editable=False
    )
    reopened_by = models.ForeignKey(
        settings.AUTH_USER_MODEL,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="+",
        verbose_name="فتحه",
        editable=False,
    )
    reopened_at = models.DateTimeField("تاريخ الفتح", null=True, blank=True, editable=False)
    reopen_reason = models.TextField("سبب الفتح", blank=True, editable=False)

    class Meta:
        verbose_name = "إغلاق فترة"
        verbose_name_plural = "إغلاق الفترات"
        ordering = ["-closed_until", "-id"]

    def __str__(self):
        state = " (مفتوح)" if self.reopened_at else ""
        return f"{self.warehouse.name_ar} مغلق لغاية {self.closed_until}{state}"
