from django.conf import settings
from django.db import models
from django.db.models import F, Q

from core.models import TimeStampedModel

from .storage import private_storage


class Hall(TimeStampedModel):
    """قاعة تُحجز. تُضاف من داخل النظام؛ مكانها (وحدتها) يحدد نطاق من يحجزها أو يديرها."""

    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم", max_length=150)
    name_en = models.CharField("الاسم بالإنكليزية", max_length=150, blank=True)
    number = models.CharField("رقم القاعة", max_length=30, blank=True)
    capacity = models.PositiveIntegerField("السعة", null=True, blank=True)
    organisation_unit = models.ForeignKey(
        "organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="halls", verbose_name="الوحدة المسؤولة",
    )
    # المسار الذي يمر به حجز هذه القاعة؛ يختاره مدير القاعات من المسارات المنشورة (يرسمها مدير النظام).
    workflow_code = models.SlugField("رمز مسار الحجز", max_length=50, blank=True)
    # مسار خاص بالتدريسيين (اختياري): فارغ ⇒ يمرّون بالمسار أعلاه مثل الجميع.
    teaching_workflow_code = models.SlugField("رمز مسار حجز التدريسيين", max_length=50, blank=True)
    # منصب مسؤول هذه القاعة (اختياري): تفتح له خطوة «المنصب الذي تسمّيه المعاملة» في مسار الحجز.
    manager_position = models.ForeignKey(
        "organisation.Position", on_delete=models.PROTECT, null=True, blank=True, related_name="managed_halls",
        verbose_name="مسؤول القاعة",
    )
    class Status(models.TextChoices):
        ACTIVE = "ACTIVE", "متاحة"
        UNAVAILABLE = "UNAVAILABLE", "غير متاحة"
        PAUSED = "PAUSED", "موقوفة مؤقتاً"
        MAINTENANCE = "MAINTENANCE", "صيانة"

    location = models.CharField("الموقع", max_length=200, blank=True)  # مثل: البناية الرئيسية، الطابق الثاني
    # حالة القاعة: غير «متاحة» = مغلقة في الفترة [status_from, status_until] (حدّ فارغ = بلا حد). الحجز فيها مرفوض.
    status = models.CharField("الحالة", max_length=12, choices=Status.choices, default=Status.ACTIVE)
    status_reason = models.CharField("سبب الإغلاق", max_length=300, blank=True)
    status_from = models.DateField("مغلقة من", null=True, blank=True)
    status_until = models.DateField("مغلقة إلى", null=True, blank=True)
    notes = models.TextField("ملاحظات", blank=True)
    is_active = models.BooleanField("فعّالة", default=True)

    class Meta:
        ordering = ["name_ar", "pk"]

    def __str__(self):
        return f"{self.name_ar} ({self.number})" if self.number else self.name_ar


class HallBooking(TimeStampedModel):
    """طلب حجز: موعد واحد أو موعد يتكرر أسبوعياً حتى تاريخ. الطلب كله يمر بالمسار مرة واحدة."""

    class Status(models.TextChoices):
        PENDING = "PENDING", "بانتظار الموافقة"
        APPROVED = "APPROVED", "مؤكد"
        REJECTED = "REJECTED", "مرفوض"
        CANCELLED = "CANCELLED", "ملغى"

    hall = models.ForeignKey(Hall, on_delete=models.PROTECT, related_name="bookings")
    requester = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="hall_bookings")
    # وحدة الحاجز (من انتماءاته): خطوات المسار من نوع «رئيس وحدة صاحب الطلب» تُفتح لها.
    organisation_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="+")
    purpose = models.CharField("الغرض", max_length=300)
    notes = models.TextField("ملاحظات", blank=True)
    date = models.DateField("التاريخ")
    start_time = models.TimeField("من")
    end_time = models.TimeField("إلى")
    repeat_weekly = models.BooleanField("يتكرر أسبوعياً", default=False)
    repeat_until = models.DateField("يتكرر حتى", null=True, blank=True)
    status = models.CharField(max_length=16, choices=Status.choices, default=Status.PENDING, editable=False)
    is_active = models.BooleanField(default=True, help_text="False: the booking no longer goes through a workflow.")
    decided_at = models.DateTimeField(null=True, blank=True, editable=False)

    class Meta:
        ordering = ["-date", "-start_time", "-pk"]
        constraints = [
            models.CheckConstraint(condition=Q(end_time__gt=F("start_time")), name="hall_booking_ends_after_it_starts"),
            models.CheckConstraint(condition=Q(repeat_weekly=False) | Q(repeat_until__isnull=False),
                                   name="hall_booking_repeat_has_an_end"),
        ]

    def __str__(self):
        return f"{self.hall} — {self.date} {self.start_time:%H:%M}-{self.end_time:%H:%M}"


class HallBookingSlot(models.Model):
    """موعد واحد من مواعيد الحجز. يحجز القاعة (holds) ما دام الطلب بانتظار الموافقة أو مؤكداً."""

    booking = models.ForeignKey(HallBooking, on_delete=models.CASCADE, related_name="slots")
    hall = models.ForeignKey(Hall, on_delete=models.PROTECT, related_name="slots")
    starts_at = models.DateTimeField()
    ends_at = models.DateTimeField()
    holds = models.BooleanField(default=True)

    class Meta:
        ordering = ["starts_at"]
        indexes = [models.Index(fields=["hall", "starts_at"])]
        constraints = [models.CheckConstraint(condition=Q(ends_at__gt=F("starts_at")), name="hall_slot_ends_after_it_starts")]


def _photo_upload_to(instance, filename):
    import uuid

    extension = {"image/png": "png", "image/webp": "webp"}.get(instance.content_type, "jpg")
    return f"{instance.hall_id}/{uuid.uuid4().hex}.{extension}"


def hall_closed_on(hall, day):
    """هل القاعة مغلقة في هذا اليوم؟"""
    if hall.status == Hall.Status.ACTIVE:
        return False
    return (hall.status_from is None or day >= hall.status_from) and (hall.status_until is None or day <= hall.status_until)


class HallPhoto(models.Model):
    """صورة للقاعة. يضيفها ويحذفها المدير العام فقط؛ وتُعرض عبر خدمة تفحص الصلاحية (لا رابط عام)."""

    hall = models.ForeignKey(Hall, on_delete=models.CASCADE, related_name="photos")
    image = models.FileField(upload_to=_photo_upload_to, storage=private_storage, max_length=255)
    content_type = models.CharField(max_length=20)
    order = models.PositiveSmallIntegerField(default=0)
    uploaded_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    created_at = models.DateTimeField(auto_now_add=True)

    class Meta:
        ordering = ["order", "pk"]
