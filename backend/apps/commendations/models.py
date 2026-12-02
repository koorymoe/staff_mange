"""كتب الشكر والتقدير ومستفيدوها.

مصدر الحقيقة:
- Commendation.state: دورة حياة السجل (مسودة، قيد التدقيق، معتمد، مرفوض، ملغى).
- WorkflowInstance: تقدّم التدقيق داخل «قيد التدقيق» (من عنده الآن، من فعل ماذا). لا تتغير state بعد التقديم إلا
  عبر نهاية المعاملة في المحرك (Subject.on_finished)، داخل معاملة القاعدة نفسها، فلا تتعارضان.

«إنجازاتي» ليست جدولاً: هي مستفيدو الكتب المعتمدة.
"""

from django.conf import settings
from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import Q
from django.utils import timezone

from core.models import TimeStampedModel


def commendation_upload_to(instance, filename):
    import uuid
    from pathlib import Path

    return f"commendations/{timezone.now():%Y/%m}/{uuid.uuid4().hex}{Path(filename).suffix.lower()}"


def _private_storage():
    # التخزين الخاص نفسه لوثائق الموارد البشرية: لا رابط عام، والتنزيل بعد فحص الصلاحية.
    from apps.hr.storage import private_storage

    return private_storage()


class CommendationKind(TimeStampedModel):
    """نوع التقدير (شكر، تقدير، تثمين…). الأثر بالأشهر يُسجَّل فقط، ولا يُحتسب آلياً."""

    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_en = models.CharField("الاسم بالإنكليزية", max_length=150)
    name_ar = models.CharField("الاسم بالعربية", max_length=150, blank=True)
    seniority_months = models.PositiveSmallIntegerField(
        "الأثر بالأشهر", null=True, blank=True, help_text="للتسجيل فقط؛ لا يُحتسب على الأقدمية أو الترقية آلياً.",
    )
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "نوع تقدير"
        verbose_name_plural = "أنواع التقدير"
        ordering = ["name_en"]

    def __str__(self):
        return self.name_ar or self.name_en


class CommendationIssuer(TimeStampedModel):
    """جهة خارجية تصدر كتب الشكر (وزارة، رئاسة جامعة…). قائمة خاصة بالكارت، مستقلة عن الأرشيف."""

    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم بالعربية", max_length=255)
    name_en = models.CharField("الاسم بالإنكليزية", max_length=255, blank=True)
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "جهة مانحة"
        verbose_name_plural = "الجهات المانحة"
        ordering = ["name_ar"]

    def __str__(self):
        return self.name_ar


class Commendation(TimeStampedModel):
    class State(models.TextChoices):
        DRAFT = "DRAFT", "مسودة"
        IN_REVIEW = "IN_REVIEW", "قيد التدقيق"
        APPROVED = "APPROVED", "معتمد"
        REJECTED = "REJECTED", "مرفوض"
        CANCELLED = "CANCELLED", "ملغى"

    kind = models.ForeignKey(CommendationKind, on_delete=models.PROTECT, related_name="commendations", verbose_name="النوع")
    title = models.CharField("العنوان", max_length=300)
    reason = models.TextField("السبب")

    # جهة الإصدار: وحدة داخلية أو جهة خارجية من قائمة الجهات المانحة، واحدة فقط.
    issuer_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True,
                                    related_name="+", verbose_name="الجهة المانحة (وحدة)")
    issuer_party = models.ForeignKey(CommendationIssuer, on_delete=models.PROTECT, null=True, blank=True,
                                     related_name="commendations", verbose_name="الجهة المانحة (خارجية)")
    issuer_key = models.CharField("مفتاح الجهة", max_length=32, editable=False)

    reference_number = models.CharField("رقم الكتاب", max_length=100, blank=True)
    reference_key = models.CharField("الرقم الموحّد", max_length=100, blank=True, editable=False, db_index=True)
    letter_date = models.DateField("تاريخ الكتاب")
    received_on = models.DateField("تاريخ الاستلام", null=True, blank=True)

    registering_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="+",
                                         verbose_name="الوحدة المسجِّلة")
    registrar = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="+", verbose_name="المسجِّل")
    state = models.CharField("الحالة", max_length=16, choices=State.choices, default=State.DRAFT, db_index=True)

    file = models.FileField("الوثيقة", upload_to=commendation_upload_to, storage=_private_storage, max_length=255, blank=True)
    original_name = models.CharField("اسم الملف الأصلي", max_length=255, blank=True)
    content_type = models.CharField("نوع الملف", max_length=100, blank=True)
    size = models.PositiveBigIntegerField("الحجم", default=0)
    sha256 = models.CharField("البصمة", max_length=64, blank=True, db_index=True)

    # مرجع نصي اختياري لسجل في الأرشيف (رقم تسجيله مثلاً)، دون علاقة: الأرشيف مستقل ولا يعتمد عليه أحد.
    archive_reference = models.CharField("مرجع الأرشيف", max_length=100, blank=True)

    duplicate_acknowledged = models.BooleanField("أُقرّ بالتشابه", default=False)
    duplicate_note = models.CharField("سبب الاستمرار رغم التشابه", max_length=500, blank=True)

    supersedes = models.ForeignKey("self", on_delete=models.PROTECT, null=True, blank=True, related_name="replacements",
                                   verbose_name="يصحّح الكتاب")
    cancelled_at = models.DateTimeField("أُلغي في", null=True, blank=True)
    cancelled_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                     related_name="+", verbose_name="ألغاه")
    cancel_reason = models.CharField("سبب الإلغاء", max_length=500, blank=True)

    # الرقم الداخلي ش/YYYY/NNNN: يمنحه النظام عند الاعتماد (serials.assign) ولا يُعدَّل. reference_number رقم الجهة المانحة.
    serial_year = models.PositiveSmallIntegerField("سنة الرقم الداخلي", null=True, blank=True, editable=False)
    serial_seq = models.PositiveIntegerField("تسلسل الرقم الداخلي", null=True, blank=True, editable=False)
    serial_number = models.CharField("الرقم الداخلي", max_length=20, blank=True, editable=False, db_index=True)
    serial_at = models.DateTimeField("مُنح الرقم في", null=True, blank=True, editable=False)

    class Meta:
        verbose_name = "كتاب شكر وتقدير"
        verbose_name_plural = "كتب الشكر والتقدير"
        ordering = ["-letter_date", "-pk"]
        constraints = [
            models.CheckConstraint(
                condition=(Q(issuer_unit__isnull=False, issuer_party__isnull=True)
                           | Q(issuer_unit__isnull=True, issuer_party__isnull=False)),
                name="commendation_one_issuer",
            ),
            models.CheckConstraint(condition=~Q(issuer_key=""), name="commendation_issuer_key_set"),
            models.CheckConstraint(condition=Q(state__in=["DRAFT", "IN_REVIEW", "APPROVED", "REJECTED", "CANCELLED"]),
                                   name="commendation_state_valid"),
            models.CheckConstraint(
                condition=(Q(state="CANCELLED", cancelled_at__isnull=False, cancelled_by__isnull=False) & ~Q(cancel_reason=""))
                | (~Q(state="CANCELLED") & Q(cancelled_at__isnull=True, cancelled_by__isnull=True, cancel_reason="")),
                name="commendation_cancellation_consistent",
            ),
            models.CheckConstraint(condition=Q(duplicate_acknowledged=False) | ~Q(duplicate_note=""),
                                   name="commendation_acknowledgement_has_note"),
            models.CheckConstraint(condition=~Q(supersedes=models.F("id")), name="commendation_not_its_own_correction"),
            models.CheckConstraint(condition=Q(sha256="") | Q(sha256__regex=r"^[0-9a-f]{64}$"), name="commendation_sha256_hex"),
            # التكرار المؤكد. السجل البديل (التصحيح) مستثنى هنا لأنه يحمل رقم الأصل وملفه حتى يُعتمد ويلغي الأصل؛
            # تكراره يمنعه فحص الخدمة تحت قفل.
            models.UniqueConstraint(
                fields=["issuer_key", "reference_key", "letter_date"],
                condition=~Q(state="CANCELLED") & ~Q(reference_key="") & Q(supersedes__isnull=True),
                name="commendation_unique_reference",
            ),
            # الرقم الداخلي: الحقول الأربعة معاً أو لا شيء؛ المعتمد له رقم دائماً؛ ما لم يُعتمد قط بلا رقم
            # (الملغى يحتفظ برقمه إن كان معتمداً). لا يتكرر الزوج ولا النص.
            models.CheckConstraint(
                condition=(Q(serial_year__isnull=True, serial_seq__isnull=True, serial_at__isnull=True, serial_number="")
                           | (Q(serial_year__isnull=False, serial_seq__gte=1, serial_at__isnull=False) & ~Q(serial_number=""))),
                name="commendation_serial_complete",
            ),
            models.CheckConstraint(condition=~Q(state="APPROVED") | Q(serial_seq__isnull=False),
                                   name="commendation_approved_has_serial"),
            models.CheckConstraint(condition=~Q(state__in=["DRAFT", "IN_REVIEW", "REJECTED"]) | Q(serial_seq__isnull=True),
                                   name="commendation_unapproved_has_no_serial"),
            models.UniqueConstraint(fields=["serial_year", "serial_seq"], name="commendation_unique_serial"),
            models.UniqueConstraint(fields=["serial_number"], condition=~Q(serial_number=""),
                                    name="commendation_unique_serial_number"),
            models.UniqueConstraint(
                fields=["sha256"],
                condition=~Q(state="CANCELLED") & ~Q(sha256="") & Q(supersedes__isnull=True),
                name="commendation_unique_file",
            ),
        ]

    def __str__(self):
        return self.reference_number or self.title

    def clean(self):
        super().clean()
        errors = {}
        if bool(self.issuer_unit_id) == bool(self.issuer_party_id):
            errors["issuer_unit"] = "اختر جهة مانحة واحدة: وحدة داخلية أو جهة خارجية."
        today = timezone.localdate()
        if self.letter_date and self.letter_date > today:
            errors["letter_date"] = "تاريخ الكتاب لا يكون في المستقبل."
        if self.received_on and self.letter_date and self.received_on < self.letter_date:
            errors["received_on"] = "تاريخ الاستلام قبل تاريخ الكتاب."
        if errors:
            raise ValidationError(errors)


class CommendationRecipient(TimeStampedModel):
    commendation = models.ForeignKey(Commendation, on_delete=models.PROTECT, related_name="recipients", verbose_name="الكتاب")
    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="commendations",
                             verbose_name="المستفيد")
    # لقطة: وحدة الموظف الأساسية يوم الكتاب، تبقى إن انتقل لاحقاً.
    unit_at_issue = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True,
                                      related_name="+", verbose_name="الوحدة وقت الكتاب")

    class Meta:
        verbose_name = "مستفيد"
        verbose_name_plural = "المستفيدون"
        ordering = ["pk"]
        constraints = [
            models.UniqueConstraint(fields=["commendation", "user"], name="commendation_recipient_once"),
        ]

    def __str__(self):
        return f"{self.commendation} — {self.user}"


class CommendationSerialCounter(models.Model):
    """آخر تسلسل مُنح في كل سنة. يُقفل سطر السنة عند الاعتماد (serials.take)؛ لا يُعدَّل يدوياً ولا يُنقص."""

    year = models.PositiveSmallIntegerField("السنة", primary_key=True)
    last = models.PositiveIntegerField("آخر تسلسل", default=0)

    class Meta:
        verbose_name = "عدّاد الرقم الداخلي"
        verbose_name_plural = "عدّادات الرقم الداخلي"

    def __str__(self):
        return f"{self.year}: {self.last}"
