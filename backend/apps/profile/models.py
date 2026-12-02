from django.conf import settings
from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel

PROFILE_FIELDS = ("gender", "marital_status", "nationality")
ADDRESS_FIELDS = ("country", "administrative_division", "locality", "street", "alley", "house_number", "building_number",
                  "additional_details")
CONTACT_FIELDS = ("name", "relationship", "phone", "secondary_phone", "is_primary", "is_active")


# --- الملف الشخصي: كل ما يخص الشخص، واحد لواحد مع الحساب. كل التطبيقات تأخذ الشخص من هنا ---
# الحساب (accounts) للدخول فقط؛ الاسم والجنس والحالة والجنسية هنا، والعنوان والطوارئ مربوطة به.

class Profile(TimeStampedModel):
    class Gender(models.TextChoices):
        MALE = "MALE", "ذكر"
        FEMALE = "FEMALE", "أنثى"

    class MaritalStatus(models.TextChoices):
        SINGLE = "SINGLE", "أعزب"
        MARRIED = "MARRIED", "متزوج"
        DIVORCED = "DIVORCED", "مطلق"
        WIDOWED = "WIDOWED", "أرمل"

    user = models.OneToOneField(
        settings.AUTH_USER_MODEL,
        on_delete=models.PROTECT,
        related_name="profile",
        verbose_name="الحساب",
    )
    first_name = models.CharField("الاسم الأول", max_length=100, blank=True)
    middle_name = models.CharField("الاسم الأوسط", max_length=100, blank=True)
    last_name = models.CharField("اللقب", max_length=100, blank=True)
    display_name = models.CharField("الاسم المعروض", max_length=150, blank=True)
    gender = models.CharField("الجنس", max_length=10, choices=Gender.choices, blank=True)
    marital_status = models.CharField("الحالة الاجتماعية", max_length=10, choices=MaritalStatus.choices, blank=True)
    nationality = models.ForeignKey("geo.Country", on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                    verbose_name="الجنسية")
    updated_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.SET_NULL, null=True, blank=True,
                                   related_name="+", verbose_name="آخر من عدّل")

    class Meta:
        db_table = "accounts_profile"  # الجدول نفسه بقي حين انتقل الصنف من accounts؛ أرقامه مربوطة بكل النظام
        verbose_name = "ملف شخصي"
        verbose_name_plural = "الملفات الشخصية"

    def __str__(self):
        return self.name

    @property
    def full_name(self):
        return " ".join(part for part in (self.first_name, self.middle_name, self.last_name) if part)

    @property
    def name(self):
        return self.display_name or self.full_name or self.user.username


# --- عنوان السكن: صف واحد اختياري لكل ملف؛ لا عنوان معروف = لا صف ---

class ProfileAddress(TimeStampedModel):
    profile = models.OneToOneField(Profile, on_delete=models.CASCADE, primary_key=True, related_name="address",
                                   verbose_name="الملف")
    country = models.ForeignKey("geo.Country", on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                verbose_name="الدولة")
    administrative_division = models.ForeignKey("geo.AdministrativeDivision", on_delete=models.PROTECT, null=True,
                                                blank=True, related_name="+", verbose_name="التقسيم الإداري",
                                                help_text="أدق مستوى معروف: محافظة أو قضاء أو ناحية.")
    locality = models.ForeignKey("geo.Locality", on_delete=models.PROTECT, null=True, blank=True, related_name="+",
                                 verbose_name="المنطقة")
    street = models.CharField("الشارع/المحلة", max_length=255, blank=True)
    alley = models.CharField("الزقاق", max_length=100, blank=True)
    house_number = models.CharField("رقم الدار", max_length=50, blank=True)
    building_number = models.CharField("رقم البناية", max_length=50, blank=True)
    additional_details = models.TextField("تفاصيل إضافية", blank=True)

    class Meta:
        verbose_name = "عنوان السكن"
        verbose_name_plural = "عناوين السكن"

    def __str__(self):
        return f"عنوان {self.profile}"

    def clean(self):
        super().clean()
        from apps.geo.validators import validate_hierarchy_consistency

        validate_hierarchy_consistency(country=self.country, administrative_division=self.administrative_division,
                                       locality=self.locality)


# --- جهات اتصال الطوارئ: عدة جهات، تُعطَّل ولا تُحذف، وأساسية واحدة فعّالة ---

class EmergencyContact(TimeStampedModel):
    class Relationship(models.TextChoices):
        SPOUSE = "SPOUSE", "زوج/زوجة"
        PARENT = "PARENT", "أحد الوالدين"
        CHILD = "CHILD", "ابن/ابنة"
        SIBLING = "SIBLING", "أخ/أخت"
        RELATIVE = "RELATIVE", "قريب"
        FRIEND = "FRIEND", "صديق"
        OTHER = "OTHER", "أخرى"

    profile = models.ForeignKey(Profile, on_delete=models.CASCADE, related_name="emergency_contacts", verbose_name="الملف")
    name = models.CharField("الاسم", max_length=255)
    relationship = models.CharField("صلة القرابة", max_length=16, choices=Relationship.choices)
    phone = models.CharField("الهاتف", max_length=32)
    secondary_phone = models.CharField("هاتف ثانٍ", max_length=32, blank=True)
    is_primary = models.BooleanField("جهة أساسية", default=False)
    is_active = models.BooleanField("فعّالة", default=True)

    class Meta:
        verbose_name = "جهة اتصال طوارئ"
        verbose_name_plural = "جهات اتصال الطوارئ"
        ordering = ["-is_active", "-is_primary", "name"]
        constraints = [
            models.UniqueConstraint(fields=["profile"], condition=Q(is_primary=True, is_active=True),
                                    name="unique_primary_active_emergency_contact_per_profile"),
        ]

    def __str__(self):
        return f"{self.name} ({self.get_relationship_display()})"

    def clean(self):
        super().clean()
        digits = "".join(char for char in self.phone if char.isdigit())
        if self.phone and len(digits) < 7:
            raise ValidationError({"phone": "رقم الهاتف غير صالح."})
