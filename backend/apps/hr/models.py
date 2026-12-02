import datetime

from django.conf import settings
from django.core.exceptions import ValidationError
from django.core.validators import MaxValueValidator, MinValueValidator
from django.db import models
from django.utils import timezone

from apps.geo.models import AdministrativeDivision
from core.models import TimeStampedModel

GOVERNORATE = "governorate"
DISTRICT = "district"
EARLIEST_BIRTH = datetime.date(1900, 1, 1)

NAME_FIELDS = (
    "first_name_ar", "second_name_ar", "third_name_ar", "fourth_name_ar", "surname_ar",
    "first_name_en", "second_name_en", "third_name_en", "fourth_name_en", "surname_en",
)
MOTHER_FIELDS = (
    "mother_first_name_ar", "mother_second_name_ar", "mother_third_name_ar",
    "mother_first_name_en", "mother_second_name_en", "mother_third_name_en",
)
HEALTH_FIELDS = ("has_chronic_disease", "chronic_disease_name", "needs_treatment", "is_contagious", "health_notes")
BIRTH_FIELDS = ("birth_date", "birth_governorate", "birth_district", "nearest_landmark")
EMPLOYMENT_FIELDS = ("job_title", "employment_type", "appointment_date", "job_grade", "grade_step")
RECORD_FIELDS = (*NAME_FIELDS, *MOTHER_FIELDS, *HEALTH_FIELDS, *BIRTH_FIELDS, *EMPLOYMENT_FIELDS)


def _name(label):
    return models.CharField(label, max_length=100, blank=True)


# --- الملف الشخصي للموظف أو التدريسي؛ تملؤه الموارد البشرية فقط ---

class PersonalRecord(TimeStampedModel):
    user = models.OneToOneField(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="personal_record",
                                verbose_name="الحساب")

    first_name_ar = _name("الاسم الأول (عربي)")
    second_name_ar = _name("الاسم الثاني (عربي)")
    third_name_ar = _name("الاسم الثالث (عربي)")
    fourth_name_ar = _name("الاسم الرابع (عربي)")
    surname_ar = _name("اللقب (عربي)")
    first_name_en = _name("الاسم الأول (إنجليزي)")
    second_name_en = _name("الاسم الثاني (إنجليزي)")
    third_name_en = _name("الاسم الثالث (إنجليزي)")
    fourth_name_en = _name("الاسم الرابع (إنجليزي)")
    surname_en = _name("اللقب (إنجليزي)")

    mother_first_name_ar = _name("اسم الأم الأول (عربي)")
    mother_second_name_ar = _name("اسم الأم الثاني (عربي)")
    mother_third_name_ar = _name("اسم الأم الثالث (عربي)")
    mother_first_name_en = _name("اسم الأم الأول (إنجليزي)")
    mother_second_name_en = _name("اسم الأم الثاني (إنجليزي)")
    mother_third_name_en = _name("اسم الأم الثالث (إنجليزي)")

    has_chronic_disease = models.BooleanField("مصاب بمرض مزمن", default=False)
    chronic_disease_name = models.CharField("اسم المرض المزمن", max_length=255, blank=True)
    needs_treatment = models.BooleanField("يحتاج علاجاً", default=False)
    is_contagious = models.BooleanField("مرض وبائي (معدٍ)", default=False)
    health_notes = models.TextField("ملاحظات صحية", blank=True)

    birth_date = models.DateField("تاريخ الميلاد", null=True, blank=True)
    birth_governorate = models.ForeignKey(AdministrativeDivision, on_delete=models.PROTECT, null=True, blank=True,
                                          related_name="+", verbose_name="محافظة الميلاد")
    birth_district = models.ForeignKey(AdministrativeDivision, on_delete=models.PROTECT, null=True, blank=True,
                                       related_name="+", verbose_name="قضاء الميلاد")
    nearest_landmark = models.CharField("أقرب نقطة دالة", max_length=255, blank=True)

    # --- البيانات الوظيفية: تملؤها الموارد البشرية (قيم الأنواع والدرجات تحتاج مراجعة الإدارة) ---
    class EmploymentType(models.TextChoices):
        PERMANENT = "permanent", "ملاك دائم"
        CONTRACT = "contract", "عقد"
        DAILY = "daily", "أجر يومي"
        EXTERNAL = "external", "محاضر خارجي"

    job_title = models.CharField("العنوان الوظيفي", max_length=150, blank=True)
    employment_type = models.CharField("نوع التعيين", max_length=20, choices=EmploymentType.choices, blank=True)
    appointment_date = models.DateField("تاريخ التعيين", null=True, blank=True)
    job_grade = models.PositiveSmallIntegerField("الدرجة الوظيفية", null=True, blank=True,
                                                 validators=[MinValueValidator(1), MaxValueValidator(10)])
    grade_step = models.PositiveSmallIntegerField("المرحلة", null=True, blank=True,
                                                  validators=[MinValueValidator(1), MaxValueValidator(11)])

    updated_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                   related_name="+", verbose_name="آخر من عدّل")

    class Meta:
        verbose_name = "ملف شخصي وظيفي"
        verbose_name_plural = "الملفات الشخصية الوظيفية"

    def __str__(self):
        return " ".join(part for part in (self.first_name_ar, self.second_name_ar, self.surname_ar) if part) or str(self.user)

    def clean(self):
        super().clean()
        errors = {}
        if self.birth_date and not (EARLIEST_BIRTH <= self.birth_date <= timezone.localdate()):
            errors["birth_date"] = "تاريخ الميلاد غير منطقي."
        if self.has_chronic_disease and not self.chronic_disease_name.strip():
            errors["chronic_disease_name"] = "اذكر اسم المرض المزمن."
        if not self.has_chronic_disease:
            self.chronic_disease_name = ""
        governorate, district = self.birth_governorate, self.birth_district
        if governorate and getattr(governorate.division_type, "code", None) != GOVERNORATE:
            errors["birth_governorate"] = "اختر محافظة."
        if district:
            if getattr(district.division_type, "code", None) != DISTRICT:
                errors["birth_district"] = "اختر قضاءً."
            elif governorate is None or district.parent_id != governorate.pk:
                errors["birth_district"] = "القضاء لا يتبع المحافظة المختارة."
        if errors:
            raise ValidationError(errors)


# --- الشهادات الدراسية: لكل موظف عدة شهادات ---

def _year_now():
    return timezone.localdate().year


class Qualification(TimeStampedModel):
    class Degree(models.TextChoices):
        PREPARATORY = "preparatory", "الإعدادية"
        DIPLOMA = "diploma", "الدبلوم"
        BACHELOR = "bachelor", "البكالوريوس"
        HIGHER_DIPLOMA = "higher_diploma", "الدبلوم العالي"
        MASTER = "master", "الماجستير"
        PHD = "phd", "الدكتوراه"
        OTHER = "other", "أخرى"

    class Grade(models.TextChoices):
        EXCELLENT = "excellent", "امتياز"
        VERY_GOOD = "very_good", "جيد جداً"
        GOOD = "good", "جيد"
        FAIR = "fair", "متوسط"
        PASS = "pass", "مقبول"

    class Study(models.TextChoices):
        MORNING = "morning", "صباحي"
        EVENING = "evening", "مسائي"
        OTHER = "other", "أخرى"

    class Status(models.TextChoices):
        GRADUATED = "graduated", "متخرج"
        IN_PROGRESS = "in_progress", "مستمر بالدراسة"
        INCOMPLETE = "incomplete", "غير مكتمل"
        WITHDRAWN = "withdrawn", "منسحب"

    class Scale(models.IntegerChoices):
        PERCENT = 100, "من 100"
        GPA_4 = 4, "من 4"
        GPA_5 = 5, "من 5"

    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="qualifications",
                             verbose_name="الحساب")
    degree = models.CharField("الشهادة", max_length=20, choices=Degree.choices)
    status = models.CharField("حالة الدراسة", max_length=12, choices=Status.choices, default=Status.GRADUATED)
    institution = models.ForeignKey("institution.Institution", on_delete=models.PROTECT, null=True, blank=True,
                                    related_name="+", verbose_name="المؤسسة من القائمة",
                                    help_text="إن لم تكن المؤسسة في القائمة يُكتب اسمها في حقل الجامعة.")
    department = models.CharField("القسم", max_length=200, blank=True)
    gpa_scale = models.PositiveSmallIntegerField("مقياس المعدل", choices=Scale.choices, default=Scale.PERCENT)
    academic_rank = models.PositiveSmallIntegerField("الترتيب على الدفعة", null=True, blank=True)
    general_specialization = models.CharField("الاختصاص العام", max_length=200)
    specific_specialization = models.CharField("الاختصاص الدقيق", max_length=200, blank=True)
    university = models.CharField("الجامعة أو المؤسسة", max_length=200, blank=True)
    college = models.CharField("الكلية", max_length=200, blank=True)
    country = models.CharField("البلد", max_length=100, blank=True)
    study_type = models.CharField("نوع الدراسة", max_length=10, choices=Study.choices, blank=True)
    graduation_year = models.PositiveSmallIntegerField("سنة التخرج", null=True, blank=True)
    gpa = models.DecimalField("المعدل", max_digits=5, decimal_places=2, null=True, blank=True)
    grade = models.CharField("التقدير", max_length=12, choices=Grade.choices, blank=True)
    thesis_title = models.CharField("عنوان الرسالة أو الأطروحة", max_length=400, blank=True)
    award_date = models.DateField("تاريخ الحصول على الشهادة", null=True, blank=True)
    certificate_number = models.CharField("رقم الشهادة أو الوثيقة", max_length=100, blank=True)
    # للدراسة المستمرة: تظهر منفصلة عن المؤهلات المكتملة، ولا تُعدّ شهادة حتى يُسجَّل إنجازها ويُوثَّق.
    start_date = models.DateField("تاريخ بدء الدراسة", null=True, blank=True)
    expected_end_date = models.DateField("الإنجاز المتوقع", null=True, blank=True)
    current_stage = models.CharField("المرحلة الحالية", max_length=200, blank=True)
    notes = models.TextField("ملاحظات", blank=True)
    updated_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                   related_name="+", verbose_name="آخر من عدّل")

    class Meta:
        verbose_name = "شهادة دراسية"
        verbose_name_plural = "الشهادات الدراسية"
        ordering = [models.F("graduation_year").desc(nulls_first=True), "-pk"]

    def __str__(self):
        return f"{self.get_degree_display()} — {self.general_specialization}"

    @property
    def institution_name(self):
        return self.institution.name_ar if self.institution_id else self.university

    def clean(self):
        super().clean()
        errors = {}
        if self.graduation_year and not (1950 <= self.graduation_year <= _year_now()):
            errors["graduation_year"] = "سنة التخرج غير منطقية."
        if self.gpa is not None and not (0 <= self.gpa <= self.gpa_scale):
            errors["gpa"] = f"المعدل بين 0 و{self.gpa_scale}."
        if self.status == self.Status.GRADUATED and not self.graduation_year:
            errors["graduation_year"] = "سنة التخرج مطلوبة للمتخرج."
        if not self.institution_id and not self.university.strip():
            errors["university"] = "اختر المؤسسة من القائمة أو اكتب اسمها."
        if self.institution_id and self.graduation_year and self.institution.established_year \
                and self.graduation_year < self.institution.established_year:
            errors["graduation_year"] = "سنة التخرج قبل سنة تأسيس المؤسسة."
        if self.academic_rank is not None and self.academic_rank < 1:
            errors["academic_rank"] = "الترتيب يبدأ من 1."
        if self.award_date and self.award_date > timezone.localdate():
            errors["award_date"] = "تاريخ الحصول على الشهادة لا يكون في المستقبل."
        if self.start_date and self.expected_end_date and self.expected_end_date < self.start_date:
            errors["expected_end_date"] = "الإنجاز المتوقع قبل تاريخ البدء."
        if errors:
            raise ValidationError(errors)


# --- الوثائق: هوية وسكن، أو وثائق دراسية مرتبطة بشهادة ---

def document_upload_to(instance, filename):
    import uuid
    from pathlib import Path
    return f"{timezone.now():%Y/%m}/{uuid.uuid4().hex}{Path(filename).suffix.lower()}"


def _hr_storage():
    from .storage import private_storage
    return private_storage()


IDENTITY_KINDS = ("national_id", "civil_id", "residence_card", "passport", "nationality_certificate", "personal_photo")
EDUCATION_KINDS = ("graduation_confirmation", "graduation_certificate", "transcript")
EMPLOYMENT_KINDS = ("appointment_order",)
ACADEMIC_KINDS = ("experience_proof", "publication_proof", "training_certificate", "supervision_order")


class ActiveDocuments(models.Manager):
    """الافتراضي: الوثائق غير المؤرشفة فقط، فلا تدخل المؤرشفة بالقوائم ولا الاكتمال ولا الإحصاءات."""

    def get_queryset(self):
        return super().get_queryset().filter(archived_at__isnull=True)


class PersonalDocument(TimeStampedModel):
    class Kind(models.TextChoices):
        NATIONAL_ID = "national_id", "البطاقة الوطنية"
        CIVIL_ID = "civil_id", "هوية الأحوال المدنية"
        RESIDENCE_CARD = "residence_card", "بطاقة السكن"
        PASSPORT = "passport", "جواز السفر"
        NATIONALITY = "nationality_certificate", "شهادة الجنسية"
        GRADUATION_CONFIRMATION = "graduation_confirmation", "تأييد التخرج"
        GRADUATION_CERTIFICATE = "graduation_certificate", "وثيقة التخرج"
        TRANSCRIPT = "transcript", "كشف الدرجات"
        PERSONAL_PHOTO = "personal_photo", "صورة شخصية"
        APPOINTMENT_ORDER = "appointment_order", "أمر التعيين"
        EXPERIENCE_PROOF = "experience_proof", "إثبات خبرة تدريسية"
        PUBLICATION_PROOF = "publication_proof", "إثبات نشر بحث"
        TRAINING_CERTIFICATE = "training_certificate", "شهادة دورة تدريبية"
        SUPERVISION_ORDER = "supervision_order", "أمر إشراف علمي"
        OTHER = "other", "أخرى"

    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="personal_documents",
                             verbose_name="الحساب")
    kind = models.CharField("نوع الوثيقة", max_length=30, choices=Kind.choices)
    title = models.CharField("اسم الوثيقة", max_length=200, blank=True, help_text="مطلوب عند اختيار «أخرى».")
    number = models.CharField("رقم الوثيقة", max_length=100, blank=True)
    issuer = models.CharField("جهة الإصدار (نص)", max_length=200, blank=True, help_text="للجهات غير الموجودة في قائمة المؤسسات.")
    issuing_institution = models.ForeignKey("institution.Institution", on_delete=models.PROTECT, null=True, blank=True,
                                            related_name="+", verbose_name="جهة الإصدار")
    issue_date = models.DateField("تاريخ الإصدار", null=True, blank=True)
    expiry_date = models.DateField("تاريخ النفاذ", null=True, blank=True)
    qualification = models.ForeignKey(Qualification, on_delete=models.SET_NULL, null=True, blank=True,
                                      related_name="documents", verbose_name="الشهادة المرتبطة")
    notes = models.TextField("ملاحظات", blank=True)
    file = models.FileField("الملف", upload_to=document_upload_to, storage=_hr_storage, max_length=255, blank=True)
    original_name = models.CharField("اسم الملف الأصلي", max_length=255, blank=True)
    content_type = models.CharField("نوع الملف", max_length=100, blank=True)
    size = models.PositiveBigIntegerField("الحجم (بايت)", default=0)
    updated_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                   related_name="+", verbose_name="آخر من عدّل")

    class Verification(models.TextChoices):
        PENDING = "PENDING", "قيد المراجعة"
        VERIFIED = "VERIFIED", "موثّقة"
        REJECTED = "REJECTED", "مرفوضة"

    verification_status = models.CharField("حالة التوثيق", max_length=10, choices=Verification.choices,
                                           default=Verification.PENDING, db_index=True)
    verified_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                    related_name="+", verbose_name="دقّقها")
    verified_at = models.DateTimeField("تاريخ التدقيق", null=True, blank=True)
    rejection_reason = models.CharField("سبب الرفض", max_length=500, blank=True)
    # --- الأرشفة بدل الحذف: الوثيقة وملفها ونسخها تبقى، وتخرج من الملف ---
    archived_at = models.DateTimeField("تاريخ الأرشفة", null=True, blank=True, db_index=True)
    archived_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                    related_name="+", verbose_name="أرشفها")
    archive_reason = models.CharField("سبب الأرشفة", max_length=500, blank=True)

    objects = ActiveDocuments()
    all_objects = models.Manager()

    class Meta:
        base_manager_name = "all_objects"
        verbose_name = "وثيقة شخصية"
        verbose_name_plural = "الوثائق الشخصية"
        ordering = ["kind", "-pk"]

    def __str__(self):
        return self.title or self.get_kind_display()

    @property
    def category(self):
        if self.kind in EDUCATION_KINDS:
            return "education"
        if self.kind in ACADEMIC_KINDS:
            return "academic"
        if self.kind in IDENTITY_KINDS:
            return "identity"
        return "employment" if self.kind in EMPLOYMENT_KINDS else "other"

    def clean(self):
        super().clean()
        errors = {}
        if self.kind == self.Kind.OTHER and not self.title.strip():
            errors["title"] = "اكتب اسم الوثيقة."
        if self.issue_date and self.issue_date > timezone.localdate():
            errors["issue_date"] = "تاريخ الإصدار لا يكون في المستقبل."
        if self.issue_date and self.expiry_date and self.expiry_date < self.issue_date:
            errors["expiry_date"] = "تاريخ النفاذ قبل تاريخ الإصدار."
        if self.qualification_id and self.qualification.user_id != self.user_id:
            errors["qualification"] = "الشهادة لا تعود لهذا الموظف."
        if self.qualification_id and self.kind not in EDUCATION_KINDS:
            errors["qualification"] = "الربط بشهادة للوثائق الدراسية فقط."
        if errors:
            raise ValidationError(errors)


# --- النسخ السابقة لملف وثيقة: عند الاستبدال أو الإزالة يُحفظ الملف القديم هنا بدل حذفه، فلا يضيع الأثر ---

class PersonalDocumentVersion(TimeStampedModel):
    document = models.ForeignKey(PersonalDocument, on_delete=models.CASCADE, related_name="versions", verbose_name="الوثيقة")
    file = models.FileField("الملف", upload_to=document_upload_to, storage=_hr_storage, max_length=255)
    original_name = models.CharField("اسم الملف الأصلي", max_length=255, blank=True)
    content_type = models.CharField("نوع الملف", max_length=100, blank=True)
    size = models.PositiveBigIntegerField("الحجم (بايت)", default=0)
    uploaded_at = models.DateTimeField("رُفع في", null=True, blank=True)
    uploaded_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                    related_name="+", verbose_name="رفعه")
    verification_status = models.CharField("حالته عند الاستبدال", max_length=10, blank=True)
    replaced_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                    related_name="+", verbose_name="استبدله")

    class Meta:
        verbose_name = "نسخة سابقة من وثيقة"
        verbose_name_plural = "النسخ السابقة للوثائق"
        ordering = ["-created_at"]

    def __str__(self):
        return f"{self.document} — {self.original_name}"


# --- طلب تعديل ملف قائم: يبقى الملف كما هو حتى يوافق صاحب صلاحية الموافقة ---

class RecordChangeRequest(TimeStampedModel):
    class Status(models.TextChoices):
        PENDING = "PENDING", "بانتظار الموافقة"
        APPROVED = "APPROVED", "مقبول"
        REJECTED = "REJECTED", "مرفوض"

    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="record_change_requests",
                             verbose_name="صاحب الملف")
    requested_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+",
                                     verbose_name="طلبه")
    changes = models.JSONField("القيم الجديدة", default=dict)
    previous = models.JSONField("القيم السابقة", default=dict)
    status = models.CharField("الحالة", max_length=10, choices=Status.choices, default=Status.PENDING, db_index=True)
    reviewed_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                    related_name="+", verbose_name="راجعه")
    reviewed_at = models.DateTimeField("تاريخ المراجعة", null=True, blank=True)
    rejection_reason = models.CharField("سبب الرفض", max_length=500, blank=True)

    class Meta:
        verbose_name = "طلب تعديل ملف"
        verbose_name_plural = "طلبات تعديل الملفات"
        ordering = ["-created_at"]
        constraints = [
            models.UniqueConstraint(fields=["user"], condition=models.Q(status="PENDING"),
                                    name="hr_single_pending_change_per_user"),
        ]

    def __str__(self):
        return f"{self.user} — {self.get_status_display()}"


# --- سياسة أقسام الملف: ماذا يفعل الموظف بملفه هو في كل قسم (تديرها الإدارة من الواجهة) ---

class SectionPolicy(TimeStampedModel):
    class Mode(models.TextChoices):
        HIDDEN = "hidden", "مخفي عنه"
        VIEW = "view", "يرى فقط"
        REQUEST = "request", "يعدّل بموافقة الموارد البشرية"
        DIRECT = "direct", "يعدّل مباشرة"

    section = models.CharField("القسم", max_length=80, help_text="اسم القسم، أو field:<قسم>.<حقل> لاستثناء حقل.")
    self_mode = models.CharField("ما يفعله الموظف بملفه", max_length=10, choices=Mode.choices)
    # فارغ = قاعدة الكلية كلها؛ وحدة = قاعدة لموظفي تلك الوحدة (وما تحتها إن include_children) تتقدّم على قاعدة الكلية.
    organisation_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.CASCADE, null=True, blank=True,
                                          related_name="+", verbose_name="الوحدة")
    include_children = models.BooleanField("تشمل الوحدات التابعة", default=True)
    # موظف بعينه = قاعدة له وحده، تتقدّم على قاعدة وحدته وقاعدة الكلية. لا تجتمع مع الوحدة.
    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.CASCADE, null=True, blank=True,
                             related_name="+", verbose_name="الموظف")
    updated_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                   related_name="+", verbose_name="آخر من عدّل")

    class Meta:
        verbose_name = "سياسة قسم في الملف"
        verbose_name_plural = "سياسات أقسام الملف"
        ordering = ["section"]
        constraints = [
            models.UniqueConstraint(fields=["section"], condition=models.Q(organisation_unit__isnull=True, user__isnull=True),
                                    name="hr_policy_one_college_rule"),
            models.UniqueConstraint(fields=["section", "organisation_unit"], name="hr_policy_one_rule_per_unit"),
            models.UniqueConstraint(fields=["section", "user"], condition=models.Q(user__isnull=False),
                                    name="hr_policy_one_rule_per_user"),
            models.CheckConstraint(condition=models.Q(organisation_unit__isnull=True) | models.Q(user__isnull=True),
                                   name="hr_policy_unit_or_user"),
        ]

    def __str__(self):
        return f"{self.section}: {self.get_self_mode_display()}"



# --- التطوير الأكاديمي: خبرة تدريسية، بحوث، دورات، إشراف. التحقق من كل سجل = توثيق وثيقة الإثبات المرتبطة به
# في نظام الوثائق نفسه (الرافع لا يوثّق، النسخ تُحفظ، كل شيء في التدقيق)؛ لا نظام توثيق ثانٍ. ---

class AcademicRecord(TimeStampedModel):
    user = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="الحساب")
    evidence = models.ForeignKey(PersonalDocument, on_delete=models.SET_NULL, null=True, blank=True, related_name="+",
                                 verbose_name="وثيقة الإثبات")
    notes = models.TextField("ملاحظات", blank=True)
    updated_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                   related_name="+", verbose_name="آخر من عدّل")

    class Meta:
        abstract = True

    @property
    def verification(self):
        if self.evidence_id is None or not self.evidence.file or self.evidence.archived_at:
            return "UNVERIFIED"
        return self.evidence.verification_status

    def clean(self):
        super().clean()
        if self.evidence_id and self.evidence.user_id != self.user_id:
            raise ValidationError({"evidence": "وثيقة الإثبات لا تخص هذا الموظف."})


def _period_errors(start, end, *, start_key="start_date", end_key="end_date"):
    errors = {}
    today = timezone.localdate()
    if start and start > today:
        errors[start_key] = "تاريخ البدء لا يكون في المستقبل."
    if start and end and end < start:
        errors[end_key] = "تاريخ الانتهاء قبل تاريخ البدء."
    return errors


class TeachingExperience(AcademicRecord):
    class Kind(models.TextChoices):
        UNIVERSITY = "university", "تدريس جامعي"
        SUPERVISION = "supervision", "إشراف علمي"
        OTHER = "other", "خبرة تدريسية أخرى"

    class Level(models.TextChoices):
        UNDERGRADUATE = "undergraduate", "دراسات أولية"
        POSTGRADUATE = "postgraduate", "دراسات عليا"
        DIPLOMA = "diploma", "دبلوم"
        OTHER = "other", "أخرى"

    kind = models.CharField("نوع الخبرة", max_length=12, choices=Kind.choices, default=Kind.UNIVERSITY)
    institution = models.CharField("المؤسسة التعليمية", max_length=255)
    start_date = models.DateField("من")
    end_date = models.DateField("إلى", null=True, blank=True, help_text="فارغ: مستمرة حتى الآن.")
    level = models.CharField("المستوى الدراسي", max_length=14, choices=Level.choices, blank=True)
    courses = models.TextField("المواد التي درّسها", blank=True, help_text="مادة في كل سطر.")

    class Meta:
        verbose_name = "خبرة تدريسية"
        verbose_name_plural = "الخبرة التدريسية"
        ordering = ["-start_date", "-pk"]

    def __str__(self):
        return f"{self.institution} ({self.start_date})"

    def clean(self):
        super().clean()
        errors = _period_errors(self.start_date, self.end_date)
        if errors:
            raise ValidationError(errors)


class Publication(AcademicRecord):
    class Kind(models.TextChoices):
        JOURNAL = "journal", "بحث في مجلة"
        CONFERENCE = "conference", "بحث في مؤتمر"
        BOOK = "book", "كتاب"
        CHAPTER = "chapter", "فصل في كتاب"
        OTHER = "other", "أخرى"

    class Status(models.TextChoices):
        DRAFT = "draft", "مسودة"
        ACCEPTED = "accepted", "مقبول للنشر"
        PUBLISHED = "published", "منشور"
        WITHDRAWN = "withdrawn", "مسحوب"

    class Role(models.TextChoices):
        SOLE = "sole", "باحث منفرد"
        FIRST = "first", "الباحث الأول"
        CORRESPONDING = "corresponding", "الباحث المراسل"
        CO_AUTHOR = "co_author", "باحث مشارك"

    title = models.CharField("عنوان البحث", max_length=500)
    kind = models.CharField("نوع النشر", max_length=12, choices=Kind.choices, default=Kind.JOURNAL)
    venue = models.CharField("المجلة أو المؤتمر أو الناشر", max_length=300, blank=True)
    status = models.CharField("حالة النشر", max_length=10, choices=Status.choices, default=Status.DRAFT)
    published_on = models.DateField("تاريخ النشر", null=True, blank=True)
    authors = models.TextField("الباحثون المشاركون", blank=True, help_text="اسم في كل سطر.")
    role = models.CharField("دور الموظف", max_length=14, choices=Role.choices, default=Role.CO_AUTHOR)
    url = models.URLField("الرابط", max_length=500, blank=True)
    doi = models.CharField("المعرّف الرقمي DOI", max_length=200, blank=True)

    class Meta:
        verbose_name = "بحث"
        verbose_name_plural = "البحوث والإنتاج العلمي"
        ordering = [models.F("published_on").desc(nulls_last=True), "-pk"]
        constraints = [
            # البحث نفسه لا يُسجَّل مرتين للموظف نفسه (يُطابَق بالـ DOI عند وجوده).
            models.UniqueConstraint(fields=["user", "doi"], condition=~models.Q(doi=""), name="hr_publication_unique_doi"),
        ]

    def __str__(self):
        return self.title

    def clean(self):
        super().clean()
        errors = {}
        self.doi = normalize_doi(self.doi)
        if self.status == self.Status.PUBLISHED and not self.published_on:
            errors["published_on"] = "تاريخ النشر مطلوب للبحث المنشور."
        if self.published_on and self.published_on > timezone.localdate():
            errors["published_on"] = "تاريخ النشر لا يكون في المستقبل."
        if self.doi and not self.doi.startswith("10."):
            errors["doi"] = "المعرّف الرقمي يبدأ بـ 10. (مثل 10.1000/xyz123)."
        elif self.doi and self.user_id and Publication.objects.filter(user_id=self.user_id, doi=self.doi).exclude(pk=self.pk).exists():
            errors["doi"] = "هذا البحث مسجّل مسبقاً بالمعرّف الرقمي نفسه."
        if errors:
            raise ValidationError(errors)


def normalize_doi(value):
    value = (value or "").strip()
    for prefix in ("https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "doi:"):
        if value.lower().startswith(prefix):
            value = value[len(prefix):]
    return value.strip().lower()


class TrainingCourse(AcademicRecord):
    title = models.CharField("اسم الدورة", max_length=300)
    organiser = models.CharField("الجهة المنظمة", max_length=300)
    field = models.CharField("المجال التدريبي", max_length=200, blank=True)
    start_date = models.DateField("من")
    end_date = models.DateField("إلى", null=True, blank=True)
    hours = models.PositiveSmallIntegerField("عدد الساعات", null=True, blank=True)
    result = models.CharField("النتيجة", max_length=200, blank=True, help_text="مثل: اجتاز، بدرجة 90، حضور.")

    class Meta:
        verbose_name = "دورة تدريبية"
        verbose_name_plural = "الدورات والتطوير المهني"
        ordering = ["-start_date", "-pk"]

    def __str__(self):
        return self.title

    def clean(self):
        super().clean()
        errors = _period_errors(self.start_date, self.end_date)
        if self.hours is not None and self.hours > 2000:
            errors["hours"] = "عدد الساعات غير منطقي."
        if errors:
            raise ValidationError(errors)


class Supervision(AcademicRecord):
    class Level(models.TextChoices):
        MASTER = "master", "ماجستير"
        PHD = "phd", "دكتوراه"
        HIGHER_DIPLOMA = "higher_diploma", "دبلوم عالٍ"

    class Status(models.TextChoices):
        ONGOING = "ongoing", "مستمر"
        COMPLETED = "completed", "منجز"
        DISCONTINUED = "discontinued", "متوقف"

    student_name = models.CharField("اسم الطالب", max_length=255)
    level = models.CharField("المرحلة", max_length=16, choices=Level.choices)
    thesis_title = models.CharField("عنوان الرسالة أو الأطروحة", max_length=500, blank=True)
    institution = models.CharField("الجامعة", max_length=255, blank=True)
    start_date = models.DateField("من")
    end_date = models.DateField("إلى", null=True, blank=True)
    status = models.CharField("الحالة", max_length=14, choices=Status.choices, default=Status.ONGOING)

    class Meta:
        verbose_name = "إشراف علمي"
        verbose_name_plural = "الإشراف على طلبة الدراسات العليا"
        ordering = ["-start_date", "-pk"]

    def __str__(self):
        return f"{self.student_name} — {self.get_level_display()}"

    def clean(self):
        super().clean()
        errors = _period_errors(self.start_date, self.end_date)
        if self.status == self.Status.COMPLETED and not self.end_date:
            errors["end_date"] = "تاريخ الإنجاز مطلوب للإشراف المنجز."
        if errors:
            raise ValidationError(errors)
