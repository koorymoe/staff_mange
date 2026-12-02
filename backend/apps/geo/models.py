from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import F, Q

from core.models import TimeStampedModel


class GeoNameModel(TimeStampedModel):
    code = models.SlugField("الرمز", max_length=50)
    name_ar = models.CharField("الاسم بالعربية", max_length=150)
    name_en = models.CharField("الاسم بالإنجليزية", max_length=150)
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        abstract = True

    def __str__(self):
        return self.name_ar


class Continent(GeoNameModel):
    code = models.CharField("الرمز", max_length=8, unique=True, help_text="رمز مختصر، مثل AS أو EU.")

    class Meta:
        verbose_name = "قارة"
        verbose_name_plural = "القارات"
        ordering = ["name_ar"]


class Country(GeoNameModel):
    continent = models.ForeignKey(
        Continent, on_delete=models.PROTECT, related_name="countries", verbose_name="القارة"
    )
    code = models.CharField("الرمز (ISO)", max_length=2, unique=True, help_text="رمز ISO 3166-1 من حرفين، مثل IQ.")

    class Meta:
        verbose_name = "دولة"
        verbose_name_plural = "الدول"
        ordering = ["name_ar"]


class AdministrativeDivisionType(GeoNameModel):
    code = models.SlugField("الرمز", max_length=50, unique=True)

    class Meta:
        verbose_name = "نوع تقسيم إداري"
        verbose_name_plural = "أنواع التقسيمات الإدارية"
        ordering = ["name_ar"]


class CountryAdministrativeLevel(TimeStampedModel):
    country = models.ForeignKey(
        Country, on_delete=models.PROTECT, related_name="administrative_levels", verbose_name="الدولة"
    )
    depth = models.PositiveSmallIntegerField("العمق", help_text="0 = المستوى الأعلى، 1 = المستوى الذي تحته، وهكذا.")
    division_type = models.ForeignKey(
        AdministrativeDivisionType, on_delete=models.PROTECT, related_name="country_levels", verbose_name="نوع التقسيم"
    )

    class Meta:
        verbose_name = "مستوى إداري لدولة"
        verbose_name_plural = "المستويات الإدارية للدول"
        ordering = ["country", "depth"]
        constraints = [
            models.UniqueConstraint(fields=["country", "depth"], name="unique_depth_per_country"),
            models.UniqueConstraint(fields=["country", "division_type"], name="unique_division_type_per_country"),
        ]

    def __str__(self):
        return f"{self.country} — المستوى {self.depth}: {self.division_type}"


class AdministrativeDivision(GeoNameModel):
    country = models.ForeignKey(
        Country, on_delete=models.PROTECT, related_name="administrative_divisions", verbose_name="الدولة"
    )
    parent = models.ForeignKey(
        "self", on_delete=models.PROTECT, null=True, blank=True, related_name="children", verbose_name="التقسيم الأعلى"
    )
    division_type = models.ForeignKey(
        AdministrativeDivisionType,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="divisions",
        verbose_name="نوع التقسيم",
    )

    class Meta:
        verbose_name = "تقسيم إداري"
        verbose_name_plural = "التقسيمات الإدارية"
        ordering = ["country", "name_ar"]
        constraints = [
            models.UniqueConstraint(
                fields=["country", "code"],
                condition=Q(parent__isnull=True),
                name="unique_top_level_division_code_per_country",
            ),
            models.UniqueConstraint(
                fields=["parent", "code"],
                condition=Q(parent__isnull=False),
                name="unique_division_code_per_parent",
            ),
            models.CheckConstraint(condition=~Q(parent_id=F("id")), name="administrative_division_parent_not_self"),
        ]

    def clean(self):
        super().clean()
        depth = 0
        if self.parent_id is not None:
            if self.pk is not None and self.parent_id == self.pk:
                raise ValidationError({"parent": "لا يمكن أن يكون التقسيم أعلى من نفسه."})
            if self.parent.country_id != self.country_id:
                raise ValidationError({"parent": "يجب أن يتبع التقسيم الأعلى الدولة نفسها."})
            seen = set()
            ancestor = self.parent
            while ancestor is not None:
                if self.pk is not None and ancestor.pk == self.pk:
                    raise ValidationError({"parent": "هذا الاختيار يُنشئ حلقة في التسلسل."})
                if ancestor.pk in seen:
                    break
                seen.add(ancestor.pk)
                depth += 1
                ancestor = ancestor.parent

        if self.country_id is None:
            return
        expected = (
            CountryAdministrativeLevel.objects.select_related("division_type")
            .filter(country_id=self.country_id, depth=depth)
            .first()
        )
        if expected is not None and self.division_type_id != expected.division_type_id:
            raise ValidationError(
                {
                    "division_type": f"تتوقع {self.country} في هذا المستوى (العمق {depth}) النوع "
                    f"«{expected.division_type}» وليس «{self.division_type or 'بلا نوع'}»."
                }
            )


class Locality(GeoNameModel):
    administrative_division = models.ForeignKey(
        AdministrativeDivision, on_delete=models.PROTECT, related_name="localities", verbose_name="التقسيم الإداري"
    )

    class Meta:
        verbose_name = "منطقة محلية"
        verbose_name_plural = "المناطق المحلية"
        ordering = ["administrative_division", "name_ar"]
        constraints = [
            models.UniqueConstraint(
                fields=["administrative_division", "code"], name="unique_locality_code_per_division"
            ),
        ]
