from django.core.exceptions import ValidationError
from django.utils import timezone


def validate_not_future_year(value):
    if value > timezone.now().year:
        raise ValidationError("لا يمكن أن تكون السنة في المستقبل.")
