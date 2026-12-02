from django.conf import settings
from django.db import models
from django.db.models import Q
from django.utils.translation import get_language
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel


class CorrespondenceType(TimeStampedModel):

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


class Correspondence(TimeStampedModel):

    class Status(models.TextChoices):
        IN_TRANSIT = "IN_TRANSIT", _("In transit")
        DELIVERED = "DELIVERED", _("Delivered")
        RETURNED = "RETURNED", _("Returned")
        CLOSED = "CLOSED", _("Closed")

    subject = models.CharField(max_length=255)
    body = models.TextField()
    correspondence_type = models.ForeignKey(
        CorrespondenceType, on_delete=models.PROTECT, null=True, blank=True, related_name="correspondences"
    )
    sender_position = models.ForeignKey("organisation.Position", on_delete=models.PROTECT, related_name="sent_correspondences")
    requested_target_position = models.ForeignKey(
        "organisation.Position", on_delete=models.PROTECT, related_name="targeted_correspondences"
    )
    current_recipient_position = models.ForeignKey(
        "organisation.Position", on_delete=models.PROTECT, related_name="received_correspondences"
    )
    structure_version = models.ForeignKey(
        "organisation.OrganisationStructureVersion", on_delete=models.PROTECT, related_name="correspondences"
    )
    status = models.CharField(max_length=16, choices=Status.choices)
    created_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="sent_correspondences")
    closed_at = models.DateTimeField(null=True, blank=True)

    class Meta:
        ordering = ["-created_at"]
        indexes = [
            models.Index(fields=["current_recipient_position", "status"]),
            models.Index(fields=["sender_position", "status"]),
            models.Index(fields=["status"]),
        ]
        constraints = [
            models.CheckConstraint(condition=Q(status__in=["IN_TRANSIT", "DELIVERED", "RETURNED", "CLOSED"]), name="correspondence_status_valid"),
            models.CheckConstraint(condition=~Q(sender_position=models.F("requested_target_position")), name="correspondence_not_to_itself"),
            models.CheckConstraint(
                condition=(Q(status="CLOSED") & Q(closed_at__isnull=False)) | (~Q(status="CLOSED") & Q(closed_at__isnull=True)),
                name="correspondence_closed_at_matches_status",
            ),
        ]

    def __str__(self):
        return self.subject


class CorrespondenceRouteStep(TimeStampedModel):

    class Action(models.TextChoices):
        SEND = "SEND", _("Send")
        FORWARD = "FORWARD", _("Forward")
        RETURN = "RETURN", _("Return")
        CLOSE = "CLOSE", _("Close")

    correspondence = models.ForeignKey(Correspondence, on_delete=models.PROTECT, related_name="route_steps")
    sequence = models.PositiveIntegerField()
    action = models.CharField(max_length=16, choices=Action.choices)
    from_position = models.ForeignKey("organisation.Position", on_delete=models.PROTECT, related_name="+")
    to_position = models.ForeignKey("organisation.Position", on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    actor = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+")
    from_assignment = models.ForeignKey("organisation.PositionAssignment", on_delete=models.PROTECT, related_name="+")
    to_assignment = models.ForeignKey("organisation.PositionAssignment", on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    note = models.TextField(blank=True)

    class Meta:
        ordering = ["correspondence", "sequence"]
        constraints = [
            models.UniqueConstraint(fields=["correspondence", "sequence"], name="unique_correspondence_step_sequence"),
            models.CheckConstraint(
                condition=(
                    Q(action="CLOSE", to_position__isnull=True, to_assignment__isnull=True)
                    | (~Q(action="CLOSE") & Q(to_position__isnull=False, to_assignment__isnull=False))
                ),
                name="correspondence_step_close_has_no_recipient",
            ),
            models.CheckConstraint(condition=~Q(action="RETURN") | ~Q(note=""), name="correspondence_step_return_has_note"),
            models.CheckConstraint(condition=Q(sequence__gte=1), name="correspondence_step_sequence_positive"),
        ]

    def __str__(self):
        return f"{self.correspondence_id}#{self.sequence} {self.action}"
