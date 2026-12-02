"""معلومات التواصل في الملف: البريد الإلكتروني ورقم الهاتف الأساسي.

كلاهما وسيلة تواصل ووسيلة تسجيل دخول، فيُحكمان بسياسة الملف (قسم «contact») كبقية الأقسام:
الموظف على ملفه بخيار القسم/الحقل (مباشرة أو بموافقة)، والموارد البشرية برمز hr.change_contact.
لا يُكتب هنا شيء خارج خدمات الحساب نفسها: الهاتف عبر خدمة الأرقام، والإيميل يبقى مطابقاً لوسيلة الاتصال من نوع email.
"""

from django.core.exceptions import ValidationError
from django.core.validators import validate_email
from django.db import transaction

FIELDS = ("email", "phone")
LABELS = {"email": "البريد الإلكتروني", "phone": "رقم الهاتف"}


def _primary_phone(user):
    from apps.accounts.models import PhoneNumber

    return PhoneNumber.objects.filter(user=user, is_active=True).order_by("-is_primary", "-pk").first()


def current(user):
    phone = _primary_phone(user)
    return {"email": user.email or "", "phone": phone.normalized_number if phone else ""}


def _clean_email(user, value):
    from apps.accounts.models import User

    value = (value or "").strip()
    if not value:
        return ""
    try:
        validate_email(value)
    except ValidationError as error:
        raise ValidationError({"email": error.messages}) from error
    if User.objects.exclude(pk=user.pk).filter(email__iexact=value).exists():
        raise ValidationError({"email": ["هذا البريد مستخدم في حساب آخر."]})
    return value


def _clean_phone(user, value):
    from apps.accounts.models import PhoneNumber
    from apps.accounts.services.phone import parse_phone_number

    value = (value or "").strip()
    if not value:
        raise ValidationError({"phone": ["رقم الهاتف مطلوب."]})
    try:
        parsed = parse_phone_number(value)
    except ValidationError as error:
        raise ValidationError({"phone": error.messages}) from error
    if PhoneNumber.objects.filter(normalized_number=parsed.e164, is_active=True).exclude(user=user).exists():
        raise ValidationError({"phone": ["رقم الهاتف مستخدم في حساب آخر."]})
    return value


def validate(user, values):
    """يتحقق دون أن يكتب شيئاً (يُستعمل قبل تسجيل طلب «بموافقة»)."""
    cleaned = {}
    if "email" in values:
        cleaned["email"] = _clean_email(user, values["email"])
    if "phone" in values:
        cleaned["phone"] = _clean_phone(user, values["phone"])
    return cleaned


def _sync_email_contact(user, email):
    """وسيلة الاتصال من نوع email تبقى مطابقة لإيميل الحساب (حتى لا يعيده مزامِن وسائل الاتصال لقيمة قديمة)."""
    from apps.contact_types.models import ContactMethod, ContactMethodType

    kind = ContactMethodType.objects.filter(code__iexact="email").first()
    profile = getattr(user, "profile", None)
    if kind is None or profile is None:
        return
    active = ContactMethod.objects.filter(profile=profile, contact_method_type=kind, is_active=True).exclude(value="")
    if not email:
        active.update(is_active=False)
        return
    latest = active.order_by("-updated_at", "-pk").first()
    if latest is None:
        same = ContactMethod.objects.filter(profile=profile, contact_method_type=kind, value__iexact=email).first()
        if same is not None:
            same.is_active = True
            same.save(update_fields=["is_active", "updated_at"])
        else:
            ContactMethod.objects.create(profile=profile, contact_method_type=kind, value=email)
    elif latest.value != email:
        latest.value = email
        latest.save(update_fields=["value", "updated_at"])


@transaction.atomic
def apply(user, values, *, actor, request=None):
    """يطبّق القيم بعد التحقق، ويسجّل التغيير في التدقيق."""
    from apps.accounts.models import User
    from apps.accounts.services.phone import add_phone_number, edit_phone_number
    from apps.audit.models import AuditLog
    from apps.audit.services import record_event

    cleaned = validate(user, values)
    before = current(user)
    if "email" in cleaned and cleaned["email"] != before["email"]:
        locked = User.objects.select_for_update().get(pk=user.pk)
        locked.email = cleaned["email"]
        locked.save(update_fields=["email"])
        user.email = cleaned["email"]
        _sync_email_contact(locked, cleaned["email"])
    if "phone" in cleaned:
        phone = _primary_phone(user)
        if phone is None:
            add_phone_number(user, cleaned["phone"], make_primary=True)
        else:
            edit_phone_number(phone, cleaned["phone"])
    after = current(user)
    changed = {field: {"old": before[field] or None, "new": after[field] or None} for field in FIELDS if before[field] != after[field]}
    if changed:
        record_event(AuditLog.Action.UPDATE, actor=actor, target=user, request=request,
                     changes={"event": "contact_info_saved", "user": user.pk, "self": actor.pk == user.pk, "changed": changed})
    return after
