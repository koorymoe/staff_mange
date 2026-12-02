from django.utils.translation import gettext_lazy as _

from apps.workflow.subjects import Subject, register_subject


class RequestSubject(Subject):
    def describe(self, request):
        # يراه قارئ المعاملة: صاحبها ومعالجها الحالي فقط (قواعد الرؤية في workflow).
        kind = request.request_type
        return {
            "request_type": {"code": kind.code, "name_en": kind.name_en, "name_ar": kind.name_ar},
            "title": request.title,
            "organisation_unit": request.organisation_unit_id,
            "requester": request.requester.name,
            "items": request.items,
        }


REQUEST = RequestSubject(
    key="requests.administrativerequest", label=_("Administrative request"), model="requests.AdministrativeRequest",
    owner_profile_field="requester", unit_field="organisation_unit", live_field="is_active",
    separate_requester=True,
    describe_related=("request_type", "requester__user"),
)


def register():
    register_subject(REQUEST)
