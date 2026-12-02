"""محدودية الاطلاع، وسياسة الاحتفاظ والإتلاف النظامي."""

from django.conf import settings
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel

from .catalogue import Category, LetterType
from .letter import ArchiveLetter


class LetterAccess(TimeStampedModel):
    """من يُسمح له بالاطلاع على كتاب «محدود الاطلاع» إضافة إلى منشئه ومسجّله وأطراف إحالاته."""

    letter = models.ForeignKey(ArchiveLetter, on_delete=models.PROTECT, related_name="access_list", verbose_name="الكتاب")
    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="الشخص")
    granted_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="منحه")

    class Meta:
        verbose_name = "اطلاع مسموح"
        verbose_name_plural = "قائمة الاطلاع"
        constraints = [models.UniqueConstraint(fields=["letter", "user"], name="archive_access_unique")]

    def __str__(self):
        return f"{self.letter} · {self.user}"


class RetentionRule(TimeStampedModel):
    """مدة حفظ الكتب ثم ما يُفعل بها. الأدق يغلب: نوع وتصنيف معاً، ثم التصنيف، ثم النوع، ثم القاعدة العامة."""

    class Action(models.TextChoices):
        PERMANENT = "PERMANENT", "حفظ دائم"
        REVIEW = "REVIEW", "مراجعة عند الاستحقاق"
        DESTROY = "DESTROY", "إتلاف نظامي"

    name = models.CharField("الاسم", max_length=150)
    category = models.ForeignKey(Category, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                 verbose_name="التصنيف")
    letter_type = models.ForeignKey(LetterType, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                    verbose_name="نوع الكتاب")
    years = models.PositiveSmallIntegerField("مدة الحفظ (سنة)", null=True, blank=True)
    action = models.CharField("بعد انتهاء المدة", max_length=16, choices=Action.choices, default=Action.REVIEW)
    is_active = models.BooleanField("فعّالة", default=True)

    class Meta:
        verbose_name = "قاعدة احتفاظ"
        verbose_name_plural = "قواعد الاحتفاظ"
        ordering = ["name", "pk"]
        constraints = [
            models.CheckConstraint(condition=Q(action="PERMANENT") | Q(years__gte=1), name="archive_retention_has_years"),
            models.UniqueConstraint(fields=["category", "letter_type"], condition=Q(is_active=True),
                                    name="archive_retention_unique_scope", nulls_distinct=False),
        ]

    def __str__(self):
        return self.name


class Disposal(TimeStampedModel):
    """محضر إتلاف نظامي لكتاب: البيانات الأساسية والسجل يبقيان، ومحتوى المرفقات يُحذف من التخزين."""

    letter = models.OneToOneField(ArchiveLetter, on_delete=models.PROTECT, related_name="disposal", verbose_name="الكتاب")
    rule = models.ForeignKey(RetentionRule, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                             verbose_name="القاعدة")
    reason = models.TextField("سند الإتلاف")
    reference = models.CharField("رقم محضر/قرار الإتلاف", max_length=100)
    disposed_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+",
                                    verbose_name="أتلفه")
    files = models.JSONField("المرفقات المتلفة", default=list, help_text="الاسم والبصمة والحجم لكل مرفق، للإثبات.")

    class Meta:
        verbose_name = "محضر إتلاف"
        verbose_name_plural = "محاضر الإتلاف"
        constraints = [
            models.CheckConstraint(condition=~Q(reason=""), name="archive_disposal_has_reason"),
            models.CheckConstraint(condition=~Q(reference=""), name="archive_disposal_has_reference"),
        ]

    def save(self, *args, **kwargs):
        if self.pk is not None:
            raise ValueError("محضر الإتلاف لا يُعدَّل.")
        super().save(*args, **kwargs)

    def delete(self, *args, **kwargs):
        raise ValueError("محضر الإتلاف لا يُحذف.")


class LetterLink(TimeStampedModel):
    """سلسلة الكتب المترابطة: الرد، والمتابعة (تعقيب)، والكتاب ذو الصلة. الاتجاه من الكتاب الأصلي إلى اللاحق."""

    class Kind(models.TextChoices):
        REPLY = "REPLY", "رد"
        FOLLOW_UP = "FOLLOW_UP", "متابعة/تعقيب"
        RELATED = "RELATED", "ذو صلة"

    source = models.ForeignKey(ArchiveLetter, on_delete=models.PROTECT, related_name="links_out", verbose_name="الكتاب الأصلي")
    target = models.ForeignKey(ArchiveLetter, on_delete=models.PROTECT, related_name="links_in", verbose_name="الكتاب المرتبط")
    kind = models.CharField("نوع الارتباط", max_length=16, choices=Kind.choices)
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="ربطه")

    class Meta:
        verbose_name = "ارتباط كتب"
        verbose_name_plural = "ارتباطات الكتب"
        constraints = [
            models.UniqueConstraint(fields=["source", "target"], name="archive_link_once"),
            models.CheckConstraint(condition=~Q(source=models.F("target")), name="archive_link_not_self"),
        ]


class LetterTemplate(TimeStampedModel):
    """قالب كتاب صادر معتمد: النص بحقول تُملأ تلقائياً، والنوع والتصنيف والموقّع الافتراضي."""

    code = models.SlugField("الرمز", max_length=50, unique=True)
    name = models.CharField("الاسم", max_length=150)
    letter_type = models.ForeignKey(LetterType, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                    verbose_name="نوع الكتاب")
    category = models.ForeignKey(Category, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                 verbose_name="التصنيف")
    subject = models.CharField("الموضوع الافتراضي", max_length=500, blank=True)
    body = models.TextField("النص")
    signatory = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                  verbose_name="الموقّع الافتراضي")
    signatory_title = models.CharField("صفة الموقّع", max_length=150, blank=True)
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "قالب كتاب"
        verbose_name_plural = "قوالب الكتب"
        ordering = ["name", "pk"]
        constraints = [models.CheckConstraint(condition=~Q(body=""), name="archive_template_has_body")]

    def __str__(self):
        return self.name

    def save(self, *args, **kwargs):
        from ..services.rich_text import clean  # النص المنسّق يُنظَّف في كل مسار حفظ

        self.body = clean(self.body)
        super().save(*args, **kwargs)
