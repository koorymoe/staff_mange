from django.contrib.auth.password_validation import validate_password
from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from core.system_actor import SystemActor

from ..models import User
from .privileges import NOT_ALLOWED_MESSAGE, set_account_flags

PRIVILEGED_AT_CREATION = ("is_staff", "is_superuser")


@transaction.atomic
def create_account(
    *,
    username,
    password=None,
    email="",
    user_types=(),
    first_name="",
    middle_name="",
    last_name="",
    display_name="",
    actor=None,
    **account_fields,
):
    privileged = {flag: True for flag in PRIVILEGED_AT_CREATION if account_fields.get(flag)}
    if privileged:
        if actor is None:
            raise ImproperlyConfigured("Creating a staff or superuser account needs an explicit actor.")
        if not isinstance(actor, SystemActor) and not (actor.is_authenticated and actor.is_active and actor.is_superuser):
            raise PermissionDenied(NOT_ALLOWED_MESSAGE)

    user_types = list(dict.fromkeys(user_types))
    if any(not user_type.is_active for user_type in user_types):
        raise ValidationError({"user_types": "نوع المستخدم غير فعّال."}, code="inactive_user_type")

    user = User(username=username, email=email, **account_fields)
    user.full_clean(exclude=["password"])

    if password is None:
        user.set_unusable_password()
    else:
        validate_password(password, user)
        user.set_password(password)
    user.save()
    user.user_types.set(user_types)

    profile = user.profile
    profile.first_name = first_name
    profile.middle_name = middle_name
    profile.last_name = last_name
    profile.display_name = display_name
    profile.save()
    if privileged:
        record_event(
            AuditLog.Action.CREATE, actor=actor, target=user,
            changes={flag: {"old": None, "new": True} for flag in privileged},
        )
    return user


def deactivate_account(user, *, actor, request=None):
    return set_account_flags(actor=actor, user=user, request=request, is_active=False)
