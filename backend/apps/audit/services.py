from django.contrib.contenttypes.models import ContentType

from core.request_context import get_client_ip, parse_user_agent
from core.system_actor import SystemActor

from .models import SYSTEM_KEY, AuditLog


MASK = "[محجوب]"
SENSITIVE_KEYS = ("password", "token", "secret", "hash", "otp", "api_key", "authorization", "cookie", "session")


def sanitize_changes(value):
    if isinstance(value, dict):
        return {
            key: MASK if any(word in str(key).lower() for word in SENSITIVE_KEYS) else sanitize_changes(item)
            for key, item in value.items()
        }
    if isinstance(value, (list, tuple)):
        return [sanitize_changes(item) for item in value]
    return value


def record_event(action, actor=None, target=None, request=None, changes=None):
    if isinstance(changes, dict):
        changes = {key: value for key, value in changes.items() if key != SYSTEM_KEY}
    if isinstance(actor, SystemActor):
        changes = {**(changes or {}), SYSTEM_KEY: {"operation": actor.operation}}
        actor = None

    ip_address, user_agent = None, ""
    device_type = device_name = browser = ""
    if request is not None:
        ip_address = get_client_ip(request)
        user_agent = request.META.get("HTTP_USER_AGENT", "")
        device_type, device_name, browser = parse_user_agent(user_agent)

    return AuditLog.objects.create(
        actor=actor,
        action=action,
        target_content_type=ContentType.objects.get_for_model(target) if target is not None else None,
        target_object_id=target.pk if target is not None else None,
        ip_address=ip_address,
        device_type=device_type,
        device_name=device_name,
        browser=browser,
        user_agent=user_agent,
        changes=sanitize_changes(changes),
    )
