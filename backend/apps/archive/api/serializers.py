from django.contrib.auth import get_user_model
from rest_framework import serializers

from apps.organisation.models import Organisation, OrganisationUnit

from ..models import (
    ArchiveEvent, ArchiveFile, ArchiveLetter, ArchiveReferral, AttachmentPolicy, Category, ConfidentialityLevel, Direction,
    ExternalParty, LetterType, NumberingPolicy,
)
from ..models.numbering import PARTS, SEPARATORS


def _person(user):
    if user is None:
        return None
    profile = getattr(user, "profile", None)
    return {"id": user.pk, "name": profile.name if profile is not None else user.get_username()}


def _named(row, *, code=False):
    if row is None:
        return None
    name = getattr(row, "name", None) or getattr(row, "name_ar", None) or getattr(row, "name_en", "")
    value = {"id": row.pk, "name": name}
    if code:
        value["code"] = row.code
    return value


class ConfidentialityField(serializers.Field):
    def to_representation(self, level):
        return {"code": level.code, "name": level.name_ar, "rank": level.rank}


class LetterListSerializer(serializers.ModelSerializer):
    party = serializers.SerializerMethodField()
    owning_unit = serializers.SerializerMethodField()
    confidentiality = ConfidentialityField(read_only=True)
    files_count = serializers.IntegerField(read_only=True)

    class Meta:
        model = ArchiveLetter
        fields = ["id", "direction", "state", "registry_number", "external_reference", "letter_date", "subject",
                  "party", "confidentiality", "owning_unit", "registered_at", "files_count", "tracking", "due_date",
                  "urgent", "match", "restricted", "disposed_at", "legal_hold", "hold_reason"]

    match = serializers.SerializerMethodField()

    def get_party(self, letter):
        return _named(letter.party)

    def get_match(self, letter):
        """مقتطف من محتوى المرفق حيث وُجدت عبارة البحث."""
        phrase = self.context.get("search")
        if not phrase:
            return None
        from ..services.search import snippet

        return snippet(letter, phrase)

    def get_owning_unit(self, letter):
        return _named(letter.owning_unit)


class FileSummarySerializer(serializers.ModelSerializer):
    uploaded_by = serializers.SerializerMethodField()

    class Meta:
        model = ArchiveFile
        fields = ["id", "original_name", "content_type", "page_count", "size", "sha256", "source", "created_at",
                  "uploaded_by", "supersedes", "purged_at", "text_source", "source_details"]

    def get_uploaded_by(self, record):
        return _person(record.uploaded_by)


class LetterDetailSerializer(LetterListSerializer):
    files_count = serializers.SerializerMethodField()
    letter_type = serializers.SerializerMethodField()
    category = serializers.SerializerMethodField()
    organisation = serializers.SerializerMethodField()
    created_by = serializers.SerializerMethodField()
    registered_by = serializers.SerializerMethodField()
    archived_by = serializers.SerializerMethodField()
    files = serializers.SerializerMethodField()

    class Meta(LetterListSerializer.Meta):
        fields = [*LetterListSerializer.Meta.fields, "manual_number", "received_or_issued_on", "summary",
                  "letter_type", "category", "organisation", "created_by", "created_at", "registered_by",
                  "archived_at", "archived_by", "files", "reply_letter", "tracking_closed_at", "tracking_closed_by",
                  "body", "signatory", "signatory_title"]

    def get_files_count(self, letter):
        return len(self.context["files"])

    def get_letter_type(self, letter):
        return _named(letter.letter_type, code=True)

    def get_category(self, letter):
        return _named(letter.category, code=True)

    def get_organisation(self, letter):
        return _named(letter.organisation)

    def get_created_by(self, letter):
        return _person(letter.created_by)

    def get_registered_by(self, letter):
        return _person(letter.registered_by)

    def get_archived_by(self, letter):
        return _person(letter.archived_by)

    reply_letter = serializers.SerializerMethodField()
    tracking_closed_by = serializers.SerializerMethodField()

    def get_reply_letter(self, letter):
        reply = letter.reply_letter
        return None if reply is None else {"id": reply.pk, "registry_number": reply.registry_number, "subject": reply.subject}

    def get_tracking_closed_by(self, letter):
        return _person(letter.tracking_closed_by)

    signatory = serializers.SerializerMethodField()

    def get_signatory(self, letter):
        return _person(letter.signatory)

    def get_files(self, letter):
        return FileSummarySerializer(self.context["files"], many=True).data


# --- مدخلات الكتابة ---

class _LetterFields(serializers.Serializer):
    owning_unit = serializers.PrimaryKeyRelatedField(queryset=OrganisationUnit.objects.all(), required=False,
                                                     allow_null=True)
    party = serializers.PrimaryKeyRelatedField(queryset=ExternalParty.objects.all(), required=False, allow_null=True)
    letter_type = serializers.PrimaryKeyRelatedField(queryset=LetterType.objects.all(), required=False,
                                                     allow_null=True)
    category = serializers.PrimaryKeyRelatedField(queryset=Category.objects.all(), required=False, allow_null=True)
    confidentiality = serializers.SlugRelatedField(slug_field="code", queryset=ConfidentialityLevel.objects.all(),
                                                   required=False)
    subject = serializers.CharField(max_length=500, required=False)
    summary = serializers.CharField(required=False, allow_blank=True)
    external_reference = serializers.CharField(max_length=100, required=False, allow_blank=True)
    letter_date = serializers.DateField(required=False, allow_null=True)
    received_or_issued_on = serializers.DateField(required=False, allow_null=True)
    body = serializers.CharField(required=False, allow_blank=True, max_length=300000)
    signatory = serializers.PrimaryKeyRelatedField(queryset=get_user_model().objects.all(),
                                                   required=False, allow_null=True)
    signatory_title = serializers.CharField(required=False, allow_blank=True, max_length=150)

    def to_internal_value(self, data):
        unknown = set(data) - set(self.fields) if hasattr(data, "keys") else set()
        if unknown:
            raise serializers.ValidationError({name: ["حقل غير مسموح."] for name in sorted(unknown)})
        return super().to_internal_value(data)


class DraftInputSerializer(_LetterFields):
    direction = serializers.ChoiceField(choices=Direction.choices)
    client_request_id = serializers.UUIDField()
    organisation = serializers.PrimaryKeyRelatedField(queryset=Organisation.objects.all())
    confidentiality = serializers.SlugRelatedField(slug_field="code", queryset=ConfidentialityLevel.objects.all())
    subject = serializers.CharField(max_length=500)


class UpdateInputSerializer(_LetterFields):
    pass


class RegisterInputSerializer(serializers.Serializer):
    manual_number = serializers.CharField(required=False, allow_blank=True, trim_whitespace=False, max_length=200)
    confirm_duplicate = serializers.BooleanField(required=False, default=False)

    def to_internal_value(self, data):
        unknown = set(data) - set(self.fields) if hasattr(data, "keys") else set()
        if unknown:
            raise serializers.ValidationError({name: ["حقل غير مسموح."] for name in sorted(unknown)})
        return super().to_internal_value(data)


class PreviewInputSerializer(serializers.Serializer):
    owning_unit = serializers.PrimaryKeyRelatedField(queryset=OrganisationUnit.objects.all(), required=False)
    letter_date = serializers.DateField(required=False)


class _StrictSerializer(serializers.Serializer):
    def to_internal_value(self, data):
        unknown = set(data) - set(self.fields) if hasattr(data, "keys") else set()
        if unknown:
            raise serializers.ValidationError({name: ["حقل غير مسموح."] for name in sorted(unknown)})
        return super().to_internal_value(data)


class ArchiveInputSerializer(_StrictSerializer):
    note = serializers.CharField(max_length=1000, required=False, allow_blank=True, default="")


class RestoreInputSerializer(_StrictSerializer):
    reason = serializers.CharField(max_length=1000)


# --- الإحالة وتتبّع المعاملة ---

def _unit_name(unit):
    return None if unit is None else {"id": unit.pk, "name": unit.name_ar or unit.name_en}


class ReferralSerializer(serializers.ModelSerializer):
    from_user = serializers.SerializerMethodField()
    to_user = serializers.SerializerMethodField()
    to_unit = serializers.SerializerMethodField()
    acknowledged_by = serializers.SerializerMethodField()
    answered_by = serializers.SerializerMethodField()
    files = serializers.SerializerMethodField()
    overdue = serializers.SerializerMethodField()
    mine = serializers.SerializerMethodField()
    letter = serializers.SerializerMethodField()

    class Meta:
        model = ArchiveReferral
        fields = ["id", "letter", "parent", "from_user", "to_user", "to_unit", "instruction", "due_date", "status",
                  "acknowledged_by", "acknowledged_at", "answer", "answered_by", "answered_at", "closed_at",
                  "created_at", "files", "overdue", "mine", "escalated_at", "escalated_to"]

    escalated_to = serializers.SerializerMethodField()

    def get_escalated_to(self, row):
        return _person(row.escalated_to)

    def get_from_user(self, row):
        return _person(row.from_user)

    def get_to_user(self, row):
        return _person(row.to_user)

    def get_to_unit(self, row):
        return _unit_name(row.to_unit)

    def get_acknowledged_by(self, row):
        return _person(row.acknowledged_by)

    def get_answered_by(self, row):
        return _person(row.answered_by)

    def get_files(self, row):
        return FileSummarySerializer(row.files.all(), many=True).data

    def get_overdue(self, row):
        from ..services.referrals import overdue

        return overdue(row)

    def get_mine(self, row):
        """هل الإحالة موجهة إلى من يطلب العرض (يستطيع استلامها وإجابتها وإحالتها)."""
        return row.pk in self.context.get("addressed", set())

    def get_letter(self, row):
        letter = row.letter
        return {"id": letter.pk, "registry_number": letter.registry_number, "subject": letter.subject,
                "tracking": letter.tracking, "party": _named(letter.party)}


class ReferInputSerializer(_StrictSerializer):
    to_user = serializers.IntegerField(required=False, allow_null=True, min_value=1)
    to_unit = serializers.PrimaryKeyRelatedField(queryset=OrganisationUnit.objects.all(), required=False, allow_null=True)
    instruction = serializers.CharField(max_length=4000)
    due_date = serializers.DateField(required=False, allow_null=True)


class AnswerInputSerializer(_StrictSerializer):
    answer = serializers.CharField(max_length=8000)


class ReasonInputSerializer(_StrictSerializer):
    reason = serializers.CharField(max_length=1000)


class ReplyInputSerializer(_StrictSerializer):
    reply = serializers.IntegerField(min_value=1)


class DeadlineInputSerializer(_StrictSerializer):
    due_date = serializers.DateField(allow_null=True)
    urgent = serializers.BooleanField(default=False)


class TrackingSettingsSerializer(_StrictSerializer):
    default_days = serializers.IntegerField(min_value=1, max_value=365, allow_null=True, required=False)
    ministry_days = serializers.IntegerField(min_value=1, max_value=365, allow_null=True, required=False)
    urgent_days = serializers.IntegerField(min_value=1, max_value=365, allow_null=True, required=False)
    remind_days_before = serializers.IntegerField(min_value=0, max_value=60, required=False)
    notify_on_due_day = serializers.BooleanField(required=False)
    notify_referrer_when_late = serializers.BooleanField(required=False)
    escalation_enabled = serializers.BooleanField(required=False)
    escalate_after_days = serializers.IntegerField(min_value=0, max_value=60, required=False)


class SimilarInputSerializer(serializers.Serializer):
    subject = serializers.CharField(required=False, allow_blank=True, max_length=500)
    external_reference = serializers.CharField(required=False, allow_blank=True, max_length=100)
    party = serializers.IntegerField(required=False, min_value=1)
    letter_date = serializers.DateField(required=False)
    exclude = serializers.IntegerField(required=False, min_value=1)


# --- الإعدادات ---

class AttachmentPolicyInputSerializer(_StrictSerializer):
    max_file_bytes = serializers.IntegerField(min_value=1)
    max_pages = serializers.IntegerField(min_value=1)
    accept_images = serializers.BooleanField(required=False, default=True)


class AttachmentPolicyOutputSerializer(serializers.ModelSerializer):
    class Meta:
        model = AttachmentPolicy
        fields = ["max_file_bytes", "max_pages", "accept_images", "updated_at"]


class NumberingPublishSerializer(_StrictSerializer):
    parts = serializers.ListField(child=serializers.ChoiceField(choices=PARTS), required=False, allow_empty=True)
    prefix = serializers.CharField(max_length=20, required=False, allow_blank=True)
    separator = serializers.ChoiceField(choices=SEPARATORS, required=False, allow_blank=True)
    padding = serializers.IntegerField(required=False)
    start_at = serializers.IntegerField(required=False)
    reset = serializers.ChoiceField(choices=NumberingPolicy.Reset.choices, required=False)
    year_source = serializers.ChoiceField(choices=NumberingPolicy.YearSource.choices, required=False)
    entry_mode = serializers.ChoiceField(choices=NumberingPolicy.EntryMode.choices, required=False)


class NumberingPolicySerializer(serializers.ModelSerializer):
    created_by = serializers.SerializerMethodField()

    class Meta:
        model = NumberingPolicy
        fields = ["id", "direction", "version", "parts", "prefix", "separator", "padding", "start_at", "reset",
                  "year_source", "entry_mode", "is_current", "created_at", "retired_at", "created_by"]

    def get_created_by(self, policy):
        return _person(policy.created_by)


class EventSerializer(serializers.ModelSerializer):
    actor = serializers.SerializerMethodField()

    class Meta:
        model = ArchiveEvent
        fields = ["id", "kind", "actor", "created_at", "details"]

    def get_actor(self, event):
        return _person(event.actor)


def _catalog_serializer(model_class, field_names, *, parent=False):
    extra = {"code": {"validators": []}} if "code" in field_names else {}

    class Input(_StrictSerializer, serializers.ModelSerializer):
        class Meta:
            model = model_class
            fields = list(field_names)
            extra_kwargs = extra

        def get_unique_together_validators(self):
            return []

        def get_validators(self):
            return []

    class Output(serializers.ModelSerializer):
        class Meta:
            model = model_class
            fields = ["id", *field_names]

    return Input, Output


CATALOG_SERIALIZERS = {
    "parties": _catalog_serializer(ExternalParty, ("name_ar", "name_en", "kind", "parent", "is_active")),
    "letter-types": _catalog_serializer(LetterType, ("code", "name_ar", "name_en", "applies_to", "is_active")),
    "categories": _catalog_serializer(Category, ("code", "name_ar", "name_en", "parent", "is_active")),
    "confidentiality": _catalog_serializer(ConfidentialityLevel,
                                           ("code", "name_ar", "name_en", "rank", "required_code", "is_active")),
}


# --- السرية والاحتفاظ ---

class RestrictInputSerializer(_StrictSerializer):
    restricted = serializers.BooleanField()


class AccessInputSerializer(_StrictSerializer):
    user = serializers.IntegerField(min_value=1)
    allow = serializers.BooleanField()


class DisposeInputSerializer(_StrictSerializer):
    reason = serializers.CharField(max_length=2000)
    reference = serializers.CharField(max_length=100)


class RetentionRuleSerializer(serializers.ModelSerializer):
    category_name = serializers.SerializerMethodField()
    letter_type_name = serializers.SerializerMethodField()

    class Meta:
        from ..models import RetentionRule

        model = RetentionRule
        fields = ["id", "name", "category", "letter_type", "years", "action", "is_active", "category_name", "letter_type_name"]
        validators = []

    def get_category_name(self, row):
        return row.category.name_ar if row.category_id else None

    def get_letter_type_name(self, row):
        return row.letter_type.name_ar if row.letter_type_id else None

    def validate(self, data):
        action = data.get("action", getattr(self.instance, "action", "REVIEW"))
        years = data.get("years", getattr(self.instance, "years", None))
        if action != "PERMANENT" and not years:
            raise serializers.ValidationError({"years": "حدد مدة الحفظ بالسنوات."})
        return data


class HoldInputSerializer(_StrictSerializer):
    hold = serializers.BooleanField()
    reason = serializers.CharField(max_length=1000)


class LinkInputSerializer(_StrictSerializer):
    target = serializers.IntegerField(min_value=1)
    kind = serializers.ChoiceField(choices=["REPLY", "FOLLOW_UP", "RELATED"], default="RELATED")
    remove = serializers.BooleanField(default=False)


class TemplateSerializer(serializers.ModelSerializer):
    signatory_name = serializers.SerializerMethodField()

    class Meta:
        from ..models import LetterTemplate

        model = LetterTemplate
        fields = ["id", "code", "name", "letter_type", "category", "subject", "body", "signatory", "signatory_title",
                  "is_active", "signatory_name"]

    def get_signatory_name(self, row):
        return _person(row.signatory)["name"] if row.signatory_id else None
