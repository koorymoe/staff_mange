from rest_framework import serializers

from apps.geo.models import AdministrativeDivision, Country, Locality

from .models import Institution, InstitutionAlias, InstitutionLeadership, InstitutionLeadershipPosition, InstitutionType

LOOKUP_FIELDS = ["id", "code", "name_ar", "name_en", "is_active"]


class InstitutionTypeSerializer(serializers.ModelSerializer):
    class Meta:
        model = InstitutionType
        fields = LOOKUP_FIELDS
        read_only_fields = fields


class InstitutionLeadershipPositionSerializer(serializers.ModelSerializer):
    class Meta:
        model = InstitutionLeadershipPosition
        fields = LOOKUP_FIELDS
        read_only_fields = fields


class CountryReferenceSerializer(serializers.ModelSerializer):
    class Meta:
        model = Country
        fields = ["id", "code", "name_ar", "name_en"]
        read_only_fields = fields


class AdministrativeDivisionReferenceSerializer(serializers.ModelSerializer):
    class Meta:
        model = AdministrativeDivision
        fields = ["id", "code", "name_ar", "name_en", "parent"]
        read_only_fields = fields


class LocalityReferenceSerializer(serializers.ModelSerializer):
    class Meta:
        model = Locality
        fields = ["id", "code", "name_ar", "name_en"]
        read_only_fields = fields


class InstitutionAliasSerializer(serializers.ModelSerializer):
    class Meta:
        model = InstitutionAlias
        fields = ["id", "alias"]
        read_only_fields = fields


class InstitutionLeadershipSerializer(serializers.ModelSerializer):
    position = InstitutionLeadershipPositionSerializer(read_only=True)
    is_current = serializers.BooleanField(read_only=True)

    class Meta:
        model = InstitutionLeadership
        fields = ["id", "institution", "position", "full_name_ar", "full_name_en", "start_date", "end_date", "is_current"]
        read_only_fields = fields


class InstitutionSerializer(serializers.ModelSerializer):
    institution_type = InstitutionTypeSerializer(read_only=True)
    country = CountryReferenceSerializer(read_only=True)
    administrative_division = AdministrativeDivisionReferenceSerializer(read_only=True)
    locality = LocalityReferenceSerializer(read_only=True)
    aliases = InstitutionAliasSerializer(many=True, read_only=True)
    current_leadership = InstitutionLeadershipSerializer(many=True, read_only=True)

    class Meta:
        model = Institution
        fields = [
            "id",
            "institution_type",
            "name_ar",
            "name_en",
            "established_year",
            "country",
            "administrative_division",
            "locality",
            "is_active",
            "parent",
            "aliases",
            "current_leadership",
            "created_at",
            "updated_at",
        ]
        read_only_fields = fields
