from decimal import Decimal

from django.conf import settings
from django.core.validators import MinValueValidator
from django.db import models

from core.models import TimeStampedModel

from .choices import CountScope, CountState
from .document import StockDocument
from .item import Item
from .warehouse import Warehouse


class StockCount(TimeStampedModel):
    warehouse = models.ForeignKey(Warehouse, on_delete=models.PROTECT, related_name="counts", verbose_name="المخزن")
    date = models.DateField("تاريخ الجرد")
    state = models.CharField(
        "الحالة", max_length=10, choices=CountState.choices, default=CountState.DRAFT, editable=False
    )
    scope = models.CharField(
        "نوع الجرد", max_length=12, choices=CountScope.choices, default=CountScope.ALL,
        help_text="المواد التي يشملها الجرد حسب نوع فئتها: الكل، أو الاستهلاكية، أو غير الاستهلاكية.",
    )
    is_annual = models.BooleanField(
        "جرد سنوي", default=False,
        help_text="الجرد السنوي يُجرى مرة واحدة في السنة لكل مخزن ولكل نوع.",
    )
    year = models.PositiveSmallIntegerField("سنة الجرد", null=True, blank=True, editable=False)
    notes = models.TextField("ملاحظات", blank=True)
    adjustment = models.OneToOneField(
        StockDocument,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="stock_count",
        verbose_name="مستند التسوية",
        editable=False,
    )
    created_by = models.ForeignKey(
        settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="أنشأه", editable=False
    )
    posted_by = models.ForeignKey(
        settings.AUTH_USER_MODEL,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="+",
        verbose_name="رحّله",
        editable=False,
    )
    posted_at = models.DateTimeField("تاريخ الترحيل", null=True, blank=True, editable=False)

    class Meta:
        verbose_name = "جرد"
        verbose_name_plural = "الجرد"
        ordering = ["-date", "-id"]

    def __str__(self):
        return f"جرد {self.warehouse.name_ar} {self.date}"


class StockCountLine(TimeStampedModel):
    count = models.ForeignKey(StockCount, on_delete=models.CASCADE, related_name="lines", verbose_name="الجرد")
    item = models.ForeignKey(Item, on_delete=models.PROTECT, related_name="+", verbose_name="المادة")
    system_quantity = models.DecimalField(
        "الرصيد بالنظام", max_digits=12, decimal_places=3, default=0, editable=False
    )
    counted_quantity = models.DecimalField(
        "الكمية الفعلية",
        max_digits=12,
        decimal_places=3,
        null=True,
        blank=True,
        validators=[MinValueValidator(Decimal("0"))],
    )
    batch_number = models.CharField(
        "دفعة الفرق", max_length=100, blank=True, help_text="للمواد المتتبَّعة بالدفعة: يجب تسجيل الزيادة على دفعة."
    )
    expiry_date = models.DateField("انتهاء دفعة الزيادة", null=True, blank=True)
    serial_numbers = models.TextField(
        "أرقام الفرق",
        blank=True,
        help_text="للمواد المتتبَّعة برقم تسلسلي: أرقام القطع الناقصة (أو الزائدة) فقط، ويساوي عددها الفرق.",
    )
    notes = models.CharField("ملاحظات", max_length=255, blank=True)

    class Meta:
        verbose_name = "سطر جرد"
        verbose_name_plural = "أسطر الجرد"
        constraints = [
            models.UniqueConstraint(fields=["count", "item"], name="unique_item_per_count"),
        ]

    @property
    def difference(self):
        if self.counted_quantity is None:
            return None
        return self.counted_quantity - self.system_quantity

    def __str__(self):
        return f"{self.item.name_ar}: {self.system_quantity} / {self.counted_quantity}"
