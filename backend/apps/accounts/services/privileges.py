from django.core.exceptions import ImproperlyConfigured, PermissionDenied
from django.db import connection, transaction
from django.db.models import Q

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from core.system_actor import SystemActor

from ..models import User


FLAGS = ("is_active", "is_staff", "is_superuser")
RELATIONS = ("groups", "user_permissions")

LOCK_NAMESPACE = 16707
PRIVILEGES_LOCK = 1

SELF_MESSAGE = "لا يمكن تعديل صلاحيات حسابك أو حالته بنفسك."
NOT_ALLOWED_MESSAGE = "تعديل صلاحيات الحسابات وحالتها مقصور على مدير نظام فعّال."
LAST_ADMINISTRATOR_MESSAGE = "لا يمكن إزالة آخر مدير نظام فعّال."


def _lock_privileges():
    if not connection.in_atomic_block:
        raise RuntimeError("The privileges lock must be taken inside transaction.atomic(); outside it it is released at once.")
    with connection.cursor() as cursor:
        cursor.execute("SELECT current_setting('transaction_isolation')")
        isolation = cursor.fetchone()[0]
        if isolation != "read committed":
            raise ImproperlyConfigured(f"The privileges lock needs READ COMMITTED isolation; this transaction runs {isolation!r}.")
        cursor.execute("SELECT pg_advisory_xact_lock(%s, %s)", [LOCK_NAMESPACE, PRIVILEGES_LOCK])


def is_administrator(user):
    return user.is_active and user.is_staff and user.is_superuser


def _require_actor(actor):
    if actor is None:
        raise ImproperlyConfigured("Account privilege changes need an explicit actor (a user, or a SystemActor).")


def privilege_refusal(actor, target):
    if isinstance(actor, SystemActor):
        return None
    if not (actor.is_authenticated and actor.is_active and actor.is_superuser):
        return NOT_ALLOWED_MESSAGE
    if actor.pk == target.pk:
        return SELF_MESSAGE
    return None


def may_change_privileges(actor, target):
    return actor is not None and privilege_refusal(actor, target) is None


def _would_remove_last_administrator(target, new_flags, *, exclude_pk):
    after = {flag: new_flags.get(flag, getattr(target, flag)) for flag in FLAGS}
    if not is_administrator(target) or (after["is_active"] and after["is_staff"] and after["is_superuser"]):
        return False
    return not User.objects.filter(is_active=True, is_staff=True, is_superuser=True).exclude(pk=exclude_pk).exists()


def check_flag_change(actor, target, flags):
    _require_actor(actor)
    changed = {flag: bool(value) for flag, value in flags.items() if getattr(target, flag) != bool(value)}
    if not changed:
        return
    refusal = privilege_refusal(actor, target)
    if refusal:
        raise PermissionDenied(refusal)
    if _would_remove_last_administrator(target, changed, exclude_pk=target.pk):
        raise PermissionDenied(LAST_ADMINISTRATOR_MESSAGE)


def _locked_target(actor, user):
    _lock_privileges()
    target = User.objects.select_for_update().get(pk=user.pk)
    if not isinstance(actor, SystemActor):
        actor = User.objects.filter(pk=actor.pk).first() or actor
    return target, actor


def set_account_flags(*, actor, user, request=None, **flags):
    _require_actor(actor)
    unknown = set(flags) - set(FLAGS)
    if unknown:
        raise TypeError(f"Not account access flags: {sorted(unknown)}")
    with transaction.atomic():
        target, current_actor = _locked_target(actor, user)
        changes = {
            flag: {"old": getattr(target, flag), "new": bool(value)}
            for flag, value in flags.items()
            if getattr(target, flag) != bool(value)
        }
        if changes:
            refusal = privilege_refusal(current_actor, target)
            if refusal:
                raise PermissionDenied(refusal)
            new_flags = {flag: change["new"] for flag, change in changes.items()}
            if _would_remove_last_administrator(target, new_flags, exclude_pk=target.pk):
                raise PermissionDenied(LAST_ADMINISTRATOR_MESSAGE)
            for flag, value in new_flags.items():
                setattr(target, flag, value)
            target.save(update_fields=[*changes, "updated_at"])
            record_event(AuditLog.Action.UPDATE, actor=actor, target=target, request=request, changes=changes)
    for flag in changes:
        setattr(user, flag, getattr(target, flag))
    return user


IDENTITY_FIELDS = ("username", "email", "student_number", "employee_number", "types")
CREDENTIALS_MESSAGE = "تعديل كلمة مرور حساب موظف أو معرّفات دخوله مقصور على صاحبه أو مدير نظام فعّال."
OWNER_OR_SUPERUSER_FIELDS = ("email",)
OWN_IDENTITY_MESSAGE = "تعديل اسم المستخدم أو الرقم الجامعي أو الوظيفي لحسابك يتم عبر مدير نظام فعّال."
EMAIL_MESSAGE = "تعديل البريد الإلكتروني للحساب مقصور على صاحبه أو مدير نظام فعّال."


PASSWORD = "password"
SET_USER_PASSWORD = "accounts.set_user_password"
CHANGE_USER_TYPES = "accounts.change_user_types"
CHANGE_USER_IDENTITY = "accounts.change_user_identity"
FIELD_CODES = {
    PASSWORD: SET_USER_PASSWORD,
    "types": CHANGE_USER_TYPES,
    "username": CHANGE_USER_IDENTITY,
    "student_number": CHANGE_USER_IDENTITY,
    "employee_number": CHANGE_USER_IDENTITY,
}
IDENTIFIERS = ("username", "student_number", "employee_number")
OWNER_DECIDED_ELSEWHERE = ("types", *IDENTIFIERS)
OWN_IDENTITY = "OWN_IDENTITY"
PROTECTED_ACCOUNT = "PROTECTED_ACCOUNT"
EMAIL_OWNER_OR_SUPERUSER = "EMAIL_OWNER_OR_SUPERUSER"


class CredentialsRefused(PermissionDenied):

    def __init__(self, message, decision=None, target=None):
        super().__init__(message)
        self.decision, self.target = decision, target

    def record(self, actor, request=None):
        if self.decision is None:
            return
        try:
            engine.deny(actor, self.decision, resource=self.target, request=request)
        except PermissionDenied:
            pass


def _codes(fields):
    return sorted({FIELD_CODES[name] for name in fields or () if name in FIELD_CODES})


def _credentials_check(actor, target, fields, *, lock):
    _require_actor(actor)
    if isinstance(actor, SystemActor):
        return None, None
    own = target.pk is not None and actor.pk == target.pk
    own_decided = set(fields or ()) & set(OWNER_DECIDED_ELSEWHERE) if own else set()
    if own and not own_decided:
        return None, None
    if User.objects.filter(pk=actor.pk, is_active=True, is_superuser=True).exists():
        return None, None
    codes = _codes(own_decided if own else fields)
    if target.pk is not None and User.objects.filter(Q(is_staff=True) | Q(is_superuser=True), pk=target.pk).exists():
        if codes:
            return CREDENTIALS_MESSAGE, engine.Decision(False, codes[0], PROTECTED_ACCOUNT)
        email = fields is not None and set(fields) & set(OWNER_OR_SUPERUSER_FIELDS)
        return CREDENTIALS_MESSAGE, (engine.Decision(False, None, PROTECTED_ACCOUNT) if email else None)
    if own and own_decided & set(IDENTIFIERS):
        return OWN_IDENTITY_MESSAGE, engine.Decision(False, CHANGE_USER_IDENTITY, OWN_IDENTITY)
    if not own and fields is not None and set(fields) & set(OWNER_OR_SUPERUSER_FIELDS):
        return EMAIL_MESSAGE, engine.Decision(False, None, EMAIL_OWNER_OR_SUPERUSER)
    for code in codes:
        decision = engine.authorize(actor, code, target if target.pk is not None else None, lock=lock)
        if not decision:
            return str(engine.DENIED_MESSAGE), decision
    return None, None


def credentials_refusal(actor, target, fields=None):
    return _credentials_check(actor, target, fields, lock=False)[0]


def credentials_refused(actor, target, fields=None):
    message, decision = _credentials_check(actor, target, fields, lock=False)
    return None if message is None else CredentialsRefused(message, decision, target if target.pk is not None else None)


def may_manage_credentials(actor, target, fields=None):
    return actor is not None and credentials_refusal(actor, target, fields) is None


def _lock_account_rows(actor, target):
    pks = {target.pk} | ({actor.pk} if not isinstance(actor, SystemActor) else set())
    list(User.objects.select_for_update().filter(pk__in=pks).order_by("pk").values_list("pk", flat=True))


def lock_credentials(actor, target, fields=None):
    if not connection.in_atomic_block:
        raise RuntimeError("lock_credentials() must run inside the transaction that changes the account.")
    _require_actor(actor)
    _lock_account_rows(actor, target)
    message, decision = _credentials_check(actor, target, fields, lock=True)
    if message:
        raise CredentialsRefused(message, decision, target)


def _group_labels(groups):
    return sorted(group.name for group in groups)


def _permission_labels(permissions):
    return sorted(f"{permission.content_type.app_label}.{permission.codename}" for permission in permissions)


def set_account_relations(*, actor, user, request=None, groups=None, user_permissions=None):
    _require_actor(actor)
    with transaction.atomic():
        target, current_actor = _locked_target(actor, user)
        wanted = {}
        if groups is not None:
            wanted["groups"] = (target.groups, list(groups), _group_labels)
        if user_permissions is not None:
            wanted["user_permissions"] = (
                target.user_permissions, list(user_permissions), _permission_labels
            )
        changes = {}
        for name, (manager, new, label) in wanted.items():
            current = list(manager.select_related("content_type") if name == "user_permissions" else manager.all())
            if {item.pk for item in current} != {item.pk for item in new}:
                changes[name] = (manager, new, {"old": label(current), "new": label(new)})
        if changes:
            refusal = privilege_refusal(current_actor, target)
            if refusal:
                raise PermissionDenied(refusal)
            for manager, new, _diff in changes.values():
                manager.set(new)
            record_event(
                AuditLog.Action.UPDATE, actor=actor, target=target, request=request,
                changes={name: diff for name, (_manager, _new, diff) in changes.items()},
            )
    return user
