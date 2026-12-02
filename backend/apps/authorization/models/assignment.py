from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import F, Q
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from .catalog import Role
from .scope import Scope


class RoleAssignment(TimeStampedModel):

    profile = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, related_name="role_assignments")
    role = models.ForeignKey(Role, on_delete=models.PROTECT, related_name="assignments")
    scope = models.ForeignKey(Scope, on_delete=models.PROTECT, related_name="role_assignments")
    valid_from = models.DateField()
    valid_until = models.DateField(null=True, blank=True, help_text="Inclusive. Empty: no end.")
    is_active = models.BooleanField(default=True, editable=False)
    revoked_at = models.DateTimeField(null=True, blank=True, editable=False)
    revoke_reason = models.TextField(blank=True, editable=False)

    class Meta:
        ordering = ["-valid_from", "pk"]
        constraints = [
            models.CheckConstraint(
                condition=Q(valid_until__isnull=True) | Q(valid_until__gte=F("valid_from")),
                name="role_assignment_until_not_before_from",
            ),
            models.CheckConstraint(
                condition=Q(is_active=True, revoked_at__isnull=True) | Q(is_active=False, revoked_at__isnull=False),
                name="role_assignment_revocation_consistent",
            ),
            models.UniqueConstraint(
                fields=["profile", "role", "scope"], condition=Q(is_active=True), name="unique_active_role_assignment"
            ),
        ]

    def __str__(self):
        return f"{self.profile} — {self.role} ({self.scope})"

    def clean(self):
        super().clean()
        if self.valid_from and self.valid_until and self.valid_until < self.valid_from:
            raise ValidationError({"valid_until": _("An assignment cannot end before it starts.")})


POSITION_SCOPE_TYPES = [Scope.Type.ORGANISATION, Scope.Type.UNIT, Scope.Type.SUBTREE, Scope.Type.SELF]


class PositionRole(TimeStampedModel):

    position = models.ForeignKey(
        "organisation.Position", on_delete=models.PROTECT, null=True, blank=True, related_name="position_roles"
    )
    position_kind = models.ForeignKey(
        "organisation.PositionKind", on_delete=models.PROTECT, null=True, blank=True, related_name="position_roles"
    )
    role = models.ForeignKey(Role, on_delete=models.PROTECT, related_name="position_roles")
    scope_type = models.CharField(
        max_length=16, choices=[(value, label) for value, label in Scope.Type.choices if value in POSITION_SCOPE_TYPES],
        default=Scope.Type.UNIT,
    )
    is_active = models.BooleanField(default=True, editable=False)

    class Meta:
        ordering = ["role__code", "pk"]
        constraints = [
            models.CheckConstraint(
                condition=Q(position__isnull=False, position_kind__isnull=True)
                | Q(position__isnull=True, position_kind__isnull=False),
                name="position_role_position_xor_kind",
            ),
            models.CheckConstraint(condition=Q(scope_type__in=POSITION_SCOPE_TYPES), name="position_role_never_global"),
            models.UniqueConstraint(
                fields=["position", "role"], condition=Q(is_active=True, position__isnull=False),
                name="unique_active_position_role",
            ),
            models.UniqueConstraint(
                fields=["position_kind", "role"], condition=Q(is_active=True, position_kind__isnull=False),
                name="unique_active_position_kind_role",
            ),
        ]

    def __str__(self):
        return f"{self.position or self.position_kind} → {self.role} ({self.get_scope_type_display()})"

    def clean(self):
        super().clean()
        if bool(self.position_id) == bool(self.position_kind_id):
            raise ValidationError(_("A position role names a position or a position kind — exactly one of them."))
        if self.scope_type not in POSITION_SCOPE_TYPES:
            raise ValidationError({"scope_type": _("A position confers no global scope.")})
