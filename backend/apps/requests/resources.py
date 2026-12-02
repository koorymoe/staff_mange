from apps.authorization.targets import register_resource

from .models import AdministrativeRequest, RequestType


def register():
    register_resource(AdministrativeRequest, unit="organisation_unit", owner_profile="requester")
    # بلا وحدة ولا مالك: لا يغطيها إلا نطاق «عام».
    register_resource(RequestType)
