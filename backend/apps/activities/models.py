"""النشاطات الوظيفية: نشاط واحد (ورشة، مؤتمر، دورة…) بعدة موظفين مشاركين.

قواعد التاريخ:
- تاريخ النشاط الفعلي (start_date ثم end_date) هو أساس كل التقارير والفلاتر، لا تاريخ إنشاء السجل.
- created_at / updated_at (TimeStampedModel) تاريخا السجل نفسه، ويُعرضان منفصلين.
- الحقول تواريخ أيام (DateField) فلا تتأثر بالمنطقة الزمنية؛ «اليوم» يُحسب بتوقيت المشروع (Asia/Baghdad).

لا حذف: الإلغاء بسبب، ويُستبعد الملغى من الإحصاءات.
"""

from django.conf import settings
from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import Q
from django.utils import timezone

from core.models import TimeStampedModel


def attachment_upload_to(instance, filename):
    import uuid
    from pathlib import Path

    return f"activities/{timezone.now():%Y/%m}/{uuid.uuid4().hex}{Path(filename).suffix.lower()}"


def _private_storage():
    # التخزين الخاص نفسه لوثائق الموارد البشرية: لا رابط عام، والتنزيل بعد فحص الصلاحية.
    from apps.hr.storage import private_storage

    return private_storage()


class ActivityType(TimeStampedModel):
    """أنواع النشاط (ورشة، مؤتمر، دورة…): يديرها من يملك activities.manage_activitytype. لا تُحذف؛ تُعطَّل."""

    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم بالعربية", max_length=150)
    name_en = models.CharField("الاسم بالإنجليزية", max_length=150, blank=True)
    sort_order = models.PositiveSmallIntegerField("الترتيب", default=0)
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "نوع نشاط"
        verbose_name_plural = "أنواع النشاط"
        ordering = ["sort_order", "pk"]

    def __str__(self):
        return self.name_ar


class Activity(TimeStampedModel):
    class State(models.TextChoices):
        ACTIVE = "ACTIVE", "مسجَّل"
        CANCELLED = "CANCELLED", "ملغى"

    activity_type = models.ForeignKey(ActivityType, on_delete=models.PROTECT, related_name="activities", verbose_name="النوع")
    title = models.CharField("العنوان", max_length=300)
    description = models.TextField("الوصف", blank=True)
    start_date = models.DateField("تاريخ النشاط", db_index=True)
    end_date = models.DateField("تاريخ الانتهاء", null=True, blank=True, help_text="فارغ: يوم واحد.")
    hours = models.DecimalField("عدد الساعات", max_digits=6, decimal_places=1, null=True, blank=True)
    location = models.CharField("المكان", max_length=255, blank=True)
    organizer = models.CharField("الجهة المنظِّمة", max_length=255, blank=True,
                                 help_text="نصاً، وقد تكون جهة خارج الجامعة.")
    organizing_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="+",
                                        verbose_name="الوحدة المسجِّلة")
    registrar = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="+", verbose_name="المسجِّل")
    notes = models.TextField("ملاحظات", blank=True)
    state = models.CharField("الحالة", max_length=16, choices=State.choices, default=State.ACTIVE, db_index=True)

    duplicate_acknowledged = models.BooleanField("أُقرّ بالتشابه", default=False)
    duplicate_note = models.CharField("سبب الاستمرار رغم التشابه", max_length=500, blank=True)

    cancelled_at = models.DateTimeField("أُلغي في", null=True, blank=True)
    cancelled_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                     related_name="+", verbose_name="ألغاه")
    cancel_reason = models.CharField("سبب الإلغاء", max_length=500, blank=True)

    class Meta:
        verbose_name = "نشاط وظيفي"
        verbose_name_plural = "النشاطات الوظيفية"
        ordering = ["-start_date", "-pk"]
        constraints = [
            models.CheckConstraint(condition=Q(end_date__isnull=True) | Q(end_date__gte=models.F("start_date")),
                                   name="activity_end_after_start"),
            models.CheckConstraint(condition=Q(hours__isnull=True) | Q(hours__gt=0), name="activity_hours_positive"),
            models.CheckConstraint(condition=Q(state__in=["ACTIVE", "CANCELLED"]), name="activity_state_valid"),
            models.CheckConstraint(
                condition=(Q(state="CANCELLED", cancelled_at__isnull=False, cancelled_by__isnull=False) & ~Q(cancel_reason=""))
                | (Q(state="ACTIVE") & Q(cancelled_at__isnull=True, cancelled_by__isnull=True, cancel_reason="")),
                name="activity_cancellation_consistent",
            ),
            models.CheckConstraint(condition=Q(duplicate_acknowledged=False) | ~Q(duplicate_note=""),
                                   name="activity_acknowledgement_has_note"),
        ]
        indexes = [models.Index(fields=["state", "start_date"], name="activity_state_date_idx")]

    def __str__(self):
        return self.title

    @property
    def days(self):
        return ((self.end_date or self.start_date) - self.start_date).days + 1

    def clean(self):
        super().clean()
        errors = {}
        if self.start_date and self.start_date > timezone.localdate():
            errors["start_date"] = "تاريخ النشاط لا يكون في المستقبل؛ يُسجَّل النشاط بعد وقوعه."
        if self.end_date and self.start_date and self.end_date < self.start_date:
            errors["end_date"] = "تاريخ الانتهاء قبل تاريخ النشاط."
        if self.end_date and self.end_date > timezone.localdate():
            errors["end_date"] = "تاريخ الانتهاء لا يكون في المستقبل."
        if errors:
            raise ValidationError(errors)


class ActivityParticipant(TimeStampedModel):
    """مشاركة موظف في نشاط. الوحدة لقطة يوم النشاط، فلا تتغير التقارير بتنقّل الموظف لاحقاً."""

    class Role(models.TextChoices):
        ATTENDEE = "ATTENDEE", "حضور"
        SPEAKER = "SPEAKER", "محاضر / متحدث"
        TRAINER = "TRAINER", "مدرّب"
        ORGANIZER = "ORGANIZER", "منظِّم"
        PRESENTER = "PRESENTER", "مقدّم بحث / ورقة"
        OTHER = "OTHER", "أخرى"

    activity = models.ForeignKey(Activity, on_delete=models.PROTECT, related_name="participants")
    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="activity_participations")
    role = models.CharField("نوع المشاركة", max_length=16, choices=Role.choices, default=Role.ATTENDEE)
    unit_at_activity = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True,
                                         related_name="+", verbose_name="الوحدة يوم النشاط")

    class Meta:
        verbose_name = "مشاركة في نشاط"
        verbose_name_plural = "المشاركات في النشاطات"
        constraints = [
            models.UniqueConstraint(fields=["activity", "user"], name="activity_participant_once"),
            models.CheckConstraint(condition=Q(role__in=["ATTENDEE", "SPEAKER", "TRAINER", "ORGANIZER", "PRESENTER", "OTHER"]),
                                   name="activity_participant_role_valid"),
        ]


class ActivityAttachment(TimeStampedModel):
    """مستند إثبات المشاركة (شهادة، كتاب تكليف…). لا يُحذف من القاعدة إلا مع سجل تدقيق."""

    activity = models.ForeignKey(Activity, on_delete=models.PROTECT, related_name="attachments")
    file = models.FileField("الملف", upload_to=attachment_upload_to, storage=_private_storage, max_length=255)
    original_name = models.CharField("اسم الملف الأصلي", max_length=255)
    content_type = models.CharField("نوع الملف", max_length=100)
    size = models.PositiveBigIntegerField("الحجم")
    sha256 = models.CharField("البصمة", max_length=64, db_index=True)
    uploaded_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")

    class Meta:
        verbose_name = "مرفق نشاط"
        verbose_name_plural = "مرفقات النشاطات"
        constraints = [
            models.UniqueConstraint(fields=["activity", "sha256"], name="activity_attachment_once"),
            models.CheckConstraint(condition=Q(sha256__regex=r"^[0-9a-f]{64}$"), name="activity_attachment_sha256_hex"),
        ]
