from rest_framework import serializers

from apps.geo.models import AdministrativeDivision, Country, Locality

from .models import ADDRESS_FIELDS, CONTACT_FIELDS, EmergencyContact, Profile, ProfileAddress


def _named(item):
    return None if item is None else {"id": item.pk, "name_ar": item.name_ar, "name_en": item.name_en}


class EmergencyContactSerializer(serializers.ModelSerializer):
    relationship_label = serializers.CharField(source="get_relationship_display", read_only=True)

    class Meta:
        model = EmergencyContact
        fields = ["id", *CONTACT_FIELDS, "relationship_label"]


class EmergencyContactInputSerializer(serializers.ModelSerializer):
    class Meta:
        model = EmergencyContact
        fields = list(CONTACT_FIELDS)


class AddressSerializer(serializers.ModelSerializer):
    country = serializers.SerializerMethodField()
    administrative_division = serializers.SerializerMethodField()
    locality = serializers.SerializerMethodField()
    path = serializers.SerializerMethodField()

    class Meta:
        model = ProfileAddress
        fields = [*ADDRESS_FIELDS, "path"]

    def get_country(self, item):
        return _named(item.country)

    def get_administrative_division(self, item):
        return _named(item.administrative_division)

    def get_locality(self, item):
        return _named(item.locality)

    def get_path(self, item):
        chain, node = [], item.administrative_division
        while node is not None:
            chain.insert(0, _named(node))
            node = node.parent
        return chain


class ProfileSerializer(serializers.ModelSerializer):
    gender_label = serializers.CharField(source="get_gender_display", read_only=True)
    marital_status_label = serializers.CharField(source="get_marital_status_display", read_only=True)
    nationality = serializers.SerializerMethodField()
    address = serializers.SerializerMethodField()
    emergency_contacts = EmergencyContactSerializer(many=True, read_only=True)

    class Meta:
        model = Profile
        fields = ["gender", "gender_label", "marital_status", "marital_status_label", "nationality", "address",
                  "emergency_contacts", "updated_at"]

    def get_nationality(self, item):
        return _named(item.nationality)

    def get_address(self, item):
        place = getattr(item, "address", None) if hasattr(item, "address") else None
        return AddressSerializer(place).data if place is not None else None


class AddressInputSerializer(serializers.Serializer):
    country = serializers.PrimaryKeyRelatedField(queryset=Country.objects.all(), allow_null=True, required=False)
    administrative_division = serializers.PrimaryKeyRelatedField(queryset=AdministrativeDivision.objects.all(),
                                                                 allow_null=True, required=False)
    locality = serializers.PrimaryKeyRelatedField(queryset=Locality.objects.all(), allow_null=True, required=False)
    street = serializers.CharField(max_length=255, allow_blank=True, required=False)
    alley = serializers.CharField(max_length=100, allow_blank=True, required=False)
    house_number = serializers.CharField(max_length=50, allow_blank=True, required=False)
    building_number = serializers.CharField(max_length=50, allow_blank=True, required=False)
    additional_details = serializers.CharField(allow_blank=True, required=False)


class ProfileInputSerializer(serializers.Serializer):
    gender = serializers.ChoiceField(choices=[("", "")] + list(Profile.Gender.choices), required=False)
    marital_status = serializers.ChoiceField(choices=[("", "")] + list(Profile.MaritalStatus.choices), required=False)
    nationality = serializers.PrimaryKeyRelatedField(queryset=Country.objects.all(), allow_null=True, required=False)
    address = AddressInputSerializer(required=False, allow_null=True)
    # معلومات التواصل (البريد ورقم الهاتف الأساسي)، تُحكم بقسم «contact» في سياسة الملف
    contact = serializers.DictField(child=serializers.CharField(allow_blank=True, max_length=254), required=False)
