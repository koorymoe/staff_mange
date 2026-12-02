from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import F, Q
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel


class PositionAssignment(TimeStampedModel):

    class Type(models.TextChoices):
        REGULAR = "REGULAR", _("Regular")
        ACTING = "ACTING", _("Acting")

    profile = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="position_assignments")
    position = models.ForeignKey("organisation.Position", on_delete=models.PROTECT, related_name="assignments")
    organisation_unit = models.ForeignKey(
        "organisation.OrganisationUnit", on_delete=models.PROTECT, related_name="position_assignments"
    )
    assignment_type = models.CharField(max_length=16, choices=Type.choices, default=Type.REGULAR)
    start_date = models.DateField()
    end_date = models.DateField(null=True, blank=True, help_text="Inclusive. Empty: open-ended.")
    is_active = models.BooleanField(default=True, editable=False, help_text="False: cancelled (recorded in error).")
    single_holder = models.BooleanField(default=True, editable=False)
    cancelled_at = models.DateTimeField(null=True, blank=True, editable=False)
    cancellation_reason = models.TextField(blank=True, editable=False)

    class Meta:
        ordering = ["-start_date", "pk"]
        constraints = [
            models.CheckConstraint(
                condition=Q(end_date__isnull=True) | Q(end_date__gte=F("start_date")),
                name="position_assignment_end_not_before_start",
            ),
            models.CheckConstraint(
                condition=~Q(assignment_type="ACTING") | Q(single_holder=True),
                name="position_assignment_acting_needs_single_holder",
            ),
            models.CheckConstraint(
                condition=Q(is_active=True, cancelled_at__isnull=True) | Q(is_active=False, cancelled_at__isnull=False),
                name="position_assignment_cancellation_consistent",
            ),
            models.UniqueConstraint(
                fields=["profile", "position", "organisation_unit"],
                condition=Q(is_active=True, end_date__isnull=True),
                name="unique_open_assignment_per_person_seat",
            ),
            models.UniqueConstraint(
                fields=["position", "organisation_unit", "assignment_type"],
                condition=Q(is_active=True, end_date__isnull=True, single_holder=True),
                name="unique_open_holder_per_single_seat",
            ),
        ]
        indexes = [
            models.Index(fields=["position", "organisation_unit", "assignment_type"], name="position_assignment_seat_idx"),
        ]

    def __str__(self):
        return f"{self.profile} — {self.position} @ {self.organisation_unit}"

    def clean(self):
        super().clean()
        if self.start_date and self.end_date and self.end_date < self.start_date:
            raise ValidationError({"end_date": _("An assignment cannot end before it starts.")})
        if not self.position_id or not self.organisation_unit_id:
            return
        if self.position.unit_id is not None and self.position.unit_id != self.organisation_unit_id:
            raise ValidationError(
                {"organisation_unit": _("The assignment's unit must be the position's own unit ('%(unit)s').")
                 % {"unit": self.position.unit}}
            )
        if self.assignment_type == self.Type.ACTING and self.position.allows_multiple_holders:
            raise ValidationError(
                {"assignment_type": _("A position that allows several holders has no acting holders.")}
            )
