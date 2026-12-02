from django.db import models

from core.models import TimeStampedModel


class LookupModel(TimeStampedModel):
    """A short list the university edits from the admin (units, kinds...), so no list is fixed in code."""

    code = models.CharField("الرمز", max_length=20, unique=True)
    name_ar = models.CharField("الاسم", max_length=100, unique=True)
    is_active = models.BooleanField("فعال", default=True)
    is_approved = models.BooleanField("معتمد", default=False)

    class Meta:
        abstract = True
        ordering = ["code"]

    def __str__(self):
        return self.name_ar


class UnitOfMeasure(LookupModel):
    class Meta(LookupModel.Meta):
        verbose_name = "وحدة قياس"
        verbose_name_plural = "وحدات القياس"


class CategoryType(LookupModel):
    class Meta(LookupModel.Meta):
        verbose_name = "نوع فئة"
        verbose_name_plural = "أنواع الفئات"


class LocationType(LookupModel):
    class Meta(LookupModel.Meta):
        verbose_name = "نوع موقع"
        verbose_name_plural = "أنواع المواقع"


class AttributeValueType(LookupModel):
    class Meta(LookupModel.Meta):
        verbose_name = "نوع قيمة"
        verbose_name_plural = "أنواع قيم الخصائص"


def default_unit():
    """New items count in pieces unless told otherwise; the row is made the first time it is needed."""
    return UnitOfMeasure.objects.get_or_create(
        code="PIECE", defaults={"name_ar": "قطعة", "is_approved": True}
    )[0].pk
