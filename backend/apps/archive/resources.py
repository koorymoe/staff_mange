from apps.authorization.targets import register_resource

from .models import ArchiveLetter


def register():
    register_resource(ArchiveLetter, unit="owning_unit")
