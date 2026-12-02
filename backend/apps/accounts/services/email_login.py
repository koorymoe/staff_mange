import logging
import secrets
from datetime import timedelta

from django.core.mail import send_mail
from django.db import transaction
from django.utils import timezone
from django.utils.crypto import constant_time_compare, salted_hmac

from ..models import EmailLoginCode, User

logger = logging.getLogger(__name__)

CODE_LENGTH = 6
CODE_TTL = timedelta(minutes=5)
RESEND_INTERVAL = timedelta(seconds=60)
MAX_CODES_PER_HOUR = 5
MAX_ATTEMPTS = 5

SUBJECT = "رمز الدخول — كلية الأسباط الجامعة / Sign-in code — Alasbat University College"
MESSAGE = (
    "رمز الدخول الخاص بك هو: {code}\n"
    "صالح لمدة {minutes} دقائق ولمرة واحدة فقط. إذا لم تطلب هذا الرمز فتجاهل هذه الرسالة.\n\n"
    "Your sign-in code is: {code}\n"
    "It is valid for {minutes} minutes and can be used once. If you did not request it, ignore this email.\n"
)


class EmailCodeError(Exception):
    def __init__(self, code):
        super().__init__(code)
        self.code = code


def normalize_email(email):
    return email.strip().lower()


def _hash(email, code):
    return salted_hmac("accounts.email_login_code", f"{email}:{code}", algorithm="sha256").hexdigest()


def eligible_user(email):
    return User.objects.filter(email__iexact=email, is_active=True, is_superuser=False).first()


def request_code(email):
    email = normalize_email(email)
    now = timezone.now()
    with transaction.atomic():
        recent = list(
            EmailLoginCode.objects.select_for_update()
            .filter(email=email, created_at__gt=now - timedelta(hours=1))
            .values_list("created_at", flat=True)
        )
        if len(recent) >= MAX_CODES_PER_HOUR or (recent and recent[0] > now - RESEND_INTERVAL):
            return
        EmailLoginCode.objects.filter(email=email, used_at__isnull=True, expires_at__gt=now).update(expires_at=now)
        code = f"{secrets.randbelow(10**CODE_LENGTH):0{CODE_LENGTH}d}"
        entry = EmailLoginCode.objects.create(email=email, code_hash=_hash(email, code), expires_at=now + CODE_TTL)

    user = eligible_user(email)
    if user is None:
        return
    message = MESSAGE.format(code=code, minutes=int(CODE_TTL.total_seconds() // 60))
    try:
        send_mail(SUBJECT, message, None, [user.email])
    except Exception:
        entry.expires_at = timezone.now()
        entry.save(update_fields=["expires_at", "updated_at"])
        logger.error("Sign-in code email could not be sent (code entry %s).", entry.pk)


def verify_code(email, code):
    email = normalize_email(email)
    now = timezone.now()
    with transaction.atomic():
        entry = (
            EmailLoginCode.objects.select_for_update()
            .filter(email=email, used_at__isnull=True, expires_at__gt=now, attempts__lt=MAX_ATTEMPTS)
            .first()
        )
        if entry is None:
            error = "code_expired"
        elif constant_time_compare(entry.code_hash, _hash(email, code)):
            entry.used_at = now
            entry.save(update_fields=["used_at", "updated_at"])
            error = None
        else:
            entry.attempts += 1
            entry.save(update_fields=["attempts", "updated_at"])
            error = "invalid_code" if entry.attempts < MAX_ATTEMPTS else "too_many_attempts"

    if error:
        raise EmailCodeError(error)
    user = eligible_user(email)
    if user is None:
        raise EmailCodeError("code_expired")
    if not user.email_verified:
        user.email_verified = True
        user.save(update_fields=["email_verified", "updated_at"])
    return user
