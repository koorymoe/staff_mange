from rest_framework import serializers

from .models import Correspondence, CorrespondenceRouteStep, CorrespondenceType


class CorrespondenceTypeSerializer(serializers.ModelSerializer):
    class Meta:
        model = CorrespondenceType
        fields = ["id", "code", "name_en", "name_ar", "is_active"]
        read_only_fields = fields


class CorrespondenceRouteStepSerializer(serializers.ModelSerializer):
    class Meta:
        model = CorrespondenceRouteStep
        fields = ["sequence", "action", "from_position", "to_position", "actor", "from_assignment", "to_assignment",
                  "note", "created_at"]
        read_only_fields = fields


class CorrespondenceSerializer(serializers.ModelSerializer):
    route_steps = CorrespondenceRouteStepSerializer(many=True, read_only=True)

    class Meta:
        model = Correspondence
        fields = ["id", "subject", "body", "correspondence_type", "sender_position", "requested_target_position",
                  "current_recipient_position", "structure_version", "status", "created_by", "closed_at", "created_at",
                  "updated_at", "route_steps"]
        read_only_fields = fields


class SendCorrespondenceSerializer(serializers.Serializer):
    sender_position = serializers.IntegerField(min_value=1)
    target_position = serializers.IntegerField(min_value=1)
    subject = serializers.CharField(max_length=255)
    body = serializers.CharField()
    correspondence_type = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)


class CorrespondenceNoteSerializer(serializers.Serializer):
    note = serializers.CharField(required=False, allow_blank=True, default="")
