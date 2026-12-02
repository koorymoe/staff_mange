from django.db import models

from core.models import TimeStampedModel

from .choices import TrackingMode
from .lookups import AttributeValueType, CategoryType


class Category(TimeStampedModel):
    code = models.CharField("رمز الفئة", max_length=20, unique=True)
    name_ar = models.CharField("الاسم بالعربي", max_length=150)
    name_en = models.CharField("الاسم بالإنكليزي", max_length=150, blank=True)
    parent = models.ForeignKey(
        "self",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="children",
        verbose_name="الفئة الأب",
    )
    kind = models.ForeignKey(CategoryType, on_delete=models.PROTECT, related_name="categories", verbose_name="النوع")
    tracking = models.CharField(
        "طريقة التتبع", max_length=16, choices=TrackingMode.choices, default=TrackingMode.NONE
    )
    useful_life_years = models.PositiveSmallIntegerField("العمر الإنتاجي (سنة)", null=True, blank=True)
    examples = models.TextField("أمثلة", blank=True)
    is_active = models.BooleanField("نشطة", default=True)
    last_item_number = models.PositiveIntegerField(default=0, editable=False)
    is_approved = models.BooleanField("معتمدة", default=False)

    class Meta:
        verbose_name = "فئة"
        verbose_name_plural = "الفئات"
        ordering = ["code"]

    def __str__(self):
        return f"{self.code} - {self.name_ar}"


class CategoryAttribute(TimeStampedModel):
    category = models.ForeignKey(
        Category,
        on_delete=models.CASCADE,
        related_name="attributes",
        verbose_name="الفئة",
    )
    name = models.CharField("اسم الخاصية", max_length=100)
    value_type = models.ForeignKey(
        AttributeValueType, on_delete=models.PROTECT, related_name="attributes", verbose_name="نوع القيمة"
    )
    unit = models.CharField("الوحدة", max_length=30, blank=True)
    options = models.TextField("الخيارات", blank=True, help_text="خيار في كل سطر، لنوع «اختيار من قائمة» فقط")
    is_required = models.BooleanField("إلزامية", default=False)

    class Meta:
        verbose_name = "خاصية فئة"
        verbose_name_plural = "خصائص الفئات"
        constraints = [
            models.UniqueConstraint(fields=["category", "name"], name="unique_attribute_per_category"),
        ]

    def __str__(self):
        return f"{self.category.name_ar} - {self.name}"
