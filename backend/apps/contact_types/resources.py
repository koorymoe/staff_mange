from apps.authorization.targets import register_resource

from .models import ContactMethod


def register():
    register_resource(ContactMethod, owner_profile="profile")
