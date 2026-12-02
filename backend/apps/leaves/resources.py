from apps.authorization.targets import register_resource

from .models import LeaveRequest


def register():
    # موقع الطلب للمحرك: وحدة المقدّم التي قُدّم عليها، ومالكه صاحب الطلب.
    register_resource(LeaveRequest, unit="organisation_unit", owner_profile="requester")
