from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel

from .. import codes
from .choices import APPLIES_TO


class ConfidentialityLevel(TimeStampedModel):
    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم بالعربية", max_length=100)
    name_en = models.CharField("الاسم بالإنكليزية", max_length=100)
    rank = models.PositiveSmallIntegerField("الرتبة", unique=True, help_text="الأعلى أشد سرية.")
    required_code = models.CharField(
        "الصلاحية المطلوبة", max_length=100, blank=True,
        help_text="فارغ: يكفي عرض الكتاب. وإلا تُطلب هذه الصلاحية ومعها صلاحيات كل الدرجات الأدنى.",
    )
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "درجة سرية"
        verbose_name_plural = "درجات السرية"
        ordering = ["rank"]
        constraints = [
            models.CheckConstraint(
                condition=Q(required_code="") | Q(required_code__in=codes.CONFIDENTIALITY_CODES),
                name="archive_confidentiality_known_code",
            ),
        ]

    def __str__(self):
        return self.name_ar

    def clean(self):
        super().clean()
        if self.required_code and self.required_code not in codes.CONFIDENTIALITY_CODES:
            raise ValidationError({"required_code": "صلاحية غير معروفة لدرجات السرية."})


class ExternalParty(TimeStampedModel):

    class Kind(models.TextChoices):
        MINISTRY = "MINISTRY", "وزارة"
        GOVERNMENT = "GOVERNMENT", "جهة حكومية"
        REGULATOR = "REGULATOR", "جهة رقابية"
        UNIVERSITY = "UNIVERSITY", "جامعة أو كلية"
        ACADEMIC = "ACADEMIC", "جهة أكاديمية"
        COMPANY = "COMPANY", "شركة"
        BANK = "BANK", "مصرف"
        PERSON = "PERSON", "شخص"
        OTHER = "OTHER", "أخرى"

    name_ar = models.CharField("الاسم بالعربية", max_length=255)
    name_en = models.CharField("الاسم بالإنكليزية", max_length=255, blank=True)
    kind = models.CharField("النوع", max_length=16, choices=Kind.choices, default=Kind.OTHER)
    parent = models.ForeignKey("self", on_delete=models.PROTECT, null=True, blank=True, related_name="children",
                               verbose_name="الجهة الأم")
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "جهة خارجية"
        verbose_name_plural = "الجهات الخارجية"
        ordering = ["name_ar"]
        constraints = [
            models.CheckConstraint(condition=~Q(parent=models.F("id")), name="archive_party_parent_not_self"),
        ]

    def __str__(self):
        return self.name_ar


class LetterType(TimeStampedModel):
    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم بالعربية", max_length=100)
    name_en = models.CharField("الاسم بالإنكليزية", max_length=100, blank=True)
    applies_to = models.CharField("ينطبق على", max_length=8, choices=APPLIES_TO, default="BOTH")
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "نوع كتاب"
        verbose_name_plural = "أنواع الكتب"
        ordering = ["name_ar"]

    def __str__(self):
        return self.name_ar


class Category(TimeStampedModel):
    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم بالعربية", max_length=100)
    name_en = models.CharField("الاسم بالإنكليزية", max_length=100, blank=True)
    parent = models.ForeignKey("self", on_delete=models.PROTECT, null=True, blank=True, related_name="children",
                               verbose_name="التصنيف الأب")
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "تصنيف"
        verbose_name_plural = "التصنيفات"
        ordering = ["name_ar"]
        constraints = [
            models.CheckConstraint(condition=~Q(parent=models.F("id")), name="archive_category_parent_not_self"),
        ]

    def __str__(self):
        return self.name_ar
