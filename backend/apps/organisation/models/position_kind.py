from django.db import models
from django.utils.translation import get_language

from core.models import TimeStampedModel


class PositionKind(TimeStampedModel):
    """Admin-managed lookup for a position's generic type (dean, department head, secretary, ...) — mirrors OrganisationUnitType: no administrative titles hard-coded in Python, a new kind is one Admin-added row. Shared by every Position of that kind whatever unit it sits in, so later phases can attach behaviour to "every position of kind X" without depending on individual Position rows."""

    code = models.SlugField(max_length=50, unique=True)
    name_en = models.CharField(max_length=100)
    name_ar = models.CharField(max_length=100, null=True, blank=True)
    is_leadership = models.BooleanField(default=False)
    is_active = models.BooleanField(default=True)

    class Meta:
        ordering = ["name_en"]

    @property
    def name(self):
        # Stands in for modeltranslation's `name`: the active language's value, falling back to English
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name
