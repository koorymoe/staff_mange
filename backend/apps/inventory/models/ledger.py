from django.db import models

from core.models import TimeStampedModel

from .batch import Batch
from .document import StockDocument, StockDocumentLine
from .item import Item
from .warehouse import Location, Warehouse


class LedgerImmutable(ValueError):
    pass


class StockMoveQuerySet(models.QuerySet):
    def update(self, **kwargs):
        raise LedgerImmutable("دفتر الحركات لا يُعدَّل.")

    def delete(self):
        raise LedgerImmutable("دفتر الحركات لا يُحذف منه.")


class StockMove(TimeStampedModel):
    document = models.ForeignKey(StockDocument, on_delete=models.PROTECT, related_name="moves", verbose_name="المستند")
    line = models.ForeignKey(StockDocumentLine, on_delete=models.PROTECT, related_name="moves", verbose_name="السطر")
    date = models.DateField("التاريخ")
    item = models.ForeignKey(Item, on_delete=models.PROTECT, related_name="moves", verbose_name="المادة")
    warehouse = models.ForeignKey(Warehouse, on_delete=models.PROTECT, related_name="moves", verbose_name="المخزن")
    location = models.ForeignKey(
        Location, on_delete=models.PROTECT, null=True, blank=True, related_name="+", verbose_name="الموقع"
    )
    holder = models.ForeignKey(
        "profile.Profile",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="inventory_moves",
        verbose_name="صاحب الذمة",
    )
    batch = models.ForeignKey(
        Batch, on_delete=models.PROTECT, null=True, blank=True, related_name="moves", verbose_name="الدفعة"
    )
    is_damaged = models.BooleanField("تالفة", default=False)
    quantity = models.DecimalField("الكمية (+ دخول / − خروج)", max_digits=12, decimal_places=3)
    unit_cost = models.DecimalField("الكلفة", max_digits=14, decimal_places=2, default=0)

    objects = StockMoveQuerySet.as_manager()

    class Meta:
        verbose_name = "حركة"
        verbose_name_plural = "دفتر الحركات"
        ordering = ["-date", "-id"]
        indexes = [
            models.Index(fields=["item", "warehouse"]),
            models.Index(fields=["holder", "item"]),
            models.Index(fields=["batch", "warehouse"]),
        ]

    def save(self, *args, **kwargs):
        if self.pk:
            raise LedgerImmutable("دفتر الحركات لا يُعدَّل.")
        super().save(*args, **kwargs)

    def delete(self, *args, **kwargs):
        raise LedgerImmutable("دفتر الحركات لا يُحذف منه.")

    def __str__(self):
        return f"{self.date} {self.item.code} {self.quantity}"
