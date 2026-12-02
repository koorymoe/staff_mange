from django.core.exceptions import ValidationError
from django.core.validators import MinValueValidator
from django.db import models

from apps.geo.validators import validate_hierarchy_consistency
from core.models import TimeStampedModel
from core.validators import validate_not_future_year


class InstitutionLookup(TimeStampedModel):
    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم بالعربية", max_length=150)
    name_en = models.CharField("الاسم بالإنجليزية", max_length=150)
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        abstract = True
        ordering = ["name_ar"]

    def __str__(self):
        return self.name_ar


class InstitutionType(InstitutionLookup):
    class Meta(InstitutionLookup.Meta):
        verbose_name = "نوع مؤسسة"
        verbose_name_plural = "أنواع المؤسسات"


class InstitutionLeadershipPosition(InstitutionLookup):
    class Meta(InstitutionLookup.Meta):
        verbose_name = "منصب قيادي"
        verbose_name_plural = "المناصب القيادية"


class Institution(TimeStampedModel):
    institution_type = models.ForeignKey(
        InstitutionType, on_delete=models.PROTECT, related_name="institutions", verbose_name="نوع المؤسسة"
    )
    name_ar = models.CharField("الاسم بالعربية", max_length=255)
    name_en = models.CharField("الاسم بالإنجليزية", max_length=255)
    established_year = models.PositiveIntegerField(
        "سنة التأسيس", null=True, blank=True, validators=[MinValueValidator(1000), validate_not_future_year]
    )
    country = models.ForeignKey(
        "geo.Country", on_delete=models.PROTECT, null=True, blank=True, related_name="+", verbose_name="الدولة"
    )
    administrative_division = models.ForeignKey(
        "geo.AdministrativeDivision",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="+",
        verbose_name="التقسيم الإداري",
    )
    locality = models.ForeignKey(
        "geo.Locality", on_delete=models.PROTECT, null=True, blank=True, related_name="+", verbose_name="المنطقة المحلية"
    )
    is_active = models.BooleanField("فعّالة", default=True)
    parent = models.ForeignKey("self", on_delete=models.PROTECT, null=True, blank=True, related_name="children",
                               verbose_name="الجهة الأعلى", help_text="مثلاً: الوزارة التي تتبعها المديرية.")

    class Meta:
        verbose_name = "مؤسسة"
        verbose_name_plural = "المؤسسات"
        ordering = ["name_ar"]
        indexes = [models.Index(fields=["is_active"])]

    def __str__(self):
        return self.name_ar

    def clean(self):
        super().clean()
        validate_hierarchy_consistency(
            country=self.country, administrative_division=self.administrative_division, locality=self.locality
        )
        node, seen = self.parent, set()
        while node is not None:
            if node.pk == self.pk or node.pk in seen:
                raise ValidationError({"parent": "لا تتبع الجهة نفسها أو ما يتبعها."})
            seen.add(node.pk)
            node = node.parent

    @property
    def current_leadership(self):
        return [leadership for leadership in self.leaderships.all() if leadership.end_date is None]


class InstitutionAlias(TimeStampedModel):
    institution = models.ForeignKey(
        Institution, on_delete=models.CASCADE, related_name="aliases", verbose_name="المؤسسة"
    )
    alias = models.CharField("الاسم البديل", max_length=255)

    class Meta:
        verbose_name = "اسم بديل لمؤسسة"
        verbose_name_plural = "الأسماء البديلة للمؤسسات"
        ordering = ["alias"]
        constraints = [
            models.UniqueConstraint(fields=["institution", "alias"], name="unique_alias_per_institution"),
        ]
        indexes = [models.Index(fields=["alias"])]

    def __str__(self):
        return f"{self.alias} ← {self.institution}"


class InstitutionLeadership(TimeStampedModel):
    institution = models.ForeignKey(
        Institution, on_delete=models.CASCADE, related_name="leaderships", verbose_name="المؤسسة"
    )
    position = models.ForeignKey(
        InstitutionLeadershipPosition, on_delete=models.PROTECT, related_name="leaderships", verbose_name="المنصب"
    )
    full_name_ar = models.CharField("الاسم الكامل بالعربية", max_length=255, blank=True)
    full_name_en = models.CharField("الاسم الكامل بالإنجليزية", max_length=255, blank=True)
    start_date = models.DateField("تاريخ البداية")
    end_date = models.DateField("تاريخ الانتهاء", null=True, blank=True, help_text="فارغ = ما زال في المنصب.")

    class Meta:
        verbose_name = "فترة قيادة"
        verbose_name_plural = "سجل القيادة"
        ordering = ["-start_date"]
        constraints = [
            models.UniqueConstraint(
                fields=["institution", "position"],
                condition=models.Q(end_date__isnull=True),
                name="unique_current_leadership_per_institution_position",
            ),
        ]

    def __str__(self):
        return f"{self.full_name_ar or self.full_name_en} — {self.position} — {self.institution}"

    @property
    def is_current(self):
        return self.end_date is None

    def clean(self):
        super().clean()
        if not self.full_name_ar and not self.full_name_en:
            raise ValidationError("أدخل الاسم الكامل بالعربية أو بالإنجليزية.")
        if self.end_date is not None and self.start_date is not None and self.end_date < self.start_date:
            raise ValidationError({"end_date": "لا يمكن أن يسبق تاريخ الانتهاء تاريخ البداية."})
