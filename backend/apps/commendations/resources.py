from apps.authorization.targets import register_resource

from .models import Commendation


def register():
    # موقع الكتاب للمحرك: وحدته المسجِّلة، ومالكه المسجِّل.
    register_resource(Commendation, unit="registering_unit", owner_profile="registrar")
