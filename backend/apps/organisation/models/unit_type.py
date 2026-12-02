from django.db import models
from django.utils.translation import get_language

from core.models import TimeStampedModel


class OrganisationUnitType(TimeStampedModel):
    """Admin-managed lookup, not a Python enum — mirrors apps.accounts.UserType. No rows seeded automatically."""

    code = models.SlugField(max_length=50, unique=True)
    name_en = models.CharField(max_length=100)
    name_ar = models.CharField(max_length=100, null=True, blank=True)
    is_active = models.BooleanField(default=True)

    class Meta:
        ordering = ["name_en"]

    @property
    def name(self):
        # Stands in for modeltranslation's `name`: the active language's value, falling back to English
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name
