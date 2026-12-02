from django.db import models
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from ..conditions import validate_params
from .catalog import RolePermission


class Condition(TimeStampedModel):

    class Type(models.TextChoices):
        TIME_WINDOW = "TIME_WINDOW", _("Time window")
        OWNERSHIP = "OWNERSHIP", _("Ownership")
        RESOURCE_STATE = "RESOURCE_STATE", _("Resource state")
        ORG_RELATION = "ORG_RELATION", _("Organisational relation")

    name = models.CharField(max_length=150, blank=True)
    condition_type = models.CharField(max_length=32, choices=Type.choices)
    params = models.JSONField(default=dict, blank=True)
    is_active = models.BooleanField(default=True, editable=False)

    class Meta:
        ordering = ["condition_type", "pk"]

    def __str__(self):
        return self.name or f"{self.get_condition_type_display()} #{self.pk}"

    def clean(self):
        super().clean()
        validate_params(self.condition_type, self.params)


class RolePermissionCondition(TimeStampedModel):

    role_permission = models.ForeignKey(RolePermission, on_delete=models.PROTECT, related_name="conditions")
    condition = models.ForeignKey(Condition, on_delete=models.PROTECT, related_name="role_permissions")
    is_active = models.BooleanField(default=True, editable=False)

    class Meta:
        ordering = ["pk"]
        constraints = [
            models.UniqueConstraint(fields=["role_permission", "condition"], name="unique_role_permission_condition")
        ]

    def __str__(self):
        return f"{self.role_permission} :: {self.condition}"
