from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import F, Q
from django.utils.translation import get_language
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel


class MembershipType(TimeStampedModel):
    """نوع انتماء الشخص إلى وحدة (أساسي، إضافي، تنسيب…)، يعرّفه مدير النظام من البيانات المرجعية مع قواعده."""

    code = models.SlugField(max_length=50, unique=True)
    name_en = models.CharField(max_length=100)
    name_ar = models.CharField(max_length=100, null=True, blank=True)
    is_primary = models.BooleanField(
        default=False, help_text="A primary membership: a person holds at most one in force at any time, across all units."
    )
    allows_multiple = models.BooleanField(
        default=True, help_text="A person may hold several of this type at once, in different units."
    )
    is_active = models.BooleanField(default=True)

    class Meta:
        ordering = ["name_en"]

    @property
    def name(self):
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name


class UnitMembership(TimeStampedModel):
    """انتماء شخص إلى وحدة لفترة. لا يُحذف: يُنهى بتاريخ أو يُلغى بسبب، فيبقى التاريخ الإداري كاملاً.
    لا يمنح أي صلاحية؛ محرك الصلاحيات لا يقرؤه."""

    profile = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="unit_memberships")
    organisation_unit = models.ForeignKey("organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="memberships")
    membership_type = models.ForeignKey(MembershipType, on_delete=models.PROTECT, related_name="memberships")
    start_date = models.DateField()
    end_date = models.DateField(null=True, blank=True, help_text="Inclusive. Empty: open-ended.")
    note = models.TextField(blank=True)
    is_active = models.BooleanField(default=True, editable=False, help_text="False: cancelled (recorded in error).")
    cancelled_at = models.DateTimeField(null=True, blank=True, editable=False)
    cancellation_reason = models.TextField(blank=True, editable=False)

    class Meta:
        ordering = ["-start_date", "pk"]
        constraints = [
            models.CheckConstraint(
                condition=Q(end_date__isnull=True) | Q(end_date__gte=F("start_date")),
                name="unit_membership_end_not_before_start",
            ),
            models.CheckConstraint(
                condition=Q(is_active=True, cancelled_at__isnull=True) | Q(is_active=False, cancelled_at__isnull=False),
                name="unit_membership_cancellation_consistent",
            ),
            models.UniqueConstraint(
                fields=["profile", "organisation_unit", "membership_type"],
                condition=Q(is_active=True, end_date__isnull=True),
                name="unique_open_membership_per_person_unit_type",
            ),
        ]
        indexes = [models.Index(fields=["profile", "is_active"], name="unit_membership_person_idx")]

    def __str__(self):
        return f"{self.profile} — {self.organisation_unit} ({self.membership_type})"

    def clean(self):
        super().clean()
        if self.start_date and self.end_date and self.end_date < self.start_date:
            raise ValidationError({"end_date": _("A membership cannot end before it starts.")})
