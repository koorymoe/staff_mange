from django.core.exceptions import ValidationError
from django.utils import timezone


def mark_phone_verified(phone):
    if not phone.is_active:
        raise ValidationError("لا يمكن توثيق رقم غير فعّال.", code="inactive_phone")
    if not phone.is_verified:
        phone.is_verified = True
        phone.verified_at = timezone.now()
        phone.save(update_fields=["is_verified", "verified_at", "updated_at"])
    return phone
