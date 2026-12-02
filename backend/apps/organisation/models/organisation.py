from django.db import models
from django.utils.translation import get_language

from core.models import TimeStampedModel


class Organisation(TimeStampedModel):
    """The institution's own identity — kept across restructuring; what changes is which OrganisationStructureVersion is active, never this row."""

    name_en = models.CharField(max_length=255)
    name_ar = models.CharField(max_length=255, null=True, blank=True)
    code = models.SlugField(max_length=50, unique=True)
    is_active = models.BooleanField(default=True)

    class Meta:
        ordering = ["name_en"]

    @property
    def name(self):
        # Stands in for modeltranslation's `name`: the active language's value, falling back to English
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name
