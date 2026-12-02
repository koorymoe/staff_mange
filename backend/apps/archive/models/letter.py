from django.conf import settings
from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel

from .catalogue import Category, ConfidentialityLevel, ExternalParty, LetterType
from .choices import Direction
from .numbering import NumberingPolicy


RESTORABLE_STATES = ("REGISTERED",)


class ArchiveLetter(TimeStampedModel):

    class State(models.TextChoices):
        DRAFT = "DRAFT", "مسودة"
        REGISTERED = "REGISTERED", "مسجّل"
        ARCHIVED = "ARCHIVED", "مؤرشف"

    direction = models.CharField("الاتجاه", max_length=3, choices=Direction.choices)
    state = models.CharField("الحالة", max_length=16, choices=State.choices, default=State.DRAFT)
    registry_number = models.CharField("رقم التسجيل", max_length=64, null=True, blank=True)
    numbering_policy = models.ForeignKey(NumberingPolicy, on_delete=models.PROTECT, null=True, blank=True,
                                         related_name="letters", verbose_name="سياسة الترقيم المستخدمة")
    manual_number = models.BooleanField("رقم يدوي", default=False)
    external_reference = models.CharField("رقم الجهة الخارجية", max_length=100, blank=True)
    letter_date = models.DateField("تاريخ الكتاب", null=True, blank=True)
    received_or_issued_on = models.DateField("تاريخ الاستلام أو الإصدار", null=True, blank=True)
    party = models.ForeignKey(ExternalParty, on_delete=models.PROTECT, null=True, blank=True, related_name="letters",
                              verbose_name="الجهة الخارجية")
    letter_type = models.ForeignKey(LetterType, on_delete=models.PROTECT, null=True, blank=True,
                                    related_name="letters", verbose_name="النوع")
    category = models.ForeignKey(Category, on_delete=models.PROTECT, null=True, blank=True, related_name="letters",
                                 verbose_name="التصنيف")
    confidentiality = models.ForeignKey(ConfidentialityLevel, on_delete=models.PROTECT, related_name="letters",
                                        verbose_name="درجة السرية")
    subject = models.CharField("الموضوع", max_length=500)
    summary = models.TextField("الملخص", blank=True)
    organisation = models.ForeignKey("organisation.Organisation", on_delete=models.PROTECT, related_name="+",
                                     verbose_name="المؤسسة")
    owning_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, null=True,
                                    blank=True, related_name="+", verbose_name="الوحدة المالكة")
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+",
                                   verbose_name="أنشأه")
    registered_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                      related_name="+", verbose_name="سجّله")
    registered_at = models.DateTimeField("سُجّل في", null=True, blank=True)
    archived_at = models.DateTimeField("أُرشف في", null=True, blank=True)
    archived_from_state = models.CharField("الحالة قبل الأرشفة", max_length=16, choices=State.choices, null=True,
                                           blank=True)
    archived_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                    related_name="+", verbose_name="أرشفه")
    client_request_id = models.UUIDField("معرّف الطلب", null=True, blank=True, unique=True)
    # --- تتبّع المعاملة (الوارد فقط) ---
    tracking = models.CharField("مسار المعاملة", max_length=16, null=True, blank=True,
                                choices=[("NEW", "جديد"), ("REFERRED", "محال"), ("IN_PROGRESS", "قيد التنفيذ"),
                                         ("ANSWERED", "تمت الإجابة"), ("CLOSED", "مغلق")])
    reply_letter = models.ForeignKey("self", on_delete=models.PROTECT, null=True, blank=True, related_name="replies_to",
                                     verbose_name="كتاب الرد")
    due_date = models.DateField("موعد إنجاز المعاملة", null=True, blank=True)
    urgent = models.BooleanField("عاجل", default=False)
    restricted = models.BooleanField("محدود الاطلاع", default=False,
                                     help_text="لا يراه إلا منشئه ومسجّله وأطراف إحالاته ومن في قائمة الاطلاع، حتى لو ملك غيرهم العرض.")
    disposed_at = models.DateTimeField("أُتلف في", null=True, blank=True)
    body = models.TextField("نص الكتاب", blank=True,
                            help_text="للصادر المنشأ من قالب. يقبل الحقول {{number}} {{date}} {{party}} {{subject}} {{signatory}} {{signatory_title}}.")
    signatory = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                  verbose_name="المخوّل بالتوقيع")
    signatory_title = models.CharField("صفة الموقّع", max_length=150, blank=True)
    legal_hold = models.BooleanField("تجميد قانوني", default=False, help_text="قضية أو تدقيق مفتوح: يوقف الإتلاف حتى يُرفع.")
    hold_reason = models.TextField("سبب التجميد", blank=True)
    # نص البحث: الموضوع والملخص والأرقام والجهة ونص المرفقات، بعد توحيد الحروف العربية. يُحدَّث من الخدمات فقط.
    search_text = models.TextField("نص البحث", blank=True, editable=False)
    tracking_closed_at = models.DateTimeField("أُغلقت المعاملة في", null=True, blank=True)
    tracking_closed_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                                           related_name="+", verbose_name="أغلق المعاملة")

    class Meta:
        verbose_name = "كتاب مؤرشف"
        verbose_name_plural = "الكتب المؤرشفة"
        ordering = ["-registered_at", "-pk"]
        indexes = [
            models.Index(fields=["direction", "state"], name="archive_letter_dir_state_idx"),
            models.Index(fields=["letter_date"], name="archive_letter_date_idx"),
            models.Index(fields=["external_reference"], name="archive_letter_extref_idx"),
        ]
        constraints = [
            models.UniqueConstraint(fields=["direction", "registry_number"],
                                    condition=Q(registry_number__isnull=False),
                                    name="archive_letter_unique_number"),
            models.CheckConstraint(
                condition=(
                    Q(state="DRAFT", registry_number__isnull=True, registered_at__isnull=True,
                      numbering_policy__isnull=True)
                    | (~Q(state="DRAFT") & Q(registry_number__isnull=False, registered_at__isnull=False,
                                             registered_by__isnull=False))
                ),
                name="archive_letter_number_matches_state",
            ),
            models.CheckConstraint(
                condition=Q(manual_number=True) | Q(state="DRAFT") | Q(numbering_policy__isnull=False),
                name="archive_letter_auto_number_has_policy",
            ),
            models.CheckConstraint(
                condition=(Q(state="ARCHIVED") & Q(archived_at__isnull=False, archived_by__isnull=False,
                                                   archived_from_state__isnull=False,
                                                   archived_from_state__in=RESTORABLE_STATES))
                | (~Q(state="ARCHIVED") & Q(archived_at__isnull=True, archived_by__isnull=True,
                                            archived_from_state__isnull=True)),
                name="archive_letter_archive_record_matches_state",
            ),
            models.CheckConstraint(condition=~Q(registry_number=""), name="archive_letter_number_not_blank"),
            models.CheckConstraint(
                condition=(Q(tracking="CLOSED") & Q(tracking_closed_at__isnull=False, tracking_closed_by__isnull=False))
                | (~Q(tracking="CLOSED") & Q(tracking_closed_at__isnull=True, tracking_closed_by__isnull=True))
                | Q(tracking__isnull=True, tracking_closed_at__isnull=True, tracking_closed_by__isnull=True),
                name="archive_letter_tracking_closed_matches",
            ),
            models.CheckConstraint(condition=Q(tracking__isnull=True) | Q(direction="IN"),
                                   name="archive_letter_tracking_incoming_only"),
            models.CheckConstraint(condition=~Q(reply_letter=models.F("id")), name="archive_letter_reply_not_self"),
        ]

    def __str__(self):
        return self.registry_number or f"مسودة #{self.pk}"

    def save(self, *args, **kwargs):
        from ..services.rich_text import clean  # النص المنسّق يُنظَّف في كل مسار حفظ

        self.body = clean(self.body)
        super().save(*args, **kwargs)

    def clean(self):
        super().clean()
        if self.owning_unit_id and self.organisation_id:
            unit_organisation = self.owning_unit.structure_version.organisation_id
            if unit_organisation != self.organisation_id:
                raise ValidationError({"owning_unit": "الوحدة المالكة لا تتبع المؤسسة نفسها."})
        if self.letter_type_id and self.letter_type.applies_to not in ("BOTH", self.direction):
            raise ValidationError({"letter_type": "نوع الكتاب لا ينطبق على هذا الاتجاه."})


class ArchiveEventQuerySet(models.QuerySet):
    def update(self, **kwargs):
        raise ValueError("سجل أحداث الأرشفة لا يُعدَّل.")

    def delete(self):
        raise ValueError("سجل أحداث الأرشفة لا يُحذف.")


class ArchiveEvent(models.Model):

    class Kind(models.TextChoices):
        DRAFTED = "DRAFTED", "إنشاء مسودة"
        REGISTERED = "REGISTERED", "تسجيل وإصدار رقم"
        CHANGED = "CHANGED", "تعديل"
        ARCHIVED = "ARCHIVED", "أرشفة"
        RESTORED = "RESTORED", "استرجاع"
        FILE_ADDED = "FILE_ADDED", "إضافة مرفق"
        FILE_REPLACED = "FILE_REPLACED", "استبدال مرفق"
        VIEWED = "VIEWED", "اطلاع"
        DOWNLOADED = "DOWNLOADED", "تنزيل مرفق"
        REFERRED = "REFERRED", "إحالة"
        ACKNOWLEDGED = "ACKNOWLEDGED", "استلام الإحالة"
        ANSWERED = "ANSWERED", "إجابة الإحالة"
        WITHDRAWN = "WITHDRAWN", "سحب إحالة"
        REPLIED = "REPLIED", "إصدار الرد"
        CLOSED = "CLOSED", "إغلاق المعاملة"
        REOPENED = "REOPENED", "إعادة فتح المعاملة"
        DEADLINE = "DEADLINE", "تحديد الموعد"
        PRINTED = "PRINTED", "طباعة"
        RESTRICTED = "RESTRICTED", "تغيير محدودية الاطلاع"
        ACCESS = "ACCESS", "تعديل قائمة الاطلاع"
        DISPOSED = "DISPOSED", "إتلاف نظامي"
        HOLD = "HOLD", "تجميد قانوني"
        LINKED = "LINKED", "ربط كتاب"
        UNLINKED = "UNLINKED", "فك ربط كتاب"
        DUPLICATE = "DUPLICATE", "تسجيل رغم التطابق"
        ESCALATED = "ESCALATED", "رفع إلى المسؤول الأعلى"

    letter = models.ForeignKey(ArchiveLetter, on_delete=models.PROTECT, related_name="events")
    kind = models.CharField("الحدث", max_length=16, choices=Kind.choices)
    actor = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True,
                              related_name="+")
    details = models.JSONField("التفاصيل", default=dict, blank=True)
    created_at = models.DateTimeField("الوقت", auto_now_add=True)

    objects = ArchiveEventQuerySet.as_manager()

    class Meta:
        verbose_name = "حدث أرشفة"
        verbose_name_plural = "أحداث الأرشفة"
        ordering = ["created_at", "pk"]

    def __str__(self):
        return f"{self.letter} · {self.get_kind_display()}"

    def save(self, *args, **kwargs):
        if self.pk is not None:
            raise ValueError("سجل أحداث الأرشفة لا يُعدَّل.")
        super().save(*args, **kwargs)

    def delete(self, *args, **kwargs):
        raise ValueError("سجل أحداث الأرشفة لا يُحذف.")
