from django.db import models
from django.utils.translation import get_language

from core.models import TimeStampedModel


class PositionKind(TimeStampedModel):

    code = models.SlugField(max_length=50, unique=True)
    name_en = models.CharField(max_length=100)
    name_ar = models.CharField(max_length=100, null=True, blank=True)
    is_leadership = models.BooleanField(default=False)
    is_active = models.BooleanField(default=True)

    class Meta:
        ordering = ["name_en"]

    @property
    def name(self):
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name
