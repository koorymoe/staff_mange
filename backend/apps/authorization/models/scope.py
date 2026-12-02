from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import Q
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel


class Scope(TimeStampedModel):

    class Type(models.TextChoices):
        GLOBAL = "GLOBAL", _("Global")
        ORGANISATION = "ORGANISATION", _("Organisation")
        UNIT = "UNIT", _("Unit")
        SUBTREE = "SUBTREE", _("Subtree")
        SELF = "SELF", _("Self")

    UNIT_ANCHORED = (Type.UNIT, Type.SUBTREE)

    scope_type = models.CharField(max_length=16, choices=Type.choices)
    organisation = models.ForeignKey(
        "organisation.Organisation", on_delete=models.PROTECT, null=True, blank=True, related_name="+"
    )
    organisation_unit = models.ForeignKey(
        "organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True, related_name="+"
    )

    class Meta:
        ordering = ["scope_type", "pk"]
        constraints = [
            models.CheckConstraint(
                condition=(
                    Q(scope_type__in=["UNIT", "SUBTREE"], organisation_unit__isnull=False, organisation__isnull=True)
                    | Q(scope_type="ORGANISATION", organisation__isnull=False, organisation_unit__isnull=True)
                    | Q(scope_type__in=["GLOBAL", "SELF"], organisation__isnull=True, organisation_unit__isnull=True)
                ),
                name="authorization_scope_anchor_matches_type",
            ),
            models.UniqueConstraint(
                fields=["scope_type", "organisation", "organisation_unit"],
                nulls_distinct=False,
                name="unique_authorization_scope",
            ),
        ]

    def __str__(self):
        if self.scope_type in self.UNIT_ANCHORED:
            return f"{self.get_scope_type_display()}: {self.organisation_unit}"
        if self.scope_type == self.Type.ORGANISATION:
            return f"{self.get_scope_type_display()}: {self.organisation}"
        return self.get_scope_type_display()

    def label(self):
        anchor = self.organisation_unit_id or self.organisation_id
        return f"{self.scope_type}:{anchor}" if anchor else self.scope_type

    def clean(self):
        super().clean()
        if self.scope_type in self.UNIT_ANCHORED:
            if not self.organisation_unit_id:
                raise ValidationError({"organisation_unit": _("A unit or subtree scope needs its unit.")})
            if self.organisation_id:
                raise ValidationError({"organisation": _("A unit or subtree scope takes no organisation.")})
        elif self.scope_type == self.Type.ORGANISATION:
            if not self.organisation_id:
                raise ValidationError({"organisation": _("An organisation scope needs its organisation.")})
            if self.organisation_unit_id:
                raise ValidationError({"organisation_unit": _("An organisation scope takes no unit.")})
        elif self.organisation_id or self.organisation_unit_id:
            raise ValidationError(_("A global or self scope takes no organisation and no unit."))
