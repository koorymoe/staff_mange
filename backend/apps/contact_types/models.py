from django.db import models
from django.db.models import Q
from django.utils.translation import get_language

from core.models import TimeStampedModel


class ContactMethodType(TimeStampedModel):

    code = models.SlugField(max_length=50, unique=True)
    name_en = models.CharField(max_length=100)
    name_ar = models.CharField(max_length=100, null=True, blank=True)
    is_active = models.BooleanField(default=True)

    class Meta:
        ordering = ["name_en"]

    @property
    def name(self):
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name

    @property
    def is_email(self):
        return self.code.lower() == "email"


class ContactMethod(TimeStampedModel):

    profile = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="contact_methods")
    contact_method_type = models.ForeignKey(ContactMethodType, on_delete=models.PROTECT, related_name="contact_methods")
    value = models.CharField(max_length=255, blank=True)
    phone_number = models.ForeignKey(
        "accounts.PhoneNumber", on_delete=models.PROTECT, null=True, blank=True, related_name="contact_methods",
    )
    is_active = models.BooleanField(default=True)

    class Meta:
        ordering = ["-created_at"]
        constraints = [
            models.CheckConstraint(
                condition=(Q(phone_number__isnull=True) & ~Q(value="")) | (Q(phone_number__isnull=False) & Q(value="")),
                name="contact_method_value_or_phone",
            ),
            models.UniqueConstraint(
                fields=["profile", "contact_method_type", "value"], condition=~Q(value=""),
                name="unique_contact_method_profile_type_value",
            ),
            models.UniqueConstraint(
                fields=["profile", "contact_method_type", "phone_number"], condition=Q(phone_number__isnull=False),
                name="unique_contact_method_profile_type_phone",
            ),
        ]

    def __str__(self):
        return f"{self.profile} — {self.contact_method_type} ({self.resolved_value})"

    @property
    def resolved_value(self):
        if self.phone_number_id is not None:
            return self.phone_number.normalized_number
        return self.value
