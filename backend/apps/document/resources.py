from apps.authorization.targets import register_resource

from .models import Document


def register():
    register_resource(Document, owner_profile="profile")
