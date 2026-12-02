from drf_spectacular.utils import extend_schema_field
from rest_framework import serializers

from .models import Document, DocumentType


class DocumentTypeSerializer(serializers.ModelSerializer):
    class Meta:
        model = DocumentType
        fields = ["id", "code", "name_ar", "name_en"]
        read_only_fields = fields


class ReviewerSerializer(serializers.Serializer):
    id = serializers.IntegerField()
    display_name = serializers.CharField()


class DocumentSerializer(serializers.ModelSerializer):

    document_type = DocumentTypeSerializer(read_only=True)
    has_file = serializers.SerializerMethodField()
    verified_by = serializers.SerializerMethodField()

    class Meta:
        model = Document
        fields = [
            "id", "profile", "document_type", "document_number", "issue_date", "expiry_date", "issuing_authority",
            "verification_status", "verified_by", "verified_at", "verification_note", "is_active", "has_file",
            "created_at", "updated_at",
        ]
        read_only_fields = fields

    def get_has_file(self, document) -> bool:
        return bool(document.file.name)

    @extend_schema_field(ReviewerSerializer(allow_null=True))
    def get_verified_by(self, document):
        user = document.verified_by
        if user is None:
            return None
        profile = getattr(user, "profile", None)
        return {"id": user.pk, "display_name": profile.name if profile is not None else user.get_username()}


class DocumentUploadSerializer(serializers.Serializer):

    document_type = serializers.PrimaryKeyRelatedField(queryset=DocumentType.objects.all())
    file = serializers.FileField()
    document_number = serializers.CharField(max_length=100, required=False, allow_blank=True, default="")
    issue_date = serializers.DateField(required=False, allow_null=True, default=None)
    expiry_date = serializers.DateField(required=False, allow_null=True, default=None)
    issuing_authority = serializers.CharField(max_length=255, required=False, allow_blank=True, default="")


class ReviewSerializer(serializers.Serializer):
    note = serializers.CharField(max_length=500, required=False, allow_blank=True, default="")
