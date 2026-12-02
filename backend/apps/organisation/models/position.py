from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import F, Q
from django.utils.translation import get_language
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from .unit import _first_inactive_in_chain, ancestor_chain, path_label


class Position(TimeStampedModel):
    """A position, optionally placed as a node in the position tree. `unit` answers "where does this position sit" (an OrganisationUnit); `parent` answers "who does it report to" (another Position, possibly in a different unit — e.g. a department head in the department's unit reporting to the dean in the college's unit). The two trees are independent: OrganisationUnit.parent is the organisational structure, Position.parent the chain of administrative authority. No stored level/is_root — always derived from `parent`.

    `kind`/`unit`/`parent` are nullable so a general Position that predates the position tree stays valid. Once a Position has a `unit`, every PositionAssignment of it must be in that same unit (see PositionAssignment.clean()).

    SECURITY: clean() is the ONLY place parent/unit integrity (no self-parent, no cycles, same structure version, no archived/inactive unit, no stranded assignments) is checked — QuerySet.update()/bulk_create()/raw SQL never call clean() and MUST NOT be used to write these fields; only apps.organisation.services or full_clean()+save() may. Self-parenting also has a DB CheckConstraint as backstop.
    """

    code = models.SlugField(max_length=50, unique=True)
    name_en = models.CharField(max_length=100)
    name_ar = models.CharField(max_length=100, null=True, blank=True)
    is_leadership = models.BooleanField(default=False)
    is_active = models.BooleanField(default=True)
    # False: one holder at a time per seat (the position in a unit) — REGULAR periods may not overlap, nor ACTING ones,
    # and an ACTING holder stands in for the REGULAR one. True: any number of REGULAR holders, and no ACTING at all.
    # Changed through services.save_position() only, which keeps every current and future assignment in line with it
    allows_multiple_holders = models.BooleanField(
        default=False,
        help_text="Several people may hold this position in the same unit at the same time (no acting holders then).",
    )

    kind = models.ForeignKey(
        "organisation.PositionKind",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="positions",
        help_text="Generic type shared across units (e.g. every dean's position) — see PositionKind.",
    )
    unit = models.ForeignKey(
        "organisation.OrganisationUnit",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="positions",
        help_text="Where this position sits. Empty for a general position not yet placed in the tree.",
    )
    parent = models.ForeignKey(
        "self",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="children",
        help_text="The position this one reports to administratively — may belong to a different unit.",
    )
    authority_rank = models.IntegerField(
        default=0, help_text="Administrative authority level — a plain integer, no enforced meaning yet."
    )
    sort_order = models.IntegerField(default=0, help_text="Display ordering only — carries no authorization meaning.")

    class Meta:
        ordering = ["name_en"]
        constraints = [
            # Deeper cycles need reading other rows, so they stay Python-only (clean()); self-parenting alone is cheap to enforce at the DB level too — same split as OrganisationUnit.
            models.CheckConstraint(condition=~Q(parent_id=F("id")), name="position_parent_not_self"),
        ]

    @property
    def name(self):
        # Stands in for modeltranslation's `name`: the active language's value, falling back to English
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name

    def ancestors(self, nodes_by_id=None):
        """The reporting chain above this position, top first — derived from `parent`, never stored."""
        return ancestor_chain(self, nodes_by_id)[0]

    def path(self, nodes_by_id=None):
        return [*self.ancestors(nodes_by_id), self]

    def path_label(self, nodes_by_id=None):
        return path_label(self, nodes_by_id)

    def _version_above(self):
        """Structure version of the nearest position above this one that sits in a unit — positions without a unit
        are passed through, so they never break the chain's version consistency."""
        seen, ancestor = {self.pk}, self.parent
        while ancestor is not None and ancestor.pk not in seen:
            if ancestor.unit_id is not None:
                return ancestor.unit.structure_version_id
            seen.add(ancestor.pk)
            ancestor = ancestor.parent
        return None

    def _versions_below(self):
        """Structure versions of the nearest positions below this one that sit in a unit, again passing through
        positions without one. Positions further down already agree with those (checked when they were saved)."""
        if self.pk is None:
            return set()
        versions, seen, frontier = set(), {self.pk}, [self.pk]
        while frontier:
            rows = Position.objects.filter(parent_id__in=frontier).exclude(pk__in=seen)
            frontier = []
            for pk, version_id in rows.values_list("pk", "unit__structure_version_id"):
                seen.add(pk)
                if version_id is None:
                    frontier.append(pk)
                else:
                    versions.add(version_id)
        return versions

    def clean(self):
        super().clean()
        stored = (
            Position.objects.filter(pk=self.pk).values("parent_id", "is_active").first() if self.pk is not None else None
        )
        if self.parent_id is not None:
            if self.pk is not None and self.parent_id == self.pk:
                raise ValidationError({"parent": _("A position cannot be its own parent.")})
            seen = set()
            ancestor = self.parent
            while ancestor is not None:
                if self.pk is not None and ancestor.pk == self.pk:
                    raise ValidationError({"parent": _("This move would create a circular reference.")})
                if ancestor.pk in seen:
                    break
                seen.add(ancestor.pk)
                ancestor = ancestor.parent
            # Same rule as for units: checked when newly placed, re-parented or re-activated, never retroactively
            # when a position above is deactivated later
            parent_changed = stored is None or stored["parent_id"] != self.parent_id
            reactivated = stored is not None and not stored["is_active"] and self.is_active
            if self.is_active and (parent_changed or reactivated):
                blocker = _first_inactive_in_chain(self.parent)
                if blocker is not None:
                    raise ValidationError(
                        {"parent": _("Cannot place an active position under inactive position '%(position)s'.")
                         % {"position": blocker}}
                    )
        self._check_structure_version_chain()
        if self.unit_id is None:
            return
        if self.is_active:
            if self.unit.structure_version.effective_to is not None:
                raise ValidationError(
                    {"unit": _("Cannot place an active position in a unit whose structure version is archived.")}
                )
            blocker = _first_inactive_in_chain(self.unit)
            if blocker is not None:
                raise ValidationError(
                    {"unit": _("Cannot place an active position under inactive unit '%(unit)s'.") % {"unit": blocker}}
                )

    def _check_structure_version_chain(self):
        """Every position in one reporting line that sits in a unit belongs to the same structure version. A position
        without a unit has no version of its own, so the check runs through it to the nearest placed positions above
        and below — an unplaced position can never join two versions."""
        above = self._version_above() if self.parent_id is not None else None
        below = self._versions_below()
        own = self.unit.structure_version_id if self.unit_id is not None else None
        if own is not None:
            if above is not None and above != own:
                raise ValidationError(
                    {"parent": _("Parent position must belong to the same structure version as this position's unit.")}
                )
            if below - {own}:
                raise ValidationError(
                    {"unit": _("Positions reporting to this one sit in another structure version.")}
                )
        elif len(below | ({above} - {None})) > 1:
            raise ValidationError(
                {"parent": _("This would join positions from different structure versions in one reporting line.")}
            )
