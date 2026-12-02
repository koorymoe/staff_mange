import re

from django.conf import settings
from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel

from .choices import Direction

PREFIX, YEAR, SEQUENCE = "PREFIX", "YEAR", "SEQUENCE"
PARTS = (PREFIX, YEAR, SEQUENCE)
SEPARATORS = ("-", "/", ".", "_", "")
PREFIX_PATTERN = re.compile(r"^[^\s/\\]{1,20}$")
MAX_PADDING = 10
RETIRE_FIELDS = {"is_current", "retired_at", "updated_at"}


class PolicyImmutable(ValueError):
    pass


class NumberingPolicyQuerySet(models.QuerySet):
    def update(self, **kwargs):
        raise PolicyImmutable("سياسات الترقيم لا تُعدَّل جماعياً؛ تُنشر نسخة جديدة عبر خدمة الترقيم.")

    def bulk_update(self, objs, fields, batch_size=None):
        raise PolicyImmutable("سياسات الترقيم لا تُعدَّل جماعياً؛ تُنشر نسخة جديدة عبر خدمة الترقيم.")

    def delete(self):
        raise PolicyImmutable("سياسات الترقيم لا تُحذف؛ تُوقف بنشر نسخة جديدة.")


class NumberingPolicy(TimeStampedModel):

    class Reset(models.TextChoices):
        NEVER = "NEVER", "لا يُعاد"
        YEARLY = "YEARLY", "سنوياً"

    class YearSource(models.TextChoices):
        REGISTRATION = "REGISTRATION", "تاريخ التسجيل"
        LETTER_DATE = "LETTER_DATE", "تاريخ الكتاب"

    class EntryMode(models.TextChoices):
        AUTO = "AUTO", "تلقائي فقط"
        AUTO_OR_MANUAL = "AUTO_OR_MANUAL", "تلقائي، ويدوي لصاحب الصلاحية"

    direction = models.CharField("الاتجاه", max_length=3, choices=Direction.choices)
    version = models.PositiveIntegerField("النسخة")
    parts = models.JSONField("ترتيب الأجزاء", default=list)
    prefix = models.CharField("البادئة", max_length=20, blank=True)
    separator = models.CharField("الفاصل", max_length=1, blank=True, default="-")
    padding = models.PositiveSmallIntegerField("عدد الخانات", default=4)
    start_at = models.PositiveIntegerField("بداية التسلسل", default=1)
    reset = models.CharField("إعادة البدء", max_length=8, choices=Reset.choices, default=Reset.YEARLY)
    year_source = models.CharField("مصدر السنة", max_length=16, choices=YearSource.choices,
                                   default=YearSource.REGISTRATION)
    entry_mode = models.CharField("طريقة الإدخال", max_length=16, choices=EntryMode.choices, default=EntryMode.AUTO)
    is_current = models.BooleanField("النسخة الحالية", default=True)
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                   related_name="+", verbose_name="أنشأها")
    retired_at = models.DateTimeField("أُوقفت في", null=True, blank=True)

    objects = NumberingPolicyQuerySet.as_manager()

    class Meta:
        verbose_name = "سياسة ترقيم"
        verbose_name_plural = "سياسات الترقيم"
        ordering = ["direction", "-version"]
        constraints = [
            models.UniqueConstraint(fields=["direction", "version"], name="archive_policy_unique_version"),
            models.UniqueConstraint(fields=["direction"], condition=Q(is_current=True),
                                    name="archive_policy_one_current"),
            models.CheckConstraint(condition=Q(padding__gte=1, padding__lte=MAX_PADDING),
                                   name="archive_policy_padding_range"),
            models.CheckConstraint(condition=Q(start_at__gte=1), name="archive_policy_start_positive"),
            models.CheckConstraint(condition=Q(separator__in=SEPARATORS), name="archive_policy_known_separator"),
            models.CheckConstraint(condition=Q(is_current=True, retired_at__isnull=True) | Q(is_current=False),
                                   name="archive_policy_current_not_retired"),
        ]

    def __str__(self):
        return f"{self.get_direction_display()} v{self.version}"

    def save(self, *args, **kwargs):
        fields = kwargs.get("update_fields")
        if self.pk is not None and (not fields or set(fields) - RETIRE_FIELDS):
            raise PolicyImmutable("سياسة الترقيم المنشورة لا تُعدَّل؛ تُنشر نسخة جديدة بدلاً منها.")
        super().save(*args, **kwargs)

    def clean(self):
        super().clean()
        errors = {}
        parts = self.parts if isinstance(self.parts, list) else None
        if not parts or any(part not in PARTS for part in parts) or len(set(parts)) != len(parts):
            errors["parts"] = "الأجزاء يجب أن تكون من: البادئة، السنة، التسلسل، دون تكرار."
        elif parts.count(SEQUENCE) != 1:
            errors["parts"] = "التسلسل جزء إلزامي."
        else:
            if PREFIX in parts and not PREFIX_PATTERN.match(self.prefix or ""):
                errors["prefix"] = "البادئة مطلوبة: حتى 20 حرفاً بلا مسافات أو شرطات مائلة."
            if PREFIX not in parts and self.prefix:
                errors["prefix"] = "البادئة غير مستخدمة في ترتيب الأجزاء؛ اتركها فارغة أو أضف جزء البادئة."
            if self.reset == self.Reset.YEARLY and YEAR not in parts:
                errors["reset"] = "إعادة البدء السنوي تتطلب إدراج السنة في الرقم، وإلا تكررت الأرقام."
        if self.separator not in SEPARATORS:
            errors["separator"] = "فاصل غير مدعوم."
        if not 1 <= (self.padding or 0) <= MAX_PADDING:
            errors["padding"] = f"عدد الخانات بين 1 و{MAX_PADDING}."
        if errors:
            raise ValidationError(errors)

    def render(self, *, year, value):
        tokens = {PREFIX: self.prefix, YEAR: str(year), SEQUENCE: str(value).zfill(self.padding)}
        return self.separator.join(tokens[part] for part in self.parts)

    def period_for(self, year):
        return str(year) if self.reset == self.Reset.YEARLY else "*"


class NumberingSequence(TimeStampedModel):
    direction = models.CharField("الاتجاه", max_length=3, choices=Direction.choices)
    period = models.CharField("الفترة", max_length=8, help_text="السنة عند إعادة البدء السنوي، أو * دون إعادة.")
    next_value = models.PositiveBigIntegerField("القيمة التالية")

    class Meta:
        verbose_name = "عدّاد ترقيم"
        verbose_name_plural = "عدّادات الترقيم"
        constraints = [
            models.UniqueConstraint(fields=["direction", "period"], name="archive_sequence_unique_period"),
            models.CheckConstraint(condition=Q(next_value__gte=1), name="archive_sequence_positive"),
        ]

    def __str__(self):
        return f"{self.direction} {self.period} → {self.next_value}"
