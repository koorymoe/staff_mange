from django.db import models

from core.models import TimeStampedModel

from .item import Item


class Batch(TimeStampedModel):
    """A lot of a batch-tracked item, with the expiry it came in with. Its stock is the sum of its ledger moves."""

    item = models.ForeignKey(Item, on_delete=models.PROTECT, related_name="batches", verbose_name="المادة")
    batch_number = models.CharField("رقم الدفعة", max_length=100)
    expiry_date = models.DateField("تاريخ الانتهاء", null=True, blank=True)

    class Meta:
        verbose_name = "دفعة"
        verbose_name_plural = "الدفعات"
        ordering = ["item", "expiry_date", "batch_number"]
        constraints = [
            models.UniqueConstraint(fields=["item", "batch_number"], name="unique_batch_per_item"),
        ]

    def __str__(self):
        expiry = f" (تنتهي {self.expiry_date})" if self.expiry_date else ""
        return f"{self.item.code} / {self.batch_number}{expiry}"
