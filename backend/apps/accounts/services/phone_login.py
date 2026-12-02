import logging
import secrets
from datetime import timedelta

from django.db import transaction
from django.utils import timezone
from django.utils.crypto import constant_time_compare, salted_hmac

from ..models import PhoneLoginCode, User
from ..sms import send_sms
from .email_login import CODE_LENGTH, CODE_TTL, MAX_ATTEMPTS, MAX_CODES_PER_HOUR, RESEND_INTERVAL, EmailCodeError
from .phone import normalize_phone_number

logger = logging.getLogger(__name__)

MESSAGE = "رمز الدخول إلى نظام كلية الأسباط: {code}\nصالح {minutes} دقائق ولمرة واحدة.\nAsbat sign-in code: {code}"


def _hash(phone, code):
    return salted_hmac("accounts.phone_login_code", f"{phone}:{code}", algorithm="sha256").hexdigest()


def eligible_user(phone):
    return User.objects.filter(
        phone_numbers__normalized_number=phone,
        phone_numbers__is_active=True,
        phone_numbers__is_verified=True,
        is_active=True,
        is_superuser=False,
    ).first()


def request_code(raw_phone):
    phone = normalize_phone_number(raw_phone)
    now = timezone.now()
    with transaction.atomic():
        recent = list(
            PhoneLoginCode.objects.select_for_update()
            .filter(phone=phone, created_at__gt=now - timedelta(hours=1))
            .values_list("created_at", flat=True)
        )
        if len(recent) >= MAX_CODES_PER_HOUR or (recent and recent[0] > now - RESEND_INTERVAL):
            return
        PhoneLoginCode.objects.filter(phone=phone, used_at__isnull=True, expires_at__gt=now).update(expires_at=now)
        code = f"{secrets.randbelow(10**CODE_LENGTH):0{CODE_LENGTH}d}"
        entry = PhoneLoginCode.objects.create(phone=phone, code_hash=_hash(phone, code), expires_at=now + CODE_TTL)

    if eligible_user(phone) is None:
        return
    try:
        send_sms(phone, MESSAGE.format(code=code, minutes=int(CODE_TTL.total_seconds() // 60)))
    except Exception:
        entry.expires_at = timezone.now()
        entry.save(update_fields=["expires_at", "updated_at"])
        logger.error("Sign-in code SMS could not be sent (code entry %s).", entry.pk)


def verify_code(raw_phone, code):
    phone = normalize_phone_number(raw_phone)
    now = timezone.now()
    with transaction.atomic():
        entry = (
            PhoneLoginCode.objects.select_for_update()
            .filter(phone=phone, used_at__isnull=True, expires_at__gt=now, attempts__lt=MAX_ATTEMPTS)
            .first()
        )
        if entry is None:
            error = "code_expired"
        elif constant_time_compare(entry.code_hash, _hash(phone, code)):
            entry.used_at = now
            entry.save(update_fields=["used_at", "updated_at"])
            error = None
        else:
            entry.attempts += 1
            entry.save(update_fields=["attempts", "updated_at"])
            error = "invalid_code" if entry.attempts < MAX_ATTEMPTS else "too_many_attempts"

    if error:
        raise EmailCodeError(error)
    user = eligible_user(phone)
    if user is None:
        raise EmailCodeError("code_expired")
    return user
