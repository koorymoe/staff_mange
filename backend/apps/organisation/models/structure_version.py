from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import Q
from django.utils.translation import get_language
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from .organisation import Organisation


class OrganisationStructureVersion(TimeStampedModel):
    """One self-contained edition of an org tree. Restructuring never edits an existing version's units — creates+activates a new one (services.activate_structure_version); the old version stays archived."""

    organisation = models.ForeignKey(
        Organisation, on_delete=models.PROTECT, related_name="structure_versions"
    )
    name_en = models.CharField(max_length=255)
    name_ar = models.CharField(max_length=255, null=True, blank=True)
    effective_from = models.DateField()
    effective_to = models.DateField(null=True, blank=True)
    is_active = models.BooleanField(default=False)

    class Meta:
        ordering = ["-effective_from"]
        constraints = [
            models.UniqueConstraint(
                fields=["organisation"],
                condition=Q(is_active=True),
                name="unique_active_structure_version_per_organisation",
            ),
            models.CheckConstraint(
                condition=Q(is_active=False) | Q(effective_to__isnull=True),
                name="active_structure_version_has_no_effective_to",
            ),
        ]

    @property
    def name(self):
        # Stands in for modeltranslation's `name`: the active language's value, falling back to English
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return f"{self.organisation} — {self.name}"

    def clean(self):
        super().clean()
        if self.pk is not None:
            stored = (
                OrganisationStructureVersion.objects.filter(pk=self.pk)
                .values("effective_from", "effective_to", "organisation_id").first()
            )
            # Immutable once actually archived (effective_to set) — NOT simply is_active=False, since a not-yet-activated draft is also is_active=False and must stay editable. Checks the PERSISTED value so activate_structure_version()'s own archiving write still goes through.
            persisted_effective_to = stored["effective_to"] if stored else None
            if persisted_effective_to is not None:
                raise ValidationError(
                    _("This structure version was archived on %(date)s and can no longer be modified.")
                    % {"date": persisted_effective_to}
                )
            # A version stays with its organisation: its units, positions and grants anchored in it belong there
            if stored and stored["organisation_id"] != self.organisation_id:
                raise ValidationError({"organisation": _("A structure version stays with its organisation.")})
            # A predecessor is always a unit of an older version (OrganisationUnit.clean()); moving this version's date
            # — from its Admin form or through activate_structure_version(effective_from=...) — must not reverse that
            if stored and self.effective_from is not None and stored["effective_from"] != self.effective_from:
                self._check_predecessor_chronology()

    def _check_predecessor_chronology(self):
        from .unit import OrganisationUnit  # unit.py imports this module

        if self.units.filter(predecessor__structure_version__effective_from__gte=self.effective_from).exists():
            raise ValidationError({
                "effective_from": _(
                    "Units of this version have predecessors in a version dated on or after this date — "
                    "a predecessor must belong to an older version."
                )
            })
        successors = OrganisationUnit.objects.filter(predecessor__structure_version=self).exclude(structure_version=self)
        if successors.filter(structure_version__effective_from__lte=self.effective_from).exists():
            raise ValidationError({
                "effective_from": _(
                    "Units of a version dated on or before this date have their predecessors in this version — "
                    "a predecessor must belong to an older version."
                )
            })
