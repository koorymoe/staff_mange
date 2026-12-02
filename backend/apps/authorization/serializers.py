from rest_framework import serializers

from .models import POSITION_SCOPE_TYPES, Permission, PositionRole, Role, RoleAssignment, Scope


class PermissionSerializer(serializers.ModelSerializer):
    class Meta:
        model = Permission
        fields = ["id", "code", "name_en", "name_ar", "description", "is_active"]
        read_only_fields = fields


class PermissionSectionSerializer(serializers.Serializer):
    section = serializers.CharField()
    label = serializers.CharField()
    count = serializers.IntegerField()
    permissions = PermissionSerializer(many=True)


class RoleSerializer(serializers.ModelSerializer):
    permissions = serializers.SerializerMethodField()
    active_assignments = serializers.IntegerField(read_only=True)

    class Meta:
        model = Role
        fields = ["id", "code", "name_en", "name_ar", "description", "is_active", "is_template", "section", "permissions",
                  "active_assignments"]
        read_only_fields = fields

    def get_permissions(self, role) -> list[str]:
        return sorted(link.permission.code for link in role.role_permissions.all() if link.is_active)


class RoleCreateSerializer(serializers.Serializer):
    code = serializers.SlugField(max_length=100)
    name_en = serializers.CharField(max_length=150)
    name_ar = serializers.CharField(max_length=150, required=False, allow_blank=True, default="")
    description = serializers.CharField(required=False, allow_blank=True, default="")


class RoleTemplateSerializer(serializers.Serializer):
    is_template = serializers.BooleanField()
    section = serializers.CharField(max_length=50, required=False, allow_blank=True, default="")


class PermissionRefSerializer(serializers.Serializer):
    permission = serializers.IntegerField(min_value=1)


class ScopeSerializer(serializers.ModelSerializer):
    organisation = serializers.SerializerMethodField()
    organisation_unit = serializers.SerializerMethodField()

    class Meta:
        model = Scope
        fields = ["id", "scope_type", "organisation", "organisation_unit"]
        read_only_fields = fields

    def get_organisation(self, scope) -> dict | None:
        row = scope.organisation
        return None if row is None else {"id": row.pk, "code": row.code, "name_en": row.name_en, "name_ar": row.name_ar}

    def get_organisation_unit(self, scope) -> dict | None:
        row = scope.organisation_unit
        return None if row is None else {"id": row.pk, "code": row.code, "name_en": row.name_en, "name_ar": row.name_ar}


class RoleAssignmentSerializer(serializers.ModelSerializer):
    role = serializers.SerializerMethodField()
    person = serializers.SerializerMethodField()
    scope = ScopeSerializer(read_only=True)

    class Meta:
        model = RoleAssignment
        fields = ["id", "role", "person", "scope", "valid_from", "valid_until", "is_active", "revoked_at", "revoke_reason"]
        read_only_fields = fields

    def get_role(self, assignment) -> dict:
        role = assignment.role
        return {"id": role.pk, "code": role.code, "name_en": role.name_en, "name_ar": role.name_ar}

    def get_person(self, assignment) -> dict:
        profile = assignment.profile
        return {"user_id": profile.user_id, "username": profile.user.username, "name": profile.name}


class RoleAssignmentCreateSerializer(serializers.Serializer):

    role = serializers.IntegerField(min_value=1)
    user = serializers.IntegerField(min_value=1)
    scope_type = serializers.ChoiceField(choices=Scope.Type.choices)
    organisation = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)
    organisation_unit = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)
    valid_from = serializers.DateField(required=False, allow_null=True, default=None)
    valid_until = serializers.DateField(required=False, allow_null=True, default=None)


class RevokeSerializer(serializers.Serializer):
    reason = serializers.CharField()


class AnchorSerializer(serializers.Serializer):
    id = serializers.IntegerField()
    code = serializers.CharField()
    name_en = serializers.CharField()
    name_ar = serializers.CharField(allow_null=True)


class PositionRoleSerializer(serializers.ModelSerializer):
    role = serializers.SerializerMethodField()
    position = serializers.SerializerMethodField()
    position_kind = serializers.SerializerMethodField()

    class Meta:
        model = PositionRole
        fields = ["id", "role", "position", "position_kind", "scope_type", "is_active"]
        read_only_fields = fields

    def get_role(self, link) -> dict:
        role = link.role
        return {"id": role.pk, "code": role.code, "name_en": role.name_en, "name_ar": role.name_ar}

    def get_position(self, link) -> dict | None:
        position = link.position
        if position is None:
            return None
        unit = position.unit
        return {"id": position.pk, "code": position.code, "name_en": position.name_en, "name_ar": position.name_ar,
                "unit": {"id": unit.pk, "name_en": unit.name_en, "name_ar": unit.name_ar} if unit else None}

    def get_position_kind(self, link) -> dict | None:
        kind = link.position_kind
        return None if kind is None else {"id": kind.pk, "code": kind.code, "name_en": kind.name_en, "name_ar": kind.name_ar}


class PositionRoleCreateSerializer(serializers.Serializer):
    role = serializers.IntegerField(min_value=1)
    scope_type = serializers.ChoiceField(choices=[str(choice) for choice in POSITION_SCOPE_TYPES])
    position = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)
    position_kind = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)

    def validate(self, data):
        if (data["position"] is None) == (data["position_kind"] is None):
            raise serializers.ValidationError({"position": "اختر منصباً بعينه أو نوع منصب، واحداً منهما فقط."})
        return data
