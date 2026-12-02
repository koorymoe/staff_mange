from rest_framework import serializers

from apps.geo.models import AdministrativeDivision

from .models import BIRTH_FIELDS, EMPLOYMENT_FIELDS, HEALTH_FIELDS, MOTHER_FIELDS, NAME_FIELDS, PersonalRecord


def _place(division):
    return {"id": division.pk, "name_ar": division.name_ar, "name_en": division.name_en} if division else None


class PersonalRecordSerializer(serializers.ModelSerializer):
    birth_governorate = serializers.SerializerMethodField()
    birth_district = serializers.SerializerMethodField()
    updated_by = serializers.SerializerMethodField()

    class Meta:
        model = PersonalRecord
        fields = [*NAME_FIELDS, *MOTHER_FIELDS, *HEALTH_FIELDS, *BIRTH_FIELDS, *EMPLOYMENT_FIELDS, "updated_at", "updated_by"]

    def get_birth_governorate(self, record):
        return _place(record.birth_governorate)

    def get_birth_district(self, record):
        return _place(record.birth_district)

    def get_updated_by(self, record):
        user = record.updated_by
        return None if user is None else {"id": user.pk, "name": user.profile.name if hasattr(user, "profile") else user.get_username()}


class PersonalRecordInputSerializer(serializers.ModelSerializer):
    birth_governorate = serializers.PrimaryKeyRelatedField(queryset=AdministrativeDivision.objects.all(), allow_null=True,
                                                           required=False)
    birth_district = serializers.PrimaryKeyRelatedField(queryset=AdministrativeDivision.objects.all(), allow_null=True,
                                                        required=False)

    class Meta:
        model = PersonalRecord
        fields = [*NAME_FIELDS, *MOTHER_FIELDS, *HEALTH_FIELDS, *BIRTH_FIELDS, *EMPLOYMENT_FIELDS]

    def to_internal_value(self, data):
        unknown = set(data) - set(self.fields) if hasattr(data, "keys") else set()
        if unknown:
            raise serializers.ValidationError({name: ["حقل غير مسموح."] for name in sorted(unknown)})
        return super().to_internal_value(data)


def staff_row(user, record):
    filled = 0
    if record is not None:
        from .models import RECORD_FIELDS
        filled = sum(1 for field in RECORD_FIELDS if getattr(record, field) not in (None, "", False))
    profile = getattr(user, "profile", None)
    return {
        "id": user.pk,
        "username": user.get_username(),
        "name": profile.name if profile is not None else user.get_username(),
        "user_types": [{"code": t.code, "name": t.name} for t in user.user_types.all()],
        "is_active": user.is_active,
        "has_record": record is not None,
        "filled": filled,
        "updated_at": record.updated_at if record is not None else None,
    }


# --- الشهادات والوثائق ---

from apps.institution.models import Institution  # noqa: E402

from .models import PersonalDocument, Qualification  # noqa: E402
from .records import DOCUMENT_FIELDS, QUALIFICATION_FIELDS  # noqa: E402


def _editor(user):
    return None if user is None else {"id": user.pk, "name": user.profile.name if hasattr(user, "profile") else user.get_username()}


class QualificationSerializer(serializers.ModelSerializer):
    degree_label = serializers.CharField(source="get_degree_display", read_only=True)
    grade_label = serializers.CharField(source="get_grade_display", read_only=True)
    study_type_label = serializers.CharField(source="get_study_type_display", read_only=True)
    status_label = serializers.CharField(source="get_status_display", read_only=True)
    institution = serializers.SerializerMethodField()
    institution_name = serializers.CharField(read_only=True)
    documents = serializers.SerializerMethodField()
    updated_by = serializers.SerializerMethodField()

    class Meta:
        model = Qualification
        fields = ["id", *QUALIFICATION_FIELDS, "degree_label", "grade_label", "study_type_label", "status_label",
                  "institution_name", "documents",
                  "verification", "updated_at", "updated_by"]

    verification = serializers.SerializerMethodField()

    def get_documents(self, item):
        return [{"id": doc.pk, "kind": doc.kind, "kind_label": doc.get_kind_display(), "has_file": bool(doc.file),
                 "verification_status": doc.verification_status} for doc in item.documents.all()]

    def get_verification(self, item):
        states = {doc.verification_status for doc in item.documents.all()}
        return next((state for state in ("VERIFIED", "PENDING", "REJECTED") if state in states), "UNDOCUMENTED")

    def get_updated_by(self, item):
        return _editor(item.updated_by)

    def get_institution(self, item):
        place = item.institution
        return None if place is None else {"id": place.pk, "name_ar": place.name_ar, "name_en": place.name_en}


class QualificationInputSerializer(serializers.ModelSerializer):
    class Meta:
        model = Qualification
        fields = list(QUALIFICATION_FIELDS)


class DocumentSerializer(serializers.ModelSerializer):
    kind_label = serializers.CharField(source="get_kind_display", read_only=True)
    category = serializers.CharField(read_only=True)
    qualification = serializers.SerializerMethodField()
    has_file = serializers.SerializerMethodField()
    updated_by = serializers.SerializerMethodField()
    issuing_institution = serializers.SerializerMethodField()

    class Meta:
        model = PersonalDocument
        fields = ["id", *DOCUMENT_FIELDS, "kind_label", "category", "has_file", "original_name", "content_type", "size",
                  "verification_status", "verification_label", "verified_by", "verified_at", "rejection_reason",
                  "updated_at", "updated_by"]

    verification_label = serializers.CharField(source="get_verification_status_display", read_only=True)
    verified_by = serializers.SerializerMethodField()

    def get_verified_by(self, doc):
        return _editor(doc.verified_by)

    def get_qualification(self, doc):
        item = doc.qualification
        return None if item is None else {"id": item.pk, "label": str(item)}

    def get_has_file(self, doc):
        return bool(doc.file)

    def get_issuing_institution(self, doc):
        item = doc.issuing_institution
        if item is None:
            return None
        return {"id": item.pk, "name_ar": item.name_ar, "parent": item.parent_id,
                "path": " ← ".join(part for part in (item.parent.name_ar if item.parent_id else "", item.name_ar) if part)}

    def get_updated_by(self, doc):
        return _editor(doc.updated_by)


class DocumentInputSerializer(serializers.ModelSerializer):
    qualification = serializers.PrimaryKeyRelatedField(queryset=Qualification.objects.all(), allow_null=True, required=False)
    issuing_institution = serializers.PrimaryKeyRelatedField(queryset=Institution.objects.filter(is_active=True), allow_null=True,
                                                             required=False)
    file = serializers.FileField(required=False, allow_empty_file=False)
    remove_file = serializers.BooleanField(required=False, default=False)

    class Meta:
        model = PersonalDocument
        fields = [*DOCUMENT_FIELDS, "file", "remove_file"]



# --- التطوير الأكاديمي: عرض وإدخال عام لكل قسم ---

from .academic import SECTIONS as ACADEMIC_SECTIONS  # noqa: E402
from .models import PersonalDocument  # noqa: E402


def academic_serializers(section):
    model, fields = ACADEMIC_SECTIONS[section]
    labels = [name for name in ("kind", "level", "status", "role") if name in fields]

    class Output(serializers.ModelSerializer):
        verification = serializers.CharField(read_only=True)
        evidence = serializers.SerializerMethodField()
        updated_by = serializers.SerializerMethodField()

        class Meta:
            pass

        def get_evidence(self, item):
            doc = item.evidence
            return None if doc is None else {"id": doc.pk, "kind": doc.kind, "has_file": bool(doc.file),
                                             "verification_status": doc.verification_status, "original_name": doc.original_name}

        def get_updated_by(self, item):
            return _editor(item.updated_by)

        def to_representation(self, item):
            data = super().to_representation(item)
            for name in labels:
                data[f"{name}_label"] = getattr(item, f"get_{name}_display")()
            return data

    Output.Meta.model = model
    Output.Meta.fields = ["id", *[name for name in fields if name != "evidence"], "evidence", "verification", "updated_at", "updated_by"]

    class Input(serializers.ModelSerializer):
        evidence = serializers.PrimaryKeyRelatedField(queryset=PersonalDocument.objects.all(), allow_null=True, required=False)

        class Meta:
            pass

    Input.Meta.model = model
    Input.Meta.fields = list(fields)
    return Output, Input
