"""قراءة قيم الفلاتر من رابط الطلب (?unit=5&active=true) بشكل موحّد لكل التطبيقات."""

from rest_framework.exceptions import ValidationError

BOOLEANS = {"true": True, "1": True, "yes": True, "false": False, "0": False, "no": False}


def query_id(request, name):
    value = request.query_params.get(name)
    if not value:
        return None
    if not (value.isascii() and value.isdigit()):
        raise ValidationError({name: "يجب أن تكون القيمة رقمًا صحيحًا."})
    return int(value)


def query_bool(request, name):
    value = request.query_params.get(name)
    if value is None:
        return None
    if value.lower() not in BOOLEANS:
        raise ValidationError({name: "القيم المقبولة: true أو false."})
    return BOOLEANS[value.lower()]
