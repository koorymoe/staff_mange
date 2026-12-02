from django.core.exceptions import ValidationError
from django.db import models

from apps.organisation.models import OrganisationUnit
from core.models import TimeStampedModel

from .lookups import LocationType


class Warehouse(TimeStampedModel):
    code = models.CharField("رمز المخزن", max_length=20, unique=True)
    name_ar = models.CharField("اسم المخزن", max_length=150)
    organisation_unit = models.ForeignKey(
        OrganisationUnit,
        on_delete=models.PROTECT,
        related_name="warehouses",
        verbose_name="الوحدة التنظيمية",
    )
    keeper = models.ForeignKey(
        "profile.Profile",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="kept_warehouses",
        verbose_name="أمين المخزن",
    )
    phone = models.CharField("الهاتف", max_length=30, blank=True)
    address = models.CharField("العنوان / البناية", max_length=255, blank=True)
    is_active = models.BooleanField("نشط", default=True)
    is_approved = models.BooleanField("معتمد", default=False)

    class Meta:
        verbose_name = "مخزن"
        verbose_name_plural = "المخازن"
        ordering = ["code"]

    def __str__(self):
        return f"{self.code} - {self.name_ar}"


class Location(TimeStampedModel):
    warehouse = models.ForeignKey(
        Warehouse, on_delete=models.PROTECT, related_name="locations", verbose_name="المخزن"
    )
    parent = models.ForeignKey(
        "self",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="children",
        verbose_name="الموقع الأب",
    )
    code = models.CharField("رمز الموقع", max_length=30)
    name = models.CharField("اسم الموقع", max_length=100)
    kind = models.ForeignKey(LocationType, on_delete=models.PROTECT, related_name="locations", verbose_name="نوع الموقع")
    is_active = models.BooleanField("نشط", default=True)
    is_approved = models.BooleanField("معتمد", default=False)
    class Meta:
        verbose_name = "موقع"
        verbose_name_plural = "المواقع"
        ordering = ["warehouse", "code"]
        constraints = [
            models.UniqueConstraint(fields=["warehouse", "code"], name="unique_location_code_per_warehouse"),
        ]

    def clean(self):
        if self.parent_id and self.parent.warehouse_id != self.warehouse_id:
            raise ValidationError({"parent": "يجب أن يكون الموقع الأب في المخزن نفسه."})
        if self.parent_id and self.parent_id == self.pk:
            raise ValidationError({"parent": "لا يجوز أن يكون الموقع أبًا لنفسه."})

    def __str__(self):
        return f"{self.warehouse.code}/{self.code} - {self.name}"
