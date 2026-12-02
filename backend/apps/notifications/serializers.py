from rest_framework import serializers

from .models import Notification, NotificationAttachment, NotificationAudience, NotificationDelivery


def person(user):
    profile = getattr(user, "profile", None)
    return (profile.name if profile is not None else "") or user.get_username()


class AudienceSerializer(serializers.ModelSerializer):
    label = serializers.SerializerMethodField()

    class Meta:
        model = NotificationAudience
        fields = ["kind", "label", "include_descendants"]

    def get_label(self, audience):
        if audience.unit_id:
            return audience.unit.name
        if audience.position_id:
            return audience.position.name_ar or audience.position.name_en
        if audience.user_type_id:
            return audience.user_type.name
        if audience.user_id:
            return person(audience.user)
        return audience.get_kind_display()


class AttachmentSerializer(serializers.ModelSerializer):
    is_image = serializers.BooleanField(read_only=True)

    class Meta:
        model = NotificationAttachment
        fields = ["id", "name", "size", "is_image"]


class NotificationSerializer(serializers.ModelSerializer):
    sender_name = serializers.SerializerMethodField()
    attachments = AttachmentSerializer(many=True, read_only=True)
    status = serializers.CharField(read_only=True)

    class Meta:
        model = Notification
        fields = ["id", "title", "body", "priority", "category", "sender_name", "sender_title",
                  "requires_acknowledgement", "send_email", "publish_at", "expires_at", "status", "attachments", "source", "link"]

    def get_sender_name(self, notification):
        return person(notification.sender)


class InboxSerializer(serializers.ModelSerializer):
    notification = NotificationSerializer(read_only=True)

    class Meta:
        model = NotificationDelivery
        fields = ["id", "notification", "read_at", "acknowledged_at"]


class SentSerializer(NotificationSerializer):
    total = serializers.IntegerField(read_only=True)
    read = serializers.IntegerField(read_only=True)
    acknowledged = serializers.IntegerField(read_only=True)
    audiences = AudienceSerializer(many=True, read_only=True)

    class Meta(NotificationSerializer.Meta):
        fields = [*NotificationSerializer.Meta.fields, "total", "read", "acknowledged", "audiences", "withdrawn_at"]


class RecipientSerializer(serializers.ModelSerializer):
    name = serializers.SerializerMethodField()
    username = serializers.CharField(source="recipient.username", read_only=True)

    class Meta:
        model = NotificationDelivery
        fields = ["id", "name", "username", "read_at", "acknowledged_at", "email_status"]

    def get_name(self, delivery):
        return person(delivery.recipient)


class AudienceRowSerializer(serializers.Serializer):
    kind = serializers.ChoiceField(choices=NotificationAudience.Kind.choices)
    id = serializers.CharField(required=False, allow_blank=True)
    include_descendants = serializers.BooleanField(required=False, default=True)


class ComposeSerializer(serializers.Serializer):
    title = serializers.CharField(max_length=200)
    body = serializers.CharField(max_length=10000)
    priority = serializers.ChoiceField(choices=Notification.Priority.choices, default=Notification.Priority.NORMAL)
    category = serializers.ChoiceField(choices=Notification.Category.choices,
                                       default=Notification.Category.ANNOUNCEMENT)
    sender_title = serializers.CharField(max_length=255, required=False, allow_blank=True, default="")
    requires_acknowledgement = serializers.BooleanField(required=False, default=False)
    send_email = serializers.BooleanField(required=False, default=False)
    publish_at = serializers.DateTimeField(required=False, allow_null=True, default=None)
    expires_at = serializers.DateTimeField(required=False, allow_null=True, default=None)
    audiences = AudienceRowSerializer(many=True)


class PreviewSerializer(serializers.Serializer):
    audiences = AudienceRowSerializer(many=True)
