"""نماذج الإجازات.

المبادئ:
- النوع (LeaveType) يصف «كيف» تُحسب الإجازة وتُعالَج، لا «كم»: لا أعداد أيام ولا أرصدة فيه.
- كل قيمة عددية أو حكم (الاستحقاق السنوي، الحدود، الترحيل، الإشعار المسبق…) قاعدة (LeaveRule) لها سند ونطاق وسريان
  وحالة. القاعدة المعتمدة لا تُعدَّل؛ التغيير قاعدة جديدة تحل محلها، فيبقى أثر القديمة لما طُبّقت عليه.
- لا قاعدة معتمدة = لا احتساب. لا قيم افتراضية مخترعة.
- الرصيد سجل حركات لا يُعدَّل ولا يُحذف (LedgerEntry)، والرصيد مجموعها.
- الطلب يحفظ لقطة القواعد التي طُبّقت عند تقديمه، فلا يغيّره تعديل لاحق.
"""

from decimal import Decimal

from django.conf import settings
from django.db import models
from django.db.models import F, Q

from apps.hr.storage import private_storage
from core.models import TimeStampedModel

ZERO = Decimal("0")


# --- نوع الإجازة ---

class LeaveType(TimeStampedModel):

    class Unit(models.TextChoices):
        DAY = "DAY", "أيام"
        HOUR = "HOUR", "ساعات"

    code = models.SlugField("الرمز", max_length=50, unique=True)
    name_ar = models.CharField("الاسم بالعربية", max_length=150)
    name_en = models.CharField("الاسم بالإنكليزية", max_length=150, blank=True)
    description = models.TextField("الوصف", blank=True)
    is_active = models.BooleanField("فعّال", default=True)
    unit = models.CharField("وحدة المدة", max_length=8, choices=Unit.choices, default=Unit.DAY)
    allows_half_day = models.BooleanField("يسمح بنصف يوم", default=False)
    has_balance = models.BooleanField("له رصيد", default=False,
                                      help_text="يُتابَع له رصيد (افتتاحي واستحقاق وترحيل). بلا رصيد: يُقدَّم ضمن حدود القواعد فقط.")
    deducts = models.BooleanField("يخصم من الرصيد", default=False)
    balance_from = models.ForeignKey("self", on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                     verbose_name="يخصم من رصيد نوع آخر",
                                     help_text="مثل إجازة ساعية تُحتسب من رصيد الاعتيادية، إن نصّت قاعدة معتمدة على ذلك.")
    excludes_weekends = models.BooleanField("لا تُحتسب العطل الأسبوعية", default=False)
    excludes_holidays = models.BooleanField("لا تُحتسب العطل الرسمية", default=False)
    requires_document = models.BooleanField("يتطلب مستنداً", default=False)
    document_note = models.CharField("المستند المطلوب", max_length=255, blank=True)
    allows_past = models.BooleanField("يسمح بالتقديم بأثر رجعي", default=False)
    # أُلغي مفهوم «النوع الحساس» بقرار إداري: اسم النوع يظهر دائماً كما هو، والتفاصيل اختيارية يكتبها الموظف.
    # الحقل باقٍ في القاعدة للتوافق، ويُحفظ دائماً False (انظر save) فلا يُخفى شيء.
    sensitive = models.BooleanField("تفاصيله حساسة (ملغى)", default=False, editable=False)
    workflow_code = models.SlugField("رمز مسار الموافقة", max_length=50, blank=True,
                                     help_text="مسار منشور في «مسارات العمل» لموضوع «طلب إجازة». فارغ: لا يُقدَّم النوع.")
    user_types = models.ManyToManyField("accounts.UserType", blank=True, related_name="+", verbose_name="الفئات المشمولة",
                                        help_text="فارغ: لا فئة مشمولة بعد (لا يُقدَّم حتى تُحدَّد).")
    sort_order = models.IntegerField("الترتيب", default=0)

    class Meta:
        verbose_name = "نوع إجازة"
        verbose_name_plural = "أنواع الإجازات"
        ordering = ["sort_order", "name_ar", "pk"]
        constraints = [
            models.CheckConstraint(condition=Q(deducts=False) | Q(has_balance=True) | Q(balance_from__isnull=False),
                                   name="leave_type_deducts_needs_balance"),
            models.CheckConstraint(condition=~Q(balance_from=F("id")), name="leave_type_balance_not_self"),
            models.CheckConstraint(condition=Q(unit="DAY") | Q(allows_half_day=False), name="leave_type_half_day_is_daily"),
        ]

    def save(self, *args, **kwargs):
        self.sensitive = False  # المفهوم ملغى: لا نوع محجوب الاسم
        super().save(*args, **kwargs)

    def __str__(self):
        return self.name_ar

    @property
    def balance_type(self):
        """النوع الذي يُخصم من رصيده (نفسه أو نوع آخر)."""
        return self.balance_from if self.balance_from_id else self


# --- القواعد ---

class RuleKey(models.TextChoices):
    """القواعد التي يفهمها النظام. القيمة رقم بوحدة النوع (أيام أو ساعات) ما لم يُذكر غير ذلك."""
    ANNUAL_ENTITLEMENT = "ANNUAL_ENTITLEMENT", "الاستحقاق السنوي"
    PRORATE_FIRST_YEAR = "PRORATE_FIRST_YEAR", "تناسب الاستحقاق في سنة التعيين (1 نعم، 0 لا)"
    MAX_CARRYOVER = "MAX_CARRYOVER", "أقصى ترحيل إلى السنة التالية"
    CARRYOVER_EXPIRY_MONTHS = "CARRYOVER_EXPIRY_MONTHS", "مدة صلاحية المرحَّل (أشهر)"
    MIN_PER_REQUEST = "MIN_PER_REQUEST", "أدنى مدة للطلب"
    MAX_PER_REQUEST = "MAX_PER_REQUEST", "أقصى مدة للطلب"
    MAX_PER_YEAR = "MAX_PER_YEAR", "أقصى مجموع في السنة"
    MIN_SERVICE_MONTHS = "MIN_SERVICE_MONTHS", "أدنى مدة خدمة للاستحقاق (أشهر)"
    NOTICE_DAYS = "NOTICE_DAYS", "مدة الإشعار المسبق (أيام)"
    MAX_BACKDATE_DAYS = "MAX_BACKDATE_DAYS", "أقصى تقديم بأثر رجعي (أيام)"
    DOCUMENT_AFTER = "DOCUMENT_AFTER", "المستند إلزامي إذا تجاوزت المدة"


# المعنى الدقيق لكل بند كما يطبّقه الكود الآن (يُعرض في واجهة الإدارة). ما عليه «قرار مطلوب» سلوك تقني موثّق
# لا سند قانوني له في المشروع؛ لا يُعتمد بند منها إلا بعد تأكيده رسمياً.
RULE_HELP = {
    RuleKey.ANNUAL_ENTITLEMENT: "مقدار الاستحقاق لسنة كاملة بوحدة النوع. يُمنح يدوياً لكل سنة، ولا يُمنح بلا هذه القاعدة.",
    RuleKey.PRORATE_FIRST_YEAR: (
        "لمن بدأت خدمته بعد 1 كانون الثاني من سنة المنح فقط. القيمة غير الصفرية (مثل 1): الاستحقاق × (أيام الخدمة من تاريخ "
        "المباشرة حتى 31 كانون الأول ÷ أيام السنة)، مقرّباً لمنزلتين. القيمة 0: الاستحقاق كاملاً بلا تناسب. بلا هذه القاعدة "
        "يُرفض المنح لمن عُيّن خلال السنة. قرار مطلوب: تأكيد طريقة التناسب (أيام أم أشهر) والتقريب."),
    RuleKey.MIN_SERVICE_MONTHS: (
        "أدنى أشهر خدمة للاستحقاق في سنة المنح، تُحسب فرق أشهر تقويمية بين شهر المباشرة وكانون الأول من سنة المنح "
        "(يُهمل اليوم من الشهر: المباشرة في 31/1 تُحسب 11 شهراً). الأقل من القيمة يُرفض منحه. قرار مطلوب: تأكيد "
        "نقطة الاحتساب (نهاية السنة أم تاريخ المنح) وحساب الشهر الجزئي."),
    RuleKey.MAX_CARRYOVER: "أقصى ما يُرحَّل من المتاح إلى السنة التالية عند إقفال السنة؛ الباقي يُسجَّل منتهياً. بلا القاعدة لا يُقفل.",
    RuleKey.CARRYOVER_EXPIRY_MONTHS: "غير مطبَّق حالياً: لا ينتهي المرحَّل تلقائياً. قرار مطلوب قبل استعماله.",
    RuleKey.MIN_PER_REQUEST: "أدنى مدة للطلب الواحد بوحدة النوع.",
    RuleKey.MAX_PER_REQUEST: "أقصى مدة للطلب الواحد بوحدة النوع.",
    RuleKey.MAX_PER_YEAR: "أقصى مجموع للطلبات المعلقة والموافق عليها في سنة بداية الطلب.",
    RuleKey.NOTICE_DAYS: "أقل عدد أيام تقويمية بين اليوم وبداية الإجازة.",
    RuleKey.MAX_BACKDATE_DAYS: "للأنواع التي تسمح بالأثر الرجعي: أقصى أيام تقويمية بين بداية الإجازة واليوم.",
    RuleKey.DOCUMENT_AFTER: "إذا تجاوزت مدة الطلب هذه القيمة صار المستند إلزامياً.",
}


# بنود معرّفة لكن آليتها غير منفّذة: لا تُنشأ ولا تُعتمد ولا تظهر في الخيارات (حتى لا يوحي الاسم بأنها تعمل).
NOT_IMPLEMENTED_KEYS = frozenset({RuleKey.CARRYOVER_EXPIRY_MONTHS})


class RuleSource(models.TextChoices):
    LAW = "LAW", "تشريع"
    INSTRUCTION = "INSTRUCTION", "تعليمات رسمية"
    DECISION = "DECISION", "قرار إداري معتمد"
    OPERATIONAL = "OPERATIONAL", "إعداد تشغيلي"


BINDING_SOURCES = (RuleSource.LAW, RuleSource.INSTRUCTION)


class LeaveRule(TimeStampedModel):

    class Status(models.TextChoices):
        DRAFT = "DRAFT", "مسودة"
        APPROVED = "APPROVED", "معتمدة"
        RETIRED = "RETIRED", "موقوفة"

    leave_type = models.ForeignKey(LeaveType, on_delete=models.PROTECT, related_name="rules", verbose_name="نوع الإجازة")
    key = models.CharField("القاعدة", max_length=32, choices=RuleKey.choices)
    value = models.DecimalField("القيمة", max_digits=9, decimal_places=2)
    user_type = models.ForeignKey("accounts.UserType", on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                  verbose_name="الفئة", help_text="فارغ: كل الفئات المشمولة بالنوع.")
    source = models.CharField("المصدر", max_length=16, choices=RuleSource.choices)
    reference_number = models.CharField("رقم المستند أو القرار", max_length=100, blank=True)
    reference_date = models.DateField("تاريخه", null=True, blank=True)
    issuer = models.CharField("الجهة المُصدِرة", max_length=200, blank=True)
    description = models.TextField("الوصف", blank=True)
    effective_from = models.DateField("يسري من")
    effective_to = models.DateField("حتى", null=True, blank=True)
    status = models.CharField("الحالة", max_length=10, choices=Status.choices, default=Status.DRAFT)
    supersedes = models.ForeignKey("self", on_delete=models.PROTECT, null=True, blank=True, related_name="superseded_by",
                                   verbose_name="تحل محل")
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    approved_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    approved_at = models.DateTimeField(null=True, blank=True)
    retired_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    retired_at = models.DateTimeField(null=True, blank=True)
    status_reason = models.TextField("سبب الاعتماد أو الإيقاف", blank=True)

    class Meta:
        verbose_name = "قاعدة إجازة"
        verbose_name_plural = "قواعد الإجازات"
        ordering = ["leave_type", "key", "-effective_from", "-pk"]
        indexes = [models.Index(fields=["leave_type", "key", "status"], name="leave_rule_lookup_idx")]
        constraints = [
            models.CheckConstraint(condition=Q(value__gte=0), name="leave_rule_value_not_negative"),
            models.CheckConstraint(condition=Q(effective_to__isnull=True) | Q(effective_to__gte=F("effective_from")),
                                   name="leave_rule_period_valid"),
            models.CheckConstraint(condition=~Q(status="APPROVED") | Q(approved_by__isnull=False, approved_at__isnull=False),
                                   name="leave_rule_approval_recorded"),
            # القواعد الملزمة تحتاج سنداً موثَّقاً.
            models.CheckConstraint(condition=~Q(source__in=["LAW", "INSTRUCTION", "DECISION"]) | ~Q(reference_number=""),
                                   name="leave_rule_binding_has_reference"),
        ]

    def __str__(self):
        return f"{self.leave_type} · {self.get_key_display()} = {self.value}"

    @property
    def binding(self):
        return self.source in BINDING_SOURCES


class RuleEvent(models.Model):
    """سجل لا يُعدَّل لكل ما جرى على القاعدة: إنشاء، تعديل مسودة (القيم القديمة والجديدة)، اعتماد، إيقاف."""

    rule = models.ForeignKey(LeaveRule, on_delete=models.PROTECT, related_name="events")
    action = models.CharField(max_length=16)
    actor = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    changes = models.JSONField(default=dict)
    reason = models.TextField(blank=True)
    created_at = models.DateTimeField(auto_now_add=True)

    class Meta:
        ordering = ["created_at", "pk"]

    def save(self, *args, **kwargs):
        if self.pk is not None:
            raise ValueError("سجل القواعد لا يُعدَّل.")
        super().save(*args, **kwargs)

    def delete(self, *args, **kwargs):
        raise ValueError("سجل القواعد لا يُحذف.")


# --- التقويم ---

class WorkWeek(TimeStampedModel):
    """أيام العطلة الأسبوعية، مع سريان (قد تتغير). weekend_days: أرقام الأيام (الإثنين=0 … الأحد=6)."""

    weekend_days = models.JSONField("أيام العطلة الأسبوعية", default=list)
    effective_from = models.DateField("يسري من")
    source_note = models.CharField("السند", max_length=255, blank=True)
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")

    class Meta:
        verbose_name = "أسبوع العمل"
        ordering = ["-effective_from", "-pk"]
        constraints = [models.UniqueConstraint(fields=["effective_from"], name="leave_workweek_one_per_date")]


class Holiday(TimeStampedModel):
    date = models.DateField("التاريخ")
    name = models.CharField("المناسبة", max_length=200)
    source_note = models.CharField("السند", max_length=255, blank=True)
    is_active = models.BooleanField("فعّالة", default=True)

    class Meta:
        verbose_name = "عطلة رسمية"
        verbose_name_plural = "العطل الرسمية"
        ordering = ["date"]
        constraints = [models.UniqueConstraint(fields=["date"], condition=Q(is_active=True), name="leave_holiday_one_per_date")]

    def __str__(self):
        return f"{self.date} {self.name}"


# --- الملف الوظيفي للإجازات ---

class LeaveProfile(TimeStampedModel):
    """بيانات الخدمة التي يقوم عليها الاستحقاق، يُدخلها المخوّل بسندها. لا تُستنتج من بيانات أخرى."""

    user = models.OneToOneField(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="leave_profile")
    user_type = models.ForeignKey("accounts.UserType", on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                  verbose_name="الفئة الوظيفية")
    service_start = models.DateField("تاريخ بدء الخدمة المعتمد", null=True, blank=True)
    source_note = models.CharField("السند", max_length=255, blank=True)
    updated_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+")

    class Meta:
        verbose_name = "ملف إجازات الموظف"


# --- طلب الإجازة ---

class LeaveRequest(TimeStampedModel):

    class Status(models.TextChoices):
        PENDING = "PENDING", "قيد الموافقة"
        RETURNED = "RETURNED", "مُعاد للتعديل"
        APPROVED = "APPROVED", "موافق عليه"
        REJECTED = "REJECTED", "مرفوض"
        WITHDRAWN = "WITHDRAWN", "مسحوب"

    class Part(models.TextChoices):
        FULL = "FULL", "يوم كامل"
        FIRST_HALF = "FIRST_HALF", "النصف الأول"
        SECOND_HALF = "SECOND_HALF", "النصف الثاني"

    OPEN = ("PENDING", "RETURNED")

    requester = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="leave_requests")
    organisation_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="+")
    leave_type = models.ForeignKey(LeaveType, on_delete=models.PROTECT, related_name="requests")
    start_date = models.DateField("من")
    end_date = models.DateField("إلى")
    part = models.CharField("الجزء", max_length=12, choices=Part.choices, default=Part.FULL)
    hours = models.DecimalField("الساعات", max_digits=5, decimal_places=2, null=True, blank=True)
    amount = models.DecimalField("المدة المحتسبة", max_digits=7, decimal_places=2)
    reason = models.TextField("السبب", blank=True)
    status = models.CharField("الحالة", max_length=12, choices=Status.choices, default=Status.PENDING)
    rules_snapshot = models.JSONField("القواعد المطبّقة عند التقديم", default=dict)
    decided_at = models.DateTimeField(null=True, blank=True)
    round = models.PositiveSmallIntegerField("دورة التقديم", default=1, help_text="تزيد عند إعادة التقديم بعد الإرجاع.")
    is_active = models.BooleanField(default=True)

    class Meta:
        verbose_name = "طلب إجازة"
        verbose_name_plural = "طلبات الإجازات"
        ordering = ["-created_at", "-pk"]
        indexes = [models.Index(fields=["requester", "status"], name="leave_request_owner_idx"),
                   models.Index(fields=["start_date", "end_date"], name="leave_request_dates_idx")]
        constraints = [
            models.CheckConstraint(condition=Q(end_date__gte=F("start_date")), name="leave_request_dates_ordered"),
            models.CheckConstraint(condition=Q(amount__gt=0), name="leave_request_amount_positive"),
            models.CheckConstraint(condition=Q(part="FULL") | Q(start_date=F("end_date")), name="leave_request_half_day_single"),
        ]

    def __str__(self):
        # قد يُخزَّن في سجلات عامة (التدقيق): لا اسم للنوع الحساس.
        from .privacy import type_label

        return f"{type_label(self.leave_type)} {self.start_date}–{self.end_date}"


class LeaveAttachment(TimeStampedModel):
    request = models.ForeignKey(LeaveRequest, on_delete=models.PROTECT, related_name="attachments")
    # خزن الموارد البشرية الخاص (لا يُفتح برابط؛ يُنزَّل عبر الخدمة بعد فحص الصلاحية).
    file = models.FileField(upload_to="leaves/%Y/%m/", storage=private_storage)
    original_name = models.CharField(max_length=255)
    content_type = models.CharField(max_length=64)
    size = models.PositiveIntegerField()
    uploaded_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")


# --- سجل الرصيد ---

class LedgerEntry(models.Model):
    """حركة رصيد لا تُعدَّل ولا تُحذف. الموجب يزيد الرصيد، والسالب ينقصه. الحجز يُقابَل بتحرير أو خصم."""

    class Kind(models.TextChoices):
        OPENING = "OPENING", "رصيد افتتاحي"
        ACCRUAL = "ACCRUAL", "استحقاق"
        CARRYOVER = "CARRYOVER", "ترحيل"
        EXPIRY = "EXPIRY", "انتهاء صلاحية"
        RESERVE = "RESERVE", "حجز"
        RELEASE = "RELEASE", "تحرير حجز"
        DEDUCT = "DEDUCT", "خصم"
        ADJUST = "ADJUST", "تصحيح إداري"
        CARRY_OUT = "CARRY_OUT", "ترحيل صادر"

    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="leave_ledger")
    leave_type = models.ForeignKey(LeaveType, on_delete=models.PROTECT, related_name="ledger")
    year = models.PositiveSmallIntegerField("سنة الرصيد")
    kind = models.CharField(max_length=12, choices=Kind.choices)
    amount = models.DecimalField(max_digits=8, decimal_places=2)
    request = models.ForeignKey(LeaveRequest, on_delete=models.PROTECT, null=True, blank=True, related_name="ledger")
    round = models.PositiveSmallIntegerField(null=True, blank=True)
    rule = models.ForeignKey(LeaveRule, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    reference = models.CharField("السند", max_length=255, blank=True)
    note = models.TextField(blank=True)
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    created_at = models.DateTimeField(auto_now_add=True)

    class Meta:
        ordering = ["created_at", "pk"]
        indexes = [models.Index(fields=["user", "leave_type", "year"], name="leave_ledger_balance_idx")]
        constraints = [
            # لكل دورة تقديم حجز واحد وتحرير واحد، ولكل طلب خصم واحد: يمنع الحجز والخصم المكررين.
            models.UniqueConstraint(fields=["request", "round", "kind"], condition=Q(request__isnull=False, kind__in=["RESERVE", "RELEASE"]),
                                    name="leave_ledger_once_per_round"),
            models.UniqueConstraint(fields=["request"], condition=Q(kind="DEDUCT"), name="leave_ledger_one_deduction"),
            models.CheckConstraint(condition=Q(request__isnull=True) | Q(round__isnull=False), name="leave_ledger_request_has_round"),
            # افتتاحي واحد واستحقاق سنوي واحد وترحيل واحد لكل موظف ونوع وسنة.
            models.UniqueConstraint(fields=["user", "leave_type", "year", "kind"],
                                    condition=Q(kind__in=["OPENING", "ACCRUAL", "CARRYOVER", "EXPIRY", "CARRY_OUT"]), name="leave_ledger_once_per_year"),
            models.CheckConstraint(condition=~Q(amount=0), name="leave_ledger_amount_not_zero"),
            models.CheckConstraint(condition=~Q(kind__in=["ADJUST", "OPENING"]) | ~Q(reference=""), name="leave_ledger_manual_has_reference"),
        ]

    def save(self, *args, **kwargs):
        if self.pk is not None:
            raise ValueError("سجل الرصيد لا يُعدَّل.")
        super().save(*args, **kwargs)

    def delete(self, *args, **kwargs):
        raise ValueError("سجل الرصيد لا يُحذف.")


class YearClose(models.Model):
    """إقفال سنة رصيد لموظف ونوع: يُنشأ مرة واحدة في معاملة الإقفال نفسها، ولا يُعدَّل.

    وجوده يعني أن السنة مغلقة: لا حجز ولا استحقاق ولا افتتاحي عليها بعده (التصحيح الإداري الموثّق وحده مسموح).
    الترحيل الصادر (سالب في السنة المغلقة) والوارد (موجب في السنة التالية) مرتبطان به، فلا يُحتسب المرحَّل مرتين.
    """

    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    leave_type = models.ForeignKey(LeaveType, on_delete=models.PROTECT, related_name="+")
    year = models.PositiveSmallIntegerField()
    rule = models.ForeignKey(LeaveRule, on_delete=models.PROTECT, related_name="+")
    available = models.DecimalField(max_digits=8, decimal_places=2)
    carried = models.DecimalField(max_digits=8, decimal_places=2)
    expired = models.DecimalField(max_digits=8, decimal_places=2)
    carry_out = models.OneToOneField(LedgerEntry, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    carry_in = models.OneToOneField(LedgerEntry, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    expiry = models.OneToOneField(LedgerEntry, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    created_at = models.DateTimeField(auto_now_add=True)

    class Meta:
        constraints = [
            models.UniqueConstraint(fields=["user", "leave_type", "year"], name="leave_year_closed_once"),
            models.CheckConstraint(condition=Q(carried__gte=0, expired__gte=0), name="leave_year_close_not_negative"),
        ]

    def save(self, *args, **kwargs):
        if self.pk is not None:
            raise ValueError("سجل إقفال السنة لا يُعدَّل.")
        super().save(*args, **kwargs)


class LeaveSettings(TimeStampedModel):
    """إعدادات تشغيلية (لا أحكام قانونية): التذكير بالطلبات المتأخرة عند الموافق."""

    key = models.CharField(max_length=16, default="default", unique=True, editable=False)
    remind_after_days = models.PositiveIntegerField("تذكير الموافق بعد (يوم)", null=True, blank=True,
                                                    help_text="فارغ: لا تذكير.")

    @classmethod
    def current(cls):
        return cls.objects.get_or_create(key="default")[0]


# --- متابعة الرصيد غير المستخدم (كلها يحددها مسؤول الإجازات من الواجهة) ---

class UsagePolicy(TimeStampedModel):
    """«من لم يأخذ X من هذا النوع خلال كل فترة (عدد × وحدة) يُنبَّه هو والمسؤولون المحددون».
    الفترة والحد والمستلمون يحددها المسؤول، والقرار (تعويض مالي أو إبقاء) يتخذه لكل موظف."""

    class Unit(models.TextChoices):
        DAY = "DAY", "يوم"
        WEEK = "WEEK", "أسبوع"
        MONTH = "MONTH", "شهر"
        YEAR = "YEAR", "سنة"

    leave_type = models.ForeignKey(LeaveType, on_delete=models.PROTECT, related_name="usage_policies", verbose_name="نوع الإجازة")
    name = models.CharField("الاسم", max_length=150, blank=True)
    period_count = models.PositiveIntegerField("طول الفترة")
    period_unit = models.CharField("وحدة الفترة", max_length=8, choices=Unit.choices)
    class Basis(models.TextChoices):
        FIXED = "FIXED", "عدد ثابت"
        ENTITLEMENT = "ENTITLEMENT", "نسبة من الاستحقاق السنوي"

    min_basis = models.CharField("طريقة تحديد الحد", max_length=12, choices=Basis.choices, default=Basis.FIXED,
                                 help_text="نسبة من الاستحقاق: الحد = الاستحقاق السنوي المعتمد للموظف × النسبة × عدد السنوات.")
    min_usage = models.DecimalField("أقل ما يُستخدم خلال الفترة", max_digits=7, decimal_places=2,
                                    help_text="عدد (أيام أو ساعات) أو نسبة مئوية حسب طريقة التحديد.")
    starts_on = models.DateField("تبدأ الفترات من")
    notify_employee = models.BooleanField("إشعار الموظف", default=True)
    notify_users = models.ManyToManyField(settings.AUTH_USER_MODEL, blank=True, related_name="+", verbose_name="يُشعَر أيضاً")
    is_active = models.BooleanField("فعّالة", default=True)
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")

    class Meta:
        verbose_name = "متابعة استخدام الرصيد"
        ordering = ["leave_type", "pk"]
        constraints = [models.CheckConstraint(condition=Q(period_count__gte=1) & Q(min_usage__gt=0), name="leave_usage_policy_valid")]


class UsageAlert(TimeStampedModel):
    """موظف لم يستخدم الحد المطلوب في فترة منتهية. مرة واحدة لكل سياسة وموظف وفترة."""

    class Decision(models.TextChoices):
        PENDING = "PENDING", "بانتظار القرار"
        COMPENSATE = "COMPENSATE", "تعويض مالي"
        KEEP = "KEEP", "يبقى الرصيد لاستخدامه لاحقاً"

    policy = models.ForeignKey(UsagePolicy, on_delete=models.PROTECT, related_name="alerts")
    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    period_start = models.DateField()
    period_end = models.DateField()
    used = models.DecimalField(max_digits=7, decimal_places=2)
    expected = models.DecimalField(max_digits=7, decimal_places=2)
    decision = models.CharField(max_length=12, choices=Decision.choices, default=Decision.PENDING)
    compensated_amount = models.DecimalField("المدة المعوَّضة", max_digits=7, decimal_places=2, null=True, blank=True)
    money = models.DecimalField("المبلغ", max_digits=14, decimal_places=2, null=True, blank=True)
    reference = models.CharField("السند", max_length=255, blank=True)
    note = models.TextField(blank=True)
    ledger = models.OneToOneField(LedgerEntry, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    decided_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    decided_at = models.DateTimeField(null=True, blank=True)

    class Meta:
        ordering = ["-period_end", "pk"]
        constraints = [models.UniqueConstraint(fields=["policy", "user", "period_start"], name="leave_usage_alert_once")]
