import re
from dataclasses import dataclass

from django.core.exceptions import ValidationError
from django.db import transaction
from django.db.models import F, Value
from django.db.models.functions import Length

from ..models import PhoneCountry, PhoneNumber, PhoneOperator, PhonePrefix

LOCAL_DIGITS = str.maketrans("٠١٢٣٤٥٦٧٨٩۰۱۲۳۴۵۶۷۸۹", "01234567890123456789")
SEPARATORS = re.compile(r"[\s\-().]")


@dataclass(frozen=True)
class ParsedPhone:
    country: PhoneCountry
    national_number: str
    operator: PhoneOperator | None

    @property
    def e164(self):
        return f"+{self.country.calling_code}{self.national_number}"


def _invalid(message, code):
    return ValidationError(message, code=code)


def _clean(raw):
    value = SEPARATORS.sub("", (raw or "").translate(LOCAL_DIGITS))
    if value.startswith("00"):
        value = "+" + value[2:]
    digits = value.removeprefix("+")
    if not digits.isdigit():
        raise _invalid("رقم الهاتف يحتوي على رموز غير صالحة.", "invalid_characters")
    return value


def _country_by_calling_code(digits):
    candidates = [c for c in PhoneCountry.objects.filter(is_active=True) if digits.startswith(c.calling_code)]
    if not candidates:
        raise _invalid("رمز الدولة غير مدعوم.", "unsupported_country")
    longest = max(len(c.calling_code) for c in candidates)
    matches = [c for c in candidates if len(c.calling_code) == longest]
    if len(matches) > 1:
        raise _invalid("رمز الدولة يطابق أكثر من دولة؛ حدّد الدولة.", "ambiguous_country")
    return matches[0]


def _default_country():
    country = PhoneCountry.objects.filter(is_default=True, is_active=True).first()
    if country is None:
        raise _invalid("أدخل الرقم بالصيغة الدولية.", "country_required")
    return country


def detect_operator(country, national_number):
    match = (
        PhonePrefix.objects.filter(country=country, is_active=True, operator__is_active=True)
        .alias(number=Value(national_number))
        .filter(number__startswith=F("prefix"))
        .order_by(Length("prefix").desc())
        .select_related("operator")
        .first()
    )
    return match.operator if match else None


def parse_phone_number(raw, country=None):
    value = _clean(raw)

    if value.startswith("+"):
        detected = _country_by_calling_code(value[1:])
        if country and country.pk != detected.pk:
            raise _invalid("الرقم لا يتبع الدولة المحددة.", "country_mismatch")
        country = detected
        national = value[1 + len(country.calling_code):]
    else:
        country = country or _default_country()
        national = value
        if country.trunk_prefix:
            national = national.removeprefix(country.trunk_prefix)

    if not country.is_active:
        raise _invalid("رمز الدولة غير مدعوم.", "unsupported_country")
    if not country.min_length <= len(national) <= country.max_length:
        raise _invalid("طول رقم الهاتف غير صحيح.", "invalid_length")

    operator = detect_operator(country, national)
    if operator is None and country.require_known_prefix:
        raise _invalid("بادئة الرقم لا تتبع أي شركة اتصالات معروفة.", "unknown_prefix")

    return ParsedPhone(country=country, national_number=national, operator=operator)


def normalize_phone_number(raw, country=None):
    return parse_phone_number(raw, country).e164


def validate_new_phone_number(raw, country=None):
    parsed = parse_phone_number(raw, country)
    if PhoneNumber.objects.filter(normalized_number=parsed.e164, is_active=True).exists():
        raise _invalid("رقم الهاتف مستخدم في حساب آخر.", "number_in_use")
    return parsed


@transaction.atomic
def add_phone_number(user, raw, *, country=None, make_primary=False):
    parsed = validate_new_phone_number(raw, country)
    phone = PhoneNumber.objects.create(
        user=user,
        country=parsed.country,
        operator=parsed.operator,
        number=raw.strip(),
        normalized_number=parsed.e164,
    )
    if make_primary:
        set_primary_phone(phone)
    else:
        ensure_primary_phone(user)
    phone.refresh_from_db()
    return phone


@transaction.atomic
def edit_phone_number(phone, raw, *, country=None):
    # تعديل أرقام رقم موجود (مثل تعديل الإيميل): نُعيد تحليل الرقم ونمنع تكراره على حساب آخر فعّال.
    parsed = parse_phone_number(raw, country)
    if PhoneNumber.objects.filter(normalized_number=parsed.e164, is_active=True).exclude(pk=phone.pk).exists():
        raise _invalid("رقم الهاتف مستخدم في حساب آخر.", "number_in_use")
    phone.country = parsed.country
    phone.operator = parsed.operator
    phone.number = raw.strip()
    phone.normalized_number = parsed.e164
    phone.save(update_fields=["country", "operator", "number", "normalized_number", "updated_at"])
    return phone


@transaction.atomic
def set_primary_phone(phone):
    if not phone.is_active:
        raise _invalid("لا يمكن جعل رقم غير فعّال رقمًا أساسيًا.", "inactive_phone")
    PhoneNumber.objects.filter(user=phone.user_id, is_primary=True).exclude(pk=phone.pk).update(is_primary=False)
    if not phone.is_primary:
        phone.is_primary = True
        phone.save(update_fields=["is_primary", "updated_at"])
    return phone


def ensure_primary_phone(user):
    active = PhoneNumber.objects.filter(user=user, is_active=True)
    if not active.filter(is_primary=True).exists():
        first = active.order_by("created_at", "pk").first()
        if first:
            set_primary_phone(first)


@transaction.atomic
def deactivate_phone(phone):
    phone.is_active = False
    phone.is_primary = False
    phone.save(update_fields=["is_active", "is_primary", "updated_at"])
    ensure_primary_phone(phone.user)
    return phone
