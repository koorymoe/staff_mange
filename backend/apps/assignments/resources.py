from apps.authorization.targets import register_resource

from .models import Assignment


def register():
    # موقع التكليف للمحرك: وحدته المالكة، ومالكه المكلِّف.
    register_resource(Assignment, unit="unit", owner_profile="created_by")
