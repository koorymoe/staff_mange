from django.core.validators import RegexValidator
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel

CODE_PATTERN = r"^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$"
validate_code = RegexValidator(
    CODE_PATTERN, "A code looks like 'app.action' (lowercase letters, digits and underscores, at least one dot)."
)


class Permission(TimeStampedModel):

    code = models.CharField(max_length=150, unique=True, validators=[validate_code])
    name_en = models.CharField(max_length=150)
    name_ar = models.CharField(max_length=150, blank=True)
    description = models.TextField(blank=True)
    is_active = models.BooleanField(default=True, editable=False)

    class Meta:
        ordering = ["code"]
        constraints = [models.CheckConstraint(condition=Q(code__regex=CODE_PATTERN), name="authorization_permission_code_format")]

    def __str__(self):
        return self.code


class Role(TimeStampedModel):

    code = models.SlugField(max_length=100, unique=True)
    name_en = models.CharField(max_length=150)
    name_ar = models.CharField(max_length=150, blank=True)
    description = models.TextField(blank=True)
    is_active = models.BooleanField(default=True, editable=False)
    # نموذج جاهز: دور يُختار عند إضافة موظف (مثل «موظف مخزن»)، ويتعدل من الواجهة مثل أي دور
    is_template = models.BooleanField(default=False)
    # القسم الذي يخصه: أول جزء من رموز صلاحياته (inventory، archive، hr...)، فارغ = عام
    section = models.CharField(max_length=50, blank=True)

    class Meta:
        ordering = ["code"]

    def __str__(self):
        return self.code


class RolePermission(TimeStampedModel):

    role = models.ForeignKey(Role, on_delete=models.PROTECT, related_name="role_permissions")
    permission = models.ForeignKey(Permission, on_delete=models.PROTECT, related_name="role_permissions")
    is_active = models.BooleanField(default=True, editable=False)

    class Meta:
        ordering = ["role__code", "permission__code"]
        constraints = [models.UniqueConstraint(fields=["role", "permission"], name="unique_role_permission")]

    def __str__(self):
        return f"{self.role} → {self.permission}"
