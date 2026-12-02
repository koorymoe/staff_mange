from django.db import models

from core.models import TimeStampedModel

from .choices import SerialStatus
from .document import StockDocumentLine
from .item import Item
from .warehouse import Warehouse


class SerialUnit(TimeStampedModel):
    """One piece of a serial-tracked item. Its fields say where it is now; its movements say how it got there.
    Only document approval and cancellation write here."""

    item = models.ForeignKey(Item, on_delete=models.PROTECT, related_name="serials", verbose_name="المادة")
    serial_number = models.CharField("الرقم التسلسلي", max_length=100)
    status = models.CharField("الحالة", max_length=12, choices=SerialStatus.choices, editable=False)
    warehouse = models.ForeignKey(
        Warehouse, on_delete=models.PROTECT, related_name="serials", verbose_name="المخزن", editable=False
    )
    holder = models.ForeignKey(
        "profile.Profile",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="serials",
        verbose_name="بذمة",
        editable=False,
    )
    is_damaged = models.BooleanField("تالفة", default=False, editable=False)

    class Meta:
        verbose_name = "قطعة برقم تسلسلي"
        verbose_name_plural = "القطع بالأرقام التسلسلية"
        ordering = ["item", "serial_number"]
        constraints = [
            models.UniqueConstraint(fields=["item", "serial_number"], name="unique_serial_per_item"),
        ]

    def state(self):
        return (self.status, self.warehouse_id, self.holder_id, self.is_damaged)

    def __str__(self):
        return f"{self.item.code} / {self.serial_number}"


class SerialMovement(TimeStampedModel):
    """Where a piece was before and after one document line, so a cancellation can put it back."""

    serial = models.ForeignKey(SerialUnit, on_delete=models.PROTECT, related_name="movements", verbose_name="القطعة")
    line = models.ForeignKey(
        StockDocumentLine, on_delete=models.PROTECT, related_name="serial_movements", verbose_name="سطر المستند"
    )
    before_status = models.CharField(max_length=12, choices=SerialStatus.choices, blank=True)
    before_warehouse = models.ForeignKey(Warehouse, on_delete=models.PROTECT, null=True, related_name="+")
    before_holder = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, null=True, related_name="+")
    before_damaged = models.BooleanField(default=False)
    after_status = models.CharField(max_length=12, choices=SerialStatus.choices)
    after_warehouse = models.ForeignKey(Warehouse, on_delete=models.PROTECT, related_name="+")
    after_holder = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, null=True, related_name="+")
    after_damaged = models.BooleanField(default=False)
    reversed = models.BooleanField("أُلغيت", default=False)

    class Meta:
        verbose_name = "حركة قطعة"
        verbose_name_plural = "حركات القطع"
        ordering = ["id"]

    def __str__(self):
        return f"{self.serial}: {self.get_after_status_display()}"
