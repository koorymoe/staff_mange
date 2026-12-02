from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import F, Q
from django.utils.translation import get_language
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from .structure_version import OrganisationStructureVersion
from .unit_type import OrganisationUnitType


def ancestor_chain(node, nodes_by_id=None):
    chain, seen, current = [], {node.pk}, node
    while current.parent_id is not None:
        parent = nodes_by_id.get(current.parent_id) if nodes_by_id is not None else None
        if parent is None:
            parent = current.parent
        if parent.pk in seen:
            return chain[::-1], True
        seen.add(parent.pk)
        chain.append(parent)
        current = parent
    return chain[::-1], False


def path_label(node, nodes_by_id=None):
    ancestors, cut_short = ancestor_chain(node, nodes_by_id)
    separator = " ← " if get_language() == "ar" else " → "
    label = separator.join(item.name for item in [*ancestors, node])
    return f"…{separator}{label}" if cut_short else label


def first_inactive_in_chain(unit):
    seen = set()
    current = unit
    while current is not None:
        if not current.is_active:
            return current
        if current.pk in seen:
            break
        seen.add(current.pk)
        current = current.parent
    return None


class OrganisationUnit(TimeStampedModel):

    structure_version = models.ForeignKey(
        OrganisationStructureVersion, on_delete=models.PROTECT, related_name="units"
    )
    parent = models.ForeignKey(
        "self", on_delete=models.PROTECT, null=True, blank=True, related_name="children"
    )
    unit_type = models.ForeignKey(
        OrganisationUnitType, on_delete=models.PROTECT, related_name="units"
    )
    predecessor = models.ForeignKey(
        "self",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="successors",
        help_text="The unit in an older structure version this one evolved from, if any.",
    )
    name_en = models.CharField(max_length=255)
    name_ar = models.CharField(max_length=255, null=True, blank=True)
    code = models.SlugField(max_length=100)
    is_active = models.BooleanField(default=True)
    sort_order = models.IntegerField(
        default=0, help_text="Display order among sibling units — carries no authorization meaning."
    )
    # إعدادات إدارية يحددها مدير النظام لكل وحدة. لا تمنع الحفظ أبداً، ولا تمنح أي صلاحية.
    requires_head = models.BooleanField(
        default=False, help_text="The unit is expected to have a head (a leadership position someone holds). Never blocks saving."
    )
    requires_official_email = models.BooleanField(
        default=False, help_text="The unit is expected to have its own official email address. Never blocks saving."
    )
    official_email = models.EmailField(blank=True, help_text="The unit's own official email address, when it has one.")

    class Meta:
        ordering = ["structure_version", "name_en"]
        constraints = [
            models.UniqueConstraint(
                fields=["structure_version"],
                condition=Q(parent__isnull=True),
                name="unique_root_per_structure_version",
            ),
            models.UniqueConstraint(
                fields=["structure_version", "code"],
                name="unique_unit_code_per_structure_version",
            ),
            models.CheckConstraint(
                condition=~Q(parent_id=F("id")),
                name="organisation_unit_parent_not_self",
            ),
            models.CheckConstraint(
                condition=~Q(predecessor_id=F("id")),
                name="organisation_unit_predecessor_not_self",
            ),
        ]

    @property
    def name(self):
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return self.name

    def ancestors(self, nodes_by_id=None):
        return ancestor_chain(self, nodes_by_id)[0]

    def path(self, nodes_by_id=None):
        return [*self.ancestors(nodes_by_id), self]

    def path_label(self, nodes_by_id=None):
        return path_label(self, nodes_by_id)

    def clean(self):
        super().clean()
        stored = (
            OrganisationUnit.objects.filter(pk=self.pk).values("structure_version_id", "parent_id", "is_active").first()
            if self.pk is not None
            else None
        )
        version_ids = {self.structure_version_id, stored and stored["structure_version_id"]} - {None}
        if OrganisationStructureVersion.objects.filter(pk__in=version_ids, effective_to__isnull=False).exists():
            raise ValidationError(
                _("This unit's structure version is archived and cannot be modified.")
            )
        if stored is not None and stored["structure_version_id"] != self.structure_version_id:
            raise ValidationError(
                {"structure_version": _("A unit cannot be moved to another structure version.")}
            )
        parent_changed = stored is None or stored["parent_id"] != self.parent_id
        reactivated = stored is not None and not stored["is_active"] and self.is_active
        if self.parent_id is not None:
            if self.pk is not None and self.parent_id == self.pk:
                raise ValidationError({"parent": _("A unit cannot be its own parent.")})
            if self.parent.structure_version_id != self.structure_version_id:
                raise ValidationError(
                    {"parent": _("Parent must belong to the same structure version as this unit.")}
                )
            if self.pk is not None:
                seen = set()
                ancestor = self.parent
                while ancestor is not None:
                    if ancestor.pk == self.pk:
                        raise ValidationError({"parent": _("This move would create a circular reference.")})
                    if ancestor.pk in seen:
                        break
                    seen.add(ancestor.pk)
                    ancestor = ancestor.parent
            if (parent_changed or reactivated) and self.is_active:
                blocker = first_inactive_in_chain(self.parent)
                if blocker is not None:
                    raise ValidationError(
                        {
                            "parent": _("Cannot place an active unit under inactive unit '%(unit)s'.")
                            % {"unit": blocker}
                        }
                    )
        if self.predecessor_id is not None:
            if self.pk is not None and self.predecessor_id == self.pk:
                raise ValidationError({"predecessor": _("A unit cannot be its own predecessor.")})
            if self.predecessor.structure_version_id == self.structure_version_id:
                raise ValidationError(
                    {"predecessor": _("Predecessor must belong to a different structure version.")}
                )
            if self.structure_version_id is None:
                return
            previous, current = self.predecessor.structure_version, self.structure_version
            if previous.organisation_id != current.organisation_id:
                raise ValidationError(
                    {"predecessor": _("Predecessor must belong to a structure version of the same organisation.")}
                )
            if previous.effective_from >= current.effective_from:
                raise ValidationError(
                    {"predecessor": _("Predecessor must belong to an older structure version (an earlier effective date).")}
                )
