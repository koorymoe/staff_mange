from rest_framework import serializers

from .models import AdministrativeDivision, AdministrativeDivisionType, Continent, Country, Locality

NAMES = ["id", "code", "name_ar", "name_en", "is_active"]


class ContinentSerializer(serializers.ModelSerializer):
    class Meta:
        model = Continent
        fields = NAMES
        read_only_fields = fields


class CountrySerializer(serializers.ModelSerializer):
    class Meta:
        model = Country
        fields = [*NAMES, "continent"]
        read_only_fields = fields


class AdministrativeDivisionTypeSerializer(serializers.ModelSerializer):
    class Meta:
        model = AdministrativeDivisionType
        fields = NAMES
        read_only_fields = fields


class AdministrativeDivisionSerializer(serializers.ModelSerializer):
    division_type = AdministrativeDivisionTypeSerializer(read_only=True)
    has_children = serializers.BooleanField(
        read_only=True, help_text="True while the division has child divisions; otherwise offer its localities."
    )

    class Meta:
        model = AdministrativeDivision
        fields = [*NAMES, "country", "parent", "division_type", "has_children"]
        read_only_fields = fields


class LocalitySerializer(serializers.ModelSerializer):
    class Meta:
        model = Locality
        fields = [*NAMES, "administrative_division"]
        read_only_fields = fields
