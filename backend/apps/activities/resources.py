from apps.authorization.targets import register_resource

from .models import Activity


def register():
    # موقع النشاط للمحرك: الوحدة المنظِّمة (المسجِّلة)، ومالكه المسجِّل.
    register_resource(Activity, unit="organizing_unit", owner_profile="registrar")
