from rest_framework import serializers

from .models import ContactMethod, ContactMethodType


class ContactMethodTypeSerializer(serializers.ModelSerializer):
    class Meta:
        model = ContactMethodType
        fields = ["id", "code", "name_en", "name_ar", "is_active"]
        read_only_fields = fields


class ContactMethodSerializer(serializers.ModelSerializer):
    contact_method_type = ContactMethodTypeSerializer(read_only=True)
    resolved_value = serializers.CharField(read_only=True, help_text="The value, or the referenced phone number.")

    class Meta:
        model = ContactMethod
        fields = ["id", "profile", "contact_method_type", "value", "phone_number", "resolved_value", "is_active",
                  "created_at", "updated_at"]
        read_only_fields = fields


class ContactMethodCreateSerializer(serializers.Serializer):

    profile = serializers.IntegerField(required=False, min_value=1)
    contact_method_type = serializers.IntegerField(min_value=1)
    value = serializers.CharField(required=False, allow_blank=True, default="", max_length=255)
    phone_number = serializers.IntegerField(required=False, allow_null=True, min_value=1, default=None)


class ContactMethodUpdateSerializer(serializers.Serializer):

    contact_method_type = serializers.IntegerField(required=False, min_value=1)
    value = serializers.CharField(required=False, allow_blank=True, max_length=255)
    phone_number = serializers.IntegerField(required=False, allow_null=True, min_value=1)
