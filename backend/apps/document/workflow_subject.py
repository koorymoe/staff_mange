from django.utils.translation import gettext_lazy as _

from apps.workflow.subjects import Subject, register_subject


class DocumentSubject(Subject):
    def describe(self, document):
        kind = document.document_type
        return {
            "document_type": {"code": kind.code, "name_en": kind.name_en, "name_ar": kind.name_ar},
            "verification_status": document.verification_status,
            "is_active": document.is_active,
        }


DOCUMENT = DocumentSubject(
    key="document.document", label=_("Document"), model="document.Document",
    owner_profile_field="profile", live_field="is_active", describe_related=("document_type",),
)


def register():
    register_subject(DOCUMENT)
