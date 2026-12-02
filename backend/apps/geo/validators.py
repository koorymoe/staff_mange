from django.core.exceptions import ValidationError


def validate_hierarchy_consistency(*, country=None, administrative_division=None, locality=None):
    if administrative_division is not None and country is not None and administrative_division.country_id != country.pk:
        raise ValidationError({"administrative_division": "التقسيم الإداري لا يتبع الدولة المختارة."})
    if (
        locality is not None
        and administrative_division is not None
        and locality.administrative_division_id != administrative_division.pk
    ):
        raise ValidationError({"locality": "المنطقة المحلية لا تتبع التقسيم الإداري المختار."})
    if (
        locality is not None
        and administrative_division is None
        and country is not None
        and locality.administrative_division.country_id != country.pk
    ):
        raise ValidationError({"locality": "المنطقة المحلية لا تتبع الدولة المختارة."})
