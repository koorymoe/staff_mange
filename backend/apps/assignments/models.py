"""التكليفات: مهمة يكلِّف بها شخصٌ موظفاً أو أكثر، بموعد وأولوية ومراجعة اختيارية.

مصدر الحقيقة:
- Assignment.status: جديدة ← قيد التنفيذ ← بانتظار المراجعة ← منجزة؛ والإرجاع من المراجعة إلى التنفيذ؛ والإلغاء بسبب.
- «متأخرة» لا تُخزَّن: الموعد قبل اليوم (بتوقيت بغداد) والحالة غير منتهية.
- AssignmentEvent: سجل الأحداث والتعليقات بالترتيب؛ ويُكتب معه سجل التدقيق العام.
لا حذف لشيء: الإلغاء بسبب، والملغاة تبقى ظاهرة لمن يحق له.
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

    return f"assignments/{timezone.now():%Y/%m}/{uuid.uuid4().hex}{Path(filename).suffix.lower()}"


def _private_storage():
    from apps.hr.storage import private_storage

    return private_storage()


class AssignmentCategory(TimeStampedModel):
    """تصنيف أنواع المهام (إدارية، موارد بشرية، أكاديمية…) يُعرض تبويباً. يضيفه ويعدّله مدير الأنواع؛ لا يُحذف بل يُعطَّل."""

    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم بالعربية", max_length=150)
    name_en = models.CharField("الاسم بالإنجليزية", max_length=150, blank=True)
    sort_order = models.PositiveSmallIntegerField("الترتيب", default=0)
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "تصنيف أنواع المهام"
        verbose_name_plural = "تصنيفات أنواع المهام"
        ordering = ["sort_order", "pk"]

    def __str__(self):
        return self.name_ar


class AssignmentType(TimeStampedModel):
    """نوع التكليف وسياسته: هل يحتاج مراجعة قبل اعتباره منجزاً. لا يُحذف؛ يُعطَّل."""

    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم بالعربية", max_length=150)
    name_en = models.CharField("الاسم بالإنجليزية", max_length=150, blank=True)
    category = models.ForeignKey(AssignmentCategory, on_delete=models.PROTECT, null=True, blank=True, related_name="types",
                                 verbose_name="التصنيف")
    requires_review = models.BooleanField("يحتاج مراجعة قبل الإنجاز", default=True)
    requires_attachment = models.BooleanField("يتطلب مستنداً عند التسليم", default=False)
    # الاعتماد حسب التسلسل الإداري: كم مستوى رئاسة فوق الوحدة يعتمد بالترتيب (0 = مراجع واحد كالمعتاد).
    # مثال 3: رئيس الوحدة ← رئيس الوحدة الأعلى (المعاون) ← رئيس الكلية (العميد).
    approval_levels = models.PositiveSmallIntegerField("مستويات الاعتماد الإداري", default=0)
    sort_order = models.PositiveSmallIntegerField("الترتيب", default=0)
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "نوع تكليف"
        verbose_name_plural = "أنواع التكليفات"
        ordering = ["sort_order", "pk"]

    def __str__(self):
        return self.name_ar


class Assignment(TimeStampedModel):
    class Status(models.TextChoices):
        DRAFT = "DRAFT", "مسودة"
        NEW = "NEW", "مسندة"
        ACKNOWLEDGED = "ACKNOWLEDGED", "تم الاطلاع"
        IN_PROGRESS = "IN_PROGRESS", "قيد التنفيذ"
        ON_HOLD = "ON_HOLD", "متوقفة مؤقتاً"
        IN_REVIEW = "IN_REVIEW", "بانتظار المراجعة"
        RETURNED = "RETURNED", "مُعادة للاستكمال"
        DONE = "DONE", "مكتملة"
        CANCELLED = "CANCELLED", "ملغاة"

    class Priority(models.TextChoices):
        LOW = "LOW", "منخفضة"
        NORMAL = "NORMAL", "عادية"
        HIGH = "HIGH", "عالية"
        URGENT = "URGENT", "عاجلة"

    class Kind(models.TextChoices):
        ASSIGNED = "ASSIGNED", "تكليف إداري"
        PERSONAL = "PERSONAL", "مهمة شخصية"

    # المفتوحة (أُسندت ولم تُغلق) — المسودة ليست منها: لم تُرسل لأحد بعد، فلا تأخر ولا تذكير.
    OPEN = (Status.NEW, Status.ACKNOWLEDGED, Status.IN_PROGRESS, Status.ON_HOLD, Status.IN_REVIEW, Status.RETURNED)
    # يعمل عليها المسؤول: تحديث التقدم، والتسليم، والإيقاف المؤقت، وطلب التمديد.
    WORKING = (Status.NEW, Status.ACKNOWLEDGED, Status.IN_PROGRESS, Status.RETURNED)

    assignment_type = models.ForeignKey(AssignmentType, on_delete=models.PROTECT, null=True, blank=True,
                                        related_name="assignments", verbose_name="النوع")
    title = models.CharField("العنوان", max_length=300)
    description = models.TextField("التفاصيل", blank=True)
    # الشخصية: ينشئها الموظف لنفسه؛ لا مراجعة إدارية، ولا تظهر لغيره في قوائم الوحدة والتقارير.
    kind = models.CharField("نوع الإسناد", max_length=10, choices=Kind.choices, default=Kind.ASSIGNED, db_index=True)
    # مهمة إلى وحدة: يُسند تنفيذها لرئيس الوحدة (مسؤولها الرئيسي)، وتبقى منسوبة للوحدة.
    target_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True,
                                    related_name="+", verbose_name="الوحدة المكلَّفة")
    # المهمة المتكررة: كل دورة نسخة مستقلة، ومفتاح الدورة يمنع إنشاءها مرتين.
    recurrence = models.ForeignKey("assignments.AssignmentRecurrence", on_delete=models.PROTECT, null=True, blank=True,
                                   related_name="instances", verbose_name="القاعدة المتكررة")
    cycle_key = models.CharField("الدورة", max_length=20, blank=True)
    # ترتيب المرحلة داخل مهمة موزعة على مراحل: لا تبدأ مرحلة قبل إنجاز التي قبلها.
    stage_order = models.PositiveSmallIntegerField("ترتيب المرحلة", null=True, blank=True)
    priority = models.CharField("الأولوية", max_length=8, choices=Priority.choices, default=Priority.NORMAL)
    status = models.CharField("الحالة", max_length=16, choices=Status.choices, default=Status.NEW, db_index=True)
    unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="+",
                             verbose_name="الوحدة المالكة")
    created_by = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="+", verbose_name="المكلِّف")
    reviewer = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                 verbose_name="المراجع", help_text="فارغ: المكلِّف نفسه.")
    parent = models.ForeignKey("self", on_delete=models.PROTECT, null=True, blank=True, related_name="subtasks",
                               verbose_name="المهمة الأم")
    start_date = models.DateField("تاريخ البدء", null=True, blank=True)
    due_date = models.DateField("الموعد النهائي", null=True, blank=True, db_index=True)
    progress = models.PositiveSmallIntegerField("نسبة الإنجاز", default=0)
    # تاريخ الإسناد: لحظة الإرسال للمسؤول (لا إنشاء المسودة)؛ بداية شريط الوقت.
    assigned_at = models.DateTimeField("أُسندت في", null=True, blank=True)
    hold_reason = models.CharField("سبب التوقف", max_length=500, blank=True)
    # الزمن الفعلي: البدء الفعلي، والمدة المتوقعة، ووقت التوقف المتراكم.
    started_at = models.DateTimeField("البدء الفعلي", null=True, blank=True)
    estimated_hours = models.DecimalField("مدة الإنجاز المتوقعة (ساعات)", max_digits=6, decimal_places=1, null=True, blank=True)
    held_at = models.DateTimeField("بداية التوقف الحالي", null=True, blank=True)
    paused_seconds = models.PositiveIntegerField("مجموع وقت التوقف (ثوانٍ)", default=0)
    # الموعد المحتسب للتأخير: الموعد النهائي، مضافاً إليه أيام التوقف إن كانت السياسة تستثنيها (AssignmentSettings).
    effective_due = models.DateField("الموعد المحتسب", null=True, blank=True, db_index=True, editable=False)
    submitted_at = models.DateTimeField("سُلّمت في", null=True, blank=True)
    completed_at = models.DateTimeField("أُنجزت في", null=True, blank=True)
    cancelled_at = models.DateTimeField("أُلغيت في", null=True, blank=True)
    cancel_reason = models.CharField("سبب الإلغاء", max_length=500, blank=True)

    class Meta:
        verbose_name = "تكليف"
        verbose_name_plural = "التكليفات"
        ordering = ["-pk"]
        constraints = [
            models.CheckConstraint(condition=Q(status__in=["DRAFT", "NEW", "ACKNOWLEDGED", "IN_PROGRESS", "ON_HOLD", "IN_REVIEW",
                                                           "RETURNED", "DONE", "CANCELLED"]),
                                   name="assignment_status_valid_v2"),
            models.CheckConstraint(condition=(Q(status="ON_HOLD") & ~Q(hold_reason="")) | (~Q(status="ON_HOLD") & Q(hold_reason="")),
                                   name="assignment_hold_has_reason"),
            models.CheckConstraint(condition=Q(status="DRAFT") | Q(assigned_at__isnull=False), name="assignment_sent_has_time"),
            models.CheckConstraint(condition=Q(estimated_hours__isnull=True) | Q(estimated_hours__gt=0), name="assignment_estimate_positive"),
            models.CheckConstraint(condition=Q(status="ON_HOLD") | Q(held_at__isnull=True), name="assignment_held_only_on_hold"),
            models.CheckConstraint(condition=Q(priority__in=["LOW", "NORMAL", "HIGH", "URGENT"]), name="assignment_priority_valid"),
            models.CheckConstraint(condition=Q(progress__lte=100), name="assignment_progress_max"),
            models.CheckConstraint(condition=Q(due_date__isnull=True) | Q(start_date__isnull=True) | Q(due_date__gte=models.F("start_date")),
                                   name="assignment_due_after_start"),
            models.CheckConstraint(condition=~Q(parent=models.F("id")), name="assignment_not_its_own_parent"),
            models.CheckConstraint(condition=(Q(status="CANCELLED", cancelled_at__isnull=False) & ~Q(cancel_reason=""))
                                   | (~Q(status="CANCELLED") & Q(cancelled_at__isnull=True, cancel_reason="")),
                                   name="assignment_cancellation_consistent"),
            models.CheckConstraint(condition=~Q(status="DONE") | Q(completed_at__isnull=False), name="assignment_done_has_time"),
            models.CheckConstraint(condition=Q(kind__in=["ASSIGNED", "PERSONAL"]), name="assignment_kind_valid"),
            models.UniqueConstraint(fields=["recurrence", "cycle_key"], condition=Q(recurrence__isnull=False), name="assignment_cycle_once"),
            models.CheckConstraint(condition=Q(stage_order__isnull=True) | Q(parent__isnull=False), name="assignment_stage_has_parent"),
            models.UniqueConstraint(fields=["parent", "stage_order"], condition=Q(stage_order__isnull=False),
                                    name="assignment_stage_once"),
        ]
        indexes = [models.Index(fields=["status", "due_date"], name="assignment_status_due_idx")]

    def __str__(self):
        return self.title

    @property
    def is_open(self):
        return self.status in self.OPEN

    @property
    def paused_days(self):
        """أيام التوقف الكاملة (المكتملة فقط، والجارية حتى الآن)."""
        seconds = self.paused_seconds + (int((timezone.now() - self.held_at).total_seconds()) if self.held_at else 0)
        return seconds // 86400

    def compute_effective_due(self, exclude_hold=None):
        if self.due_date is None:
            return None
        if exclude_hold is None:
            exclude_hold = AssignmentSettings.current().exclude_hold_from_delay
        import datetime

        return self.due_date + datetime.timedelta(days=self.paused_seconds // 86400) if exclude_hold else self.due_date

    def save(self, *args, **kwargs):
        self.effective_due = self.compute_effective_due()
        fields = kwargs.get("update_fields")
        if fields is not None and "effective_due" not in fields:
            kwargs["update_fields"] = [*fields, "effective_due"]
        super().save(*args, **kwargs)

    @property
    def overdue(self):
        due = self.effective_due or self.due_date
        return bool(self.is_open and due and due < timezone.localdate())

    SOON_DAYS = 2

    @property
    def timing(self):
        """مؤشر الوقت مستقل عن حالة العمل: none (بلا موعد)، on_time، due_soon، overdue، done_on_time، done_late."""
        due = self.effective_due or self.due_date
        if not due or self.status in (self.Status.DRAFT, self.Status.CANCELLED):
            return "none"
        if self.status == self.Status.DONE:
            done = timezone.localtime(self.completed_at).date() if self.completed_at else timezone.localdate()
            return "done_late" if done > due else "done_on_time"
        left = (due - timezone.localdate()).days
        soon = AssignmentSettings.current().reminder_days_before or self.SOON_DAYS
        return "overdue" if left < 0 else "due_soon" if left <= soon else "on_time"

    def clean(self):
        super().clean()
        if self.parent_id and Assignment.objects.filter(pk=self.parent_id, parent__isnull=False).exists():
            raise ValidationError({"parent": "المهام الفرعية بمستوى واحد فقط."})


class AssignmentMember(TimeStampedModel):
    """المسؤولون عن التنفيذ والمتابِعون (اطلاع فقط)."""

    class Role(models.TextChoices):
        ASSIGNEE = "ASSIGNEE", "مسؤول عن التنفيذ"
        WATCHER = "WATCHER", "متابِع"

    assignment = models.ForeignKey(Assignment, on_delete=models.PROTECT, related_name="members")
    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="assignment_memberships")
    role = models.CharField("الدور", max_length=12, choices=Role.choices, default=Role.ASSIGNEE)
    # المهمة المشتركة: مسؤول رئيسي واحد، ولكل مشارك جزؤه وموعده.
    is_lead = models.BooleanField("المسؤول الرئيسي", default=False)
    part = models.CharField("الجزء المكلَّف به", max_length=300, blank=True)
    due_date = models.DateField("موعد الجزء", null=True, blank=True)

    class Meta:
        verbose_name = "عضو تكليف"
        verbose_name_plural = "أعضاء التكليفات"
        constraints = [
            models.UniqueConstraint(fields=["assignment", "user"], name="assignment_member_once"),
            models.CheckConstraint(condition=Q(role__in=["ASSIGNEE", "WATCHER"]), name="assignment_member_role_valid"),
            models.UniqueConstraint(fields=["assignment"], condition=Q(is_lead=True), name="assignment_one_lead"),
            models.CheckConstraint(condition=Q(is_lead=False) | Q(role="ASSIGNEE"), name="assignment_lead_is_assignee"),
        ]


class AssignmentEvent(TimeStampedModel):
    """سجل الأحداث والتعليقات. لا يُعدَّل ولا يُحذف."""

    class Kind(models.TextChoices):
        CREATED = "CREATED", "أُنشئت"
        STARTED = "STARTED", "بدأ التنفيذ"
        PROGRESS = "PROGRESS", "تحديث الإنجاز"
        SUBMITTED = "SUBMITTED", "سُلّمت للمراجعة"
        RETURNED = "RETURNED", "أُرجعت للتعديل"
        APPROVED = "APPROVED", "اعتُمدت منجزة"
        COMPLETED = "COMPLETED", "أُنجزت"
        EDITED = "EDITED", "عُدّلت"
        CANCELLED = "CANCELLED", "أُلغيت"
        COMMENT = "COMMENT", "تعليق"
        SENT = "SENT", "أُرسلت للمسؤول"
        CLARIFY_ASK = "CLARIFY_ASK", "طلب توضيح"
        CLARIFY_ANS = "CLARIFY_ANS", "قدّم توضيحاً"
        ENDORSED = "ENDORSED", "اعتمد مستواه"
        HELD = "HELD", "أُوقفت مؤقتاً"
        RESUMED = "RESUMED", "استُؤنفت"
        ATTACHMENT = "ATTACHMENT", "مرفق"
        # الاستلام وطلب التمديد: أحداث في السجل نفسه (لا حالة مستقلة)، فالسجل هو مصدر الحقيقة.
        ACKNOWLEDGED = "ACKNOWLEDGED", "أكّد الاستلام"
        REASSIGNED = "REASSIGNED", "تغيّر المسؤول"
        EXT_REQUEST = "EXT_REQUEST", "طلب تمديد"
        EXT_APPROVED = "EXT_APPROVED", "قُبل التمديد"
        EXT_REJECTED = "EXT_REJECTED", "رُفض التمديد"

    assignment = models.ForeignKey(Assignment, on_delete=models.PROTECT, related_name="events")
    actor = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    kind = models.CharField("النوع", max_length=12, choices=Kind.choices)
    note = models.TextField("النص", blank=True)
    data = models.JSONField("التفاصيل", default=dict, blank=True)

    class Meta:
        verbose_name = "حدث تكليف"
        verbose_name_plural = "أحداث التكليفات"
        ordering = ["created_at", "pk"]


class AssignmentAttachment(TimeStampedModel):
    assignment = models.ForeignKey(Assignment, on_delete=models.PROTECT, related_name="attachments")
    file = models.FileField("الملف", upload_to=attachment_upload_to, storage=_private_storage, max_length=255)
    original_name = models.CharField("اسم الملف الأصلي", max_length=255)
    content_type = models.CharField("نوع الملف", max_length=100)
    size = models.PositiveBigIntegerField("الحجم")
    sha256 = models.CharField("البصمة", max_length=64)
    uploaded_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")

    class Meta:
        verbose_name = "مرفق تكليف"
        verbose_name_plural = "مرفقات التكليفات"
        constraints = [models.UniqueConstraint(fields=["assignment", "sha256"], name="assignment_attachment_once")]


class AssignmentSettings(models.Model):
    """إعدادات التنبيه والتصعيد وسياسة التوقف (سجل واحد). يعدّلها من يملك assignments.manage_assignmenttype (نطاق عام).

    التصعيد معطَّل افتراضياً: لا يُرسل كل تأخير إلى المسؤول الأعلى، بل ما تحدده هذه الإعدادات فقط."""

    reminder_days_before = models.PositiveSmallIntegerField("التذكير قبل الموعد بـ (أيام)", default=1)
    notify_on_due_day = models.BooleanField("تنبيه يوم الموعد دون تسليم", default=True)
    notify_creator_when_late = models.BooleanField("إشعار المكلِّف عند التأخر", default=True)
    escalation_enabled = models.BooleanField("التصعيد إلى المسؤول الأعلى", default=False)
    escalate_after_days = models.PositiveSmallIntegerField("التصعيد بعد تأخر (أيام)", default=3)
    escalation_min_priority = models.CharField("أدنى أولوية تُصعَّد", max_length=8, default="NORMAL",
                                               choices=[("LOW", "منخفضة"), ("NORMAL", "عادية"), ("HIGH", "عالية"), ("URGENT", "عاجلة")])
    exclude_hold_from_delay = models.BooleanField("استثناء وقت التوقف المؤقت من التأخير", default=False)
    updated_at = models.DateTimeField(auto_now=True)

    class Meta:
        verbose_name = "إعدادات التكليفات"
        verbose_name_plural = "إعدادات التكليفات"
        constraints = [
            models.CheckConstraint(condition=Q(reminder_days_before__lte=30), name="assignment_settings_reminder_range"),
            models.CheckConstraint(condition=Q(escalate_after_days__gte=1, escalate_after_days__lte=90), name="assignment_settings_escalate_range"),
            models.CheckConstraint(condition=Q(escalation_min_priority__in=["LOW", "NORMAL", "HIGH", "URGENT"]),
                                   name="assignment_settings_priority_valid"),
        ]

    @classmethod
    def current(cls):
        """السجل الوحيد؛ القيم الافتراضية إن لم يُحفظ بعد (لا يُنشأ عند القراءة)."""
        return cls.objects.order_by("pk").first() or cls()


class AssignmentTemplate(TimeStampedModel):
    """قالب مهمة جاهزة (تقرير شهري، جرد سنوي…): العنوان والتفاصيل والنوع والأولوية والمدة الافتراضية والخطوات بمددها.
    يديره صاحب إدارة التكليفات بنطاق عام، ويستخدمه كل من ينشئ مهمة. لا يُحذف؛ يُعطَّل."""

    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("اسم القالب", max_length=150)
    name_en = models.CharField("الاسم بالإنجليزية", max_length=150, blank=True)
    assignment_type = models.ForeignKey(AssignmentType, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                        verbose_name="النوع")
    title = models.CharField("عنوان المهمة", max_length=300)
    description = models.TextField("التفاصيل", blank=True)
    priority = models.CharField("الأولوية", max_length=8, default="NORMAL",
                                choices=[("LOW", "منخفضة"), ("NORMAL", "عادية"), ("HIGH", "عالية"), ("URGENT", "عاجلة")])
    duration_days = models.PositiveSmallIntegerField("المدة الافتراضية (أيام)", null=True, blank=True)
    estimated_hours = models.DecimalField("المدة المتوقعة (ساعات)", max_digits=6, decimal_places=1, null=True, blank=True)
    steps = models.JSONField("الخطوات", default=list, blank=True, help_text='[{"title": "...", "days": 2}]')
    is_active = models.BooleanField("فعّال", default=True)

    class Meta:
        verbose_name = "قالب مهمة"
        verbose_name_plural = "قوالب المهام"
        ordering = ["name_ar", "pk"]
        constraints = [models.CheckConstraint(condition=Q(priority__in=["LOW", "NORMAL", "HIGH", "URGENT"]), name="assignment_template_priority")]

    def __str__(self):
        return self.name_ar


class AssignmentRecurrence(TimeStampedModel):
    """مهمة متكررة: قالب يُنشأ منه تكليف مستقل في كل دورة (أسبوعية، شهرية، سنوية) لمسؤولين محددين."""

    class Frequency(models.TextChoices):
        WEEKLY = "WEEKLY", "أسبوعية"
        MONTHLY = "MONTHLY", "شهرية"
        YEARLY = "YEARLY", "سنوية"

    template = models.ForeignKey(AssignmentTemplate, on_delete=models.PROTECT, related_name="recurrences", verbose_name="القالب")
    unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="+", verbose_name="الوحدة")
    created_by = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="+", verbose_name="المكلِّف")
    assignee_ids = models.JSONField("المسؤولون", default=list)
    reviewer = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                 verbose_name="المراجع")
    frequency = models.CharField("التكرار", max_length=8, choices=Frequency.choices)
    next_run = models.DateField("الدورة القادمة")
    ends_on = models.DateField("ينتهي في", null=True, blank=True)
    is_active = models.BooleanField("فعّالة", default=True)
    paused_reason = models.CharField("سبب الإيقاف", max_length=300, blank=True)

    class Meta:
        verbose_name = "مهمة متكررة"
        verbose_name_plural = "المهام المتكررة"
        ordering = ["next_run", "pk"]
        constraints = [
            models.CheckConstraint(condition=Q(frequency__in=["WEEKLY", "MONTHLY", "YEARLY"]), name="assignment_recurrence_frequency"),
            models.CheckConstraint(condition=Q(ends_on__isnull=True) | Q(ends_on__gte=models.F("next_run")), name="assignment_recurrence_ends_after"),
        ]


class AssignmentApproval(TimeStampedModel):
    """مستوى في سلسلة الاعتماد الإداري لتسليم معيّن (round): يعتمد كل مستوى بالترتيب، والأخير يُغلق المهمة."""

    class Status(models.TextChoices):
        PENDING = "PENDING", "بانتظار الاعتماد"
        APPROVED = "APPROVED", "اعتمد"
        RETURNED = "RETURNED", "أرجع"
        SKIPPED = "SKIPPED", "لم يصل إليه"

    assignment = models.ForeignKey(Assignment, on_delete=models.PROTECT, related_name="approvals")
    round = models.PositiveSmallIntegerField("رقم التسليم")
    level = models.PositiveSmallIntegerField("المستوى")
    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    status = models.CharField("الحالة", max_length=10, choices=Status.choices, default=Status.PENDING)
    decided_at = models.DateTimeField(null=True, blank=True)
    note = models.TextField(blank=True)

    class Meta:
        verbose_name = "مستوى اعتماد"
        verbose_name_plural = "سلاسل الاعتماد"
        ordering = ["round", "level"]
        constraints = [
            models.UniqueConstraint(fields=["assignment", "round", "level"], name="assignment_approval_level_once"),
            models.CheckConstraint(condition=Q(status__in=["PENDING", "APPROVED", "RETURNED", "SKIPPED"]), name="assignment_approval_status"),
        ]


class AssignmentLink(TimeStampedModel):
    """مرجع من التكليف إلى معاملة قائمة في تطبيق آخر (بلا نسخ لبياناتها). العرض يُفحص بصلاحيات ذلك التطبيق."""

    class Kind(models.TextChoices):
        CORRESPONDENCE = "CORRESPONDENCE", "مخاطبة"
        REQUEST = "REQUEST", "طلب إداري"
        DOCUMENT = "DOCUMENT", "وثيقة"
        ARCHIVE = "ARCHIVE", "كتاب أرشيف"

    assignment = models.ForeignKey(Assignment, on_delete=models.PROTECT, related_name="links")
    kind = models.CharField("النوع", max_length=16, choices=Kind.choices)
    object_id = models.PositiveBigIntegerField("المعرّف")
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")

    class Meta:
        verbose_name = "ربط تكليف"
        verbose_name_plural = "روابط التكليفات"
        constraints = [
            models.UniqueConstraint(fields=["assignment", "kind", "object_id"], name="assignment_link_once"),
            models.CheckConstraint(condition=Q(kind__in=["CORRESPONDENCE", "REQUEST", "DOCUMENT", "ARCHIVE"]), name="assignment_link_kind"),
        ]
