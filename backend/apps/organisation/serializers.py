from rest_framework import serializers

from .models import (
    Organisation,
    OrganisationStructureVersion,
    OrganisationUnit,
    OrganisationUnitType,
    Position,
    PositionAssignment,
    PositionKind,
)

# Shapes only: who may read or change the structure is views.py's permission classes and services.py's own rules.


class OrganisationSerializer(serializers.ModelSerializer):
    class Meta:
        model = Organisation
        fields = ["id", "code", "name_en", "name_ar", "is_active"]
        read_only_fields = fields


class StructureVersionSerializer(serializers.ModelSerializer):
    class Meta:
        model = OrganisationStructureVersion
        fields = ["id", "organisation", "name_en", "name_ar", "effective_from", "effective_to", "is_active"]
        read_only_fields = fields


class StructureVersionCreateSerializer(serializers.Serializer):
    organisation = serializers.IntegerField(min_value=1)
    name_en = serializers.CharField(max_length=255)
    name_ar = serializers.CharField(max_length=255, required=False, allow_blank=True, default="")
    effective_from = serializers.DateField()


class ActivateVersionSerializer(serializers.Serializer):
    effective_from = serializers.DateField(required=False, allow_null=True, default=None)


class LookupSerializer(serializers.Serializer):
    id = serializers.IntegerField()
    code = serializers.CharField()
    name_en = serializers.CharField()
    name_ar = serializers.CharField(allow_null=True)
    is_active = serializers.BooleanField()


class UnitTypeSerializer(serializers.ModelSerializer):
    class Meta:
        model = OrganisationUnitType
        fields = ["id", "code", "name_en", "name_ar", "is_active"]
        read_only_fields = fields


class PositionKindSerializer(serializers.ModelSerializer):
    class Meta:
        model = PositionKind
        fields = ["id", "code", "name_en", "name_ar", "is_leadership"]
        read_only_fields = fields


class UnitSerializer(serializers.ModelSerializer):
    class Meta:
        model = OrganisationUnit
        fields = ["id", "structure_version", "parent", "unit_type", "code", "name_en", "name_ar", "is_active"]
        read_only_fields = fields


class UnitCreateSerializer(serializers.Serializer):
    structure_version = serializers.IntegerField(min_value=1)
    unit_type = serializers.IntegerField(min_value=1)
    parent = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)
    code = serializers.SlugField(max_length=100)
    name_en = serializers.CharField(max_length=255)
    name_ar = serializers.CharField(max_length=255, required=False, allow_blank=True, default="")


class UnitUpdateSerializer(serializers.Serializer):
    unit_type = serializers.IntegerField(min_value=1, required=False)
    code = serializers.SlugField(max_length=100, required=False)
    name_en = serializers.CharField(max_length=255, required=False)
    name_ar = serializers.CharField(max_length=255, required=False, allow_blank=True)


class MoveUnitSerializer(serializers.Serializer):
    parent = serializers.IntegerField(min_value=1, allow_null=True)


class PositionSerializer(serializers.ModelSerializer):
    holders = serializers.SerializerMethodField()

    class Meta:
        model = Position
        fields = [
            "id", "code", "name_en", "name_ar", "kind", "unit", "parent", "authority_rank", "sort_order", "is_leadership",
            "allows_multiple_holders", "is_active", "holders",
        ]
        read_only_fields = fields

    def get_holders(self, position) -> list[dict]:
        # The current assignments the view prefetched (`current_assignments`); none when it did not
        rows = getattr(position, "current_assignments", [])
        return [{"assignment": row.pk, "user_id": row.profile.user_id, "name": row.profile.name, "type": row.assignment_type} for row in rows]


class PositionCreateSerializer(serializers.Serializer):
    code = serializers.SlugField(max_length=50)
    name_en = serializers.CharField(max_length=100)
    name_ar = serializers.CharField(max_length=100, required=False, allow_blank=True, default="")
    kind = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)
    unit = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)
    parent = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)
    authority_rank = serializers.IntegerField(required=False, default=0)
    is_leadership = serializers.BooleanField(required=False, default=False)


class PositionUpdateSerializer(serializers.Serializer):
    code = serializers.SlugField(max_length=50, required=False)
    name_en = serializers.CharField(max_length=100, required=False)
    name_ar = serializers.CharField(max_length=100, required=False, allow_blank=True)
    kind = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    parent = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    authority_rank = serializers.IntegerField(required=False)
    is_leadership = serializers.BooleanField(required=False)


class AssignmentSerializer(serializers.ModelSerializer):
    person = serializers.SerializerMethodField()
    position = serializers.SerializerMethodField()
    organisation_unit = serializers.SerializerMethodField()

    class Meta:
        model = PositionAssignment
        fields = [
            "id", "person", "position", "organisation_unit", "assignment_type", "start_date", "end_date", "is_active",
            "cancelled_at", "cancellation_reason",
        ]
        read_only_fields = fields

    def get_person(self, assignment) -> dict:
        profile = assignment.profile
        return {"user_id": profile.user_id, "username": profile.user.username, "name": profile.name}

    def get_position(self, assignment) -> dict:
        row = assignment.position
        return {"id": row.pk, "code": row.code, "name_en": row.name_en, "name_ar": row.name_ar}

    def get_organisation_unit(self, assignment) -> dict:
        row = assignment.organisation_unit
        return {"id": row.pk, "code": row.code, "name_en": row.name_en, "name_ar": row.name_ar}


class AssignmentCreateSerializer(serializers.Serializer):
    user = serializers.IntegerField(min_value=1)
    position = serializers.IntegerField(min_value=1)
    start_date = serializers.DateField()
    end_date = serializers.DateField(required=False, allow_null=True, default=None)
    assignment_type = serializers.ChoiceField(choices=PositionAssignment.Type.choices, required=False,
                                              default=PositionAssignment.Type.REGULAR)
    # A general position (with no unit of its own) is held at a seat named here
    organisation_unit = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)


class EndAssignmentSerializer(serializers.Serializer):
    end_date = serializers.DateField(required=False, allow_null=True, default=None)


class CancelAssignmentSerializer(serializers.Serializer):
    reason = serializers.CharField()
