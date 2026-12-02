from apps.authorization.targets import register_resource

from .models import Hall, HallBooking


def register():
    # القاعة تعيش في وحدتها: نطاق «الوحدة» يغطي قاعاتها، ونطاق «الكلية» يغطي كل القاعات.
    register_resource(Hall, unit="organisation_unit")
    register_resource(HallBooking, unit="organisation_unit", owner_profile="requester")
