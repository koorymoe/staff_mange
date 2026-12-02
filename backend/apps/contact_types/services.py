from contextlib import contextmanager
from contextvars import ContextVar

from django.core.exceptions import ValidationError
from django.core.validators import validate_email
from django.db import IntegrityError, transaction
from django.utils.translation import gettext_lazy as _

from apps.accounts.models import PhoneNumber, User
from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine

from . import codes
from .models import ContactMethod, ContactMethodType

EDITABLE_FIELDS = ("contact_method_type", "value", "phone_number")


class _Refusal(Exception):
    def __init__(self, decision, resource):
        super().__init__(decision.reason)
        self.decision, self.resource = decision, resource


_deciding = ContextVar("contact_types_deciding", default=False)


@contextmanager
def deciding_block(actor, request):
    if _deciding.get():
        with transaction.atomic():
            yield
        return
    token = _deciding.set(True)
    try:
        with transaction.atomic():
            yield
    except _Refusal as refusal:
        resource = refusal.resource if getattr(refusal.resource, "pk", None) else None
        engine.deny(actor, refusal.decision, resource=resource, request=request)
    finally:
        _deciding.reset(token)


def _require(actor, code, resource):
    decision = engine.authorize(actor, code, resource, lock=True)
    if not decision:
        raise _Refusal(decision, resource)
    return decision


def visible_contact_methods(actor, queryset=None):
    if queryset is None:
        queryset = ContactMethod.objects.all()
    return engine.scope_queryset(actor, codes.VIEW, queryset)


def _check(contact_method, *, type_changed):
    value = (contact_method.value or "").strip()
    contact_method.value = value
    has_phone = contact_method.phone_number_id is not None
    if bool(value) == has_phone:
        raise ValidationError(_("Give either a value or one of your registered phone numbers — exactly one."), code="value_or_phone")
    kind = ContactMethodType.objects.filter(pk=contact_method.contact_method_type_id).first()
    if kind is None:
        raise ValidationError({"contact_method_type": _("No such contact method type.")})
    if type_changed and not kind.is_active:
        raise ValidationError({"contact_method_type": _("This contact method type is inactive.")}, code="inactive_type")
    if has_phone:
        owner_user_id = Profile.objects.filter(pk=contact_method.profile_id).values_list("user_id", flat=True).first()
        phone = PhoneNumber.objects.filter(pk=contact_method.phone_number_id).values("user_id", "is_active").first()
        if phone is None or phone["user_id"] != owner_user_id:
            raise ValidationError({"phone_number": _("This phone number does not belong to this person.")}, code="foreign_phone")
        if not phone["is_active"]:
            raise ValidationError({"phone_number": _("This phone number is inactive.")}, code="inactive_phone")
    if value and kind.is_email:
        try:
            validate_email(value)
        except ValidationError as error:
            raise ValidationError({"value": error.messages}, code="invalid_email") from error
        # الإيميل وسيلة تسجيل دخول أيضاً، فلا يجوز أن يحمله حسابان؛ نمنع تكراره على حساب آخر.
        owner_user_id = Profile.objects.filter(pk=contact_method.profile_id).values_list("user_id", flat=True).first()
        if User.objects.exclude(pk=owner_user_id).filter(email__iexact=value).exists():
            raise ValidationError({"value": _("This email is already used by another account.")}, code="duplicate_email")
    contact_method.full_clean(validate_constraints=False)


# --- الإيميل وسيلة اتصال ووسيلة تسجيل دخول في آنٍ واحد؛ نُبقي إيميل الحساب (User.email) مطابقاً
# لأحدث إيميل مُفعّل في وسائل اتصال صاحبه. أي تغيير على إيميل (إضافة/تعديل/تفعيل/تعطيل) يستدعي هذا. ---

def _sync_login_email(*, actor, profile_id, request):
    user_id = Profile.objects.filter(pk=profile_id).values_list("user_id", flat=True).first()
    if not user_id:
        return
    email_type_ids = list(ContactMethodType.objects.filter(code__iexact="email").values_list("pk", flat=True))
    latest = ""
    if email_type_ids:
        latest = (ContactMethod.objects.filter(profile_id=profile_id, contact_method_type_id__in=email_type_ids,
                                               is_active=True).exclude(value="")
                  .order_by("-updated_at", "-pk").values_list("value", flat=True).first()) or ""
    user = User.objects.select_for_update().get(pk=user_id)
    if (user.email or "") != latest:
        old = user.email
        user.email = latest
        user.save(update_fields=["email"])
        record_event(AuditLog.Action.UPDATE, actor=actor, target=user, request=request,
                     changes={"event": "login_email_synced", "email": {"old": old or None, "new": latest or None}})


def _save(contact_method, **kwargs):
    try:
        with transaction.atomic():
            contact_method.save(**kwargs)
    except IntegrityError as error:
        raise ValidationError(_("This person already has this contact method."), code="duplicate") from error


def _audit_value(contact_method, name):
    value = getattr(contact_method, f"{name}_id" if name in ("profile", "contact_method_type", "phone_number") else name)
    return value if value != "" else None


def create_contact_method(*, actor, profile, contact_method_type, value="", phone_number=None, request=None):
    contact_method = ContactMethod(profile=profile, contact_method_type=contact_method_type, value=value or "",
                                   phone_number=phone_number)
    with deciding_block(actor, request):
        _require(actor, codes.ADD, contact_method)
        _check(contact_method, type_changed=True)
        _save(contact_method)
        record_event(
            AuditLog.Action.CREATE, actor=actor, target=contact_method, request=request,
            changes={name: _audit_value(contact_method, name) for name in ("profile", *EDITABLE_FIELDS)},
        )
        _sync_login_email(actor=actor, profile_id=contact_method.profile_id, request=request)
    return contact_method


def _locked(contact_method):
    return ContactMethod.objects.select_for_update().get(pk=contact_method.pk)


def update_contact_method(*, actor, contact_method, request=None, **fields):
    unknown = sorted(set(fields) - set(EDITABLE_FIELDS))
    if unknown:
        raise ValueError(f"Not edited through update_contact_method(): {', '.join(unknown)}.")
    with deciding_block(actor, request):
        locked = _locked(contact_method)
        _require(actor, codes.CHANGE, locked)
        before = {name: _audit_value(locked, name) for name in EDITABLE_FIELDS}
        for name, value in fields.items():
            setattr(locked, name, value if name != "value" else (value or ""))
        _check(locked, type_changed=before["contact_method_type"] != locked.contact_method_type_id)
        changes = {
            name: {"old": before[name], "new": _audit_value(locked, name)}
            for name in EDITABLE_FIELDS if before[name] != _audit_value(locked, name)
        }
        if changes:
            _save(locked, update_fields=[*fields, "updated_at"])
            record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request, changes=changes)
            _sync_login_email(actor=actor, profile_id=locked.profile_id, request=request)
    return locked


def _set_active(*, actor, contact_method, active, request):
    with deciding_block(actor, request):
        locked = _locked(contact_method)
        _require(actor, codes.CHANGE if active else codes.DELETE, locked)
        if locked.is_active == active:
            message = _("This contact method is already active.") if active else _("This contact method is already inactive.")
            raise ValidationError(message, code="already_active" if active else "already_inactive")
        if active:
            _check(locked, type_changed=False)
        locked.is_active = active
        _save(locked, update_fields=["is_active", "updated_at"])
        record_event(AuditLog.Action.RESTORE if active else AuditLog.Action.SOFT_DELETE, actor=actor, target=locked,
                     request=request, changes={"is_active": {"old": not active, "new": active}})
        _sync_login_email(actor=actor, profile_id=locked.profile_id, request=request)
    return locked


def deactivate_contact_method(*, actor, contact_method, request=None):
    return _set_active(actor=actor, contact_method=contact_method, active=False, request=request)


def reactivate_contact_method(*, actor, contact_method, request=None):
    return _set_active(actor=actor, contact_method=contact_method, active=True, request=request)


def record_type_save(*, instance, is_create, actor=None, request=None):
    record_event(AuditLog.Action.CREATE if is_create else AuditLog.Action.UPDATE, actor=actor, target=instance, request=request)
