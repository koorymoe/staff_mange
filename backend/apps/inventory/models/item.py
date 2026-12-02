from django.core.exceptions import ValidationError
from django.core.validators import MinValueValidator
from django.db import transaction
from django.db import models

from core.models import TimeStampedModel

from .category import Category, CategoryAttribute
from .lookups import UnitOfMeasure, default_unit


class Item(TimeStampedModel):
    code = models.CharField("رمز المادة", max_length=30, unique=True, blank=True, editable=False)
    name_ar = models.CharField("الاسم بالعربي", max_length=200, unique=True)
    name_en = models.CharField("الاسم بالإنكليزي", max_length=200, blank=True)
    category = models.ForeignKey(
        Category,
        on_delete=models.PROTECT,
        related_name="items",
        verbose_name="الفئة",
    )
    unit = models.ForeignKey(
        UnitOfMeasure, on_delete=models.PROTECT, default=default_unit, related_name="items", verbose_name="وحدة القياس"
    )
    reorder_level = models.DecimalField("حد إعادة الطلب", max_digits=12, decimal_places=3, default=0)
    max_level = models.DecimalField(
        "الحد الأعلى",
        max_digits=12,
        decimal_places=3,
        null=True,
        blank=True,
        help_text="أقصى كمية تُخزَّن. يقترح تقرير إعادة الطلب الكمية التي تبلغ بها هذا الحد.",
    )
    average_cost = models.DecimalField(
        "متوسط الكلفة", max_digits=14, decimal_places=2, default=0, editable=False
    )
    barcode = models.CharField("الباركود", max_length=64, unique=True, null=True, blank=True)
    brand = models.CharField("العلامة التجارية", max_length=100, blank=True)
    model_number = models.CharField("الموديل", max_length=100, blank=True)
    description = models.TextField("الوصف", blank=True)
    is_active = models.BooleanField("نشطة", default=True)
    is_approved = models.BooleanField("معتمدة", default=False)
    class Meta:
        verbose_name = "مادة"
        verbose_name_plural = "المواد"
        ordering = ["code"]

    def __str__(self):
        return f"{self.code} - {self.name_ar}"

    def clean(self):
        super().clean()
        if self.max_level is not None and self.max_level < self.reorder_level:
            raise ValidationError({"max_level": "لا يجوز أن يكون الحد الأعلى أقل من حد إعادة الطلب."})

    def save(self, *args, **kwargs):
        # An empty barcode is stored as NULL, so many items without one do not clash on the unique column.
        self.barcode = (self.barcode or "").strip() or None
        if self.code:
            return super().save(*args, **kwargs)
        from ..services.numbering import next_item_code
        with transaction.atomic():
            self.code = next_item_code(self.category)
            super().save(*args, **kwargs)


class ItemPackUnit(TimeStampedModel):
    item = models.ForeignKey(Item, on_delete=models.CASCADE, related_name="pack_units", verbose_name="المادة")
    name = models.CharField("اسم وحدة التعبئة", max_length=30)
    quantity = models.DecimalField(
        "العدد بداخلها", max_digits=12, decimal_places=3, validators=[MinValueValidator(1)]
    )

    class Meta:
        verbose_name = "وحدة تعبئة"
        verbose_name_plural = "وحدات التعبئة"
        constraints = [
            models.UniqueConstraint(fields=["item", "name"], name="unique_pack_unit_per_item"),
        ]

    def __str__(self):
        return f"{self.name} = {self.quantity} {self.item.unit}"


class ItemAttributeValue(TimeStampedModel):
    item = models.ForeignKey(Item, on_delete=models.CASCADE, related_name="attribute_values", verbose_name="المادة")
    attribute = models.ForeignKey(
        CategoryAttribute, on_delete=models.PROTECT, related_name="values", verbose_name="الخاصية"
    )
    value = models.CharField("القيمة", max_length=200)

    class Meta:
        verbose_name = "قيمة خاصية"
        verbose_name_plural = "قيم الخصائص"
        constraints = [
            models.UniqueConstraint(fields=["item", "attribute"], name="unique_value_per_item_attribute"),
        ]

    def __str__(self):
        return f"{self.attribute.name}: {self.value}"
