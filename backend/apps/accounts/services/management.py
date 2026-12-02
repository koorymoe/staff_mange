from datetime import timedelta

from django.contrib.auth.password_validation import validate_password
from django.core.exceptions import ValidationError
from django.contrib.contenttypes.models import ContentType
from django.db import transaction
from django.db.models import OuterRef, Q, Subquery
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine

from ..models import User
from .account import create_account
from .privileges import PASSWORD, CredentialsRefused, lock_credentials


VIEW_USER = "accounts.view_user"
ADD_USER = "accounts.add_user"


class _Refusal(Exception):
    def __init__(self, decision):
        super().__init__(decision.reason)
        self.decision = decision


def visible_users(actor, queryset=None):
    return engine.scope_queryset(actor, VIEW_USER, queryset if queryset is not None else User.objects.all())


def create_user(*, actor, request=None, username, password=None, email="", user_types=(), first_name="", last_name="",
                display_name="", student_number="", employee_number="", phone=None, phone_country=None):
    try:
        with transaction.atomic():
            decision = engine.authorize(actor, ADD_USER, None, lock=True)
            if not decision:
                raise _Refusal(decision)
            user = create_account(
                username=username, password=password, email=email, user_types=user_types, first_name=first_name,
                last_name=last_name, display_name=display_name, student_number=student_number,
                employee_number=employee_number, actor=actor, must_change_password=bool(password),
            )
            if phone:
                from .phone import add_phone_number

                add_phone_number(user, phone, country=phone_country, make_primary=True)
            record_event(
                AuditLog.Action.CREATE, actor=actor, target=user, request=request,
                changes={
                    "username": user.username,
                    "user_types": sorted(user_type.code for user_type in user_types),
                    "sign_in": "password_set" if password else "no_password",
                    "phone": bool(phone),
                },
            )
    except _Refusal as refusal:
        engine.deny(actor, refusal.decision, resource=None, request=request)
    return user


def set_user_password(*, actor, user, password, request=None):
    try:
        with transaction.atomic():
            lock_credentials(actor, user, (PASSWORD,))
            target = User.objects.get(pk=user.pk)
            validate_password(password, target)
            target.set_password(password)
            # كلمة مرور يضعها غيره: يغيّرها صاحبها أول دخول
            target.must_change_password = target.pk != actor.pk
            target.save(update_fields=["password", "must_change_password", "updated_at"])
            record_event(AuditLog.Action.UPDATE, actor=actor, target=target, request=request,
                         changes={"event": "password_set"})
    except CredentialsRefused as refused:
        refused.record(actor, request)
        raise
    return target


STATISTIC_TYPES = {"students": "student", "teaching_staff": "teaching_staff", "employees": "employee"}


def user_statistics(actor):
    if VIEW_USER not in engine.held_codes(actor):
        return None
    active = visible_users(actor, User.objects.filter(is_active=True))
    counts = {"users": active.count()}
    for key, code in STATISTIC_TYPES.items():
        counts[key] = active.filter(user_types__code=code).distinct().count()
    return counts


# --- آخر ظهور وأجهزة الدخول من سجل التدقيق ---

ONLINE_WINDOW = timedelta(minutes=15)


def with_activity(queryset):
    events = AuditLog.objects.filter(actor=OuterRef("pk")).order_by("-created_at")
    logins = events.filter(action=AuditLog.Action.LOGIN)
    return queryset.annotate(
        last_seen=Subquery(events.values("created_at")[:1]),
        last_device=Subquery(logins.values("device_type")[:1]),
        last_browser=Subquery(logins.values("browser")[:1]),
    )


def user_overview(actor):
    if VIEW_USER not in engine.held_codes(actor):
        return None
    now = timezone.now()
    rows = list(with_activity(visible_users(actor, User.objects.all())).values("is_active", "last_seen", "last_device"))
    activity = {"online": 0, "today": 0, "week": 0, "older": 0, "never": 0}
    devices = {"desktop": 0, "mobile": 0, "tablet": 0, "unknown": 0}
    status = {"active": 0, "inactive": 0}
    start_of_day = _day_start(now)
    for row in rows:
        seen = row["last_seen"]
        if seen is None:
            activity["never"] += 1
        elif now - seen <= ONLINE_WINDOW:
            activity["online"] += 1
        elif seen >= start_of_day:
            activity["today"] += 1
        elif now - seen <= timedelta(days=7):
            activity["week"] += 1
        else:
            activity["older"] += 1
        device = row["last_device"] if row["last_device"] in devices else "unknown"
        devices[device] += 1
        status["active" if row["is_active"] else "inactive"] += 1
    return {"total": len(rows), "activity": activity, "devices": devices, "status": status}


ACTIVITY_BUCKETS = ("online", "today", "week", "older", "never")
DEVICE_BUCKETS = ("desktop", "mobile", "tablet", "unknown")


def _day_start(now):
    return timezone.localtime(now).replace(hour=0, minute=0, second=0, microsecond=0)


# --- تصفية الحسابات حسب جزء من المخطط (يتطابق مع تقسيم user_overview) ---

def filter_by_activity(queryset, activity=None, device=None):
    now = timezone.now()
    online_since, day_start, week_since = now - ONLINE_WINDOW, _day_start(now), now - timedelta(days=7)
    if activity == "never":
        queryset = queryset.filter(last_seen__isnull=True)
    elif activity == "online":
        queryset = queryset.filter(last_seen__gte=online_since)
    elif activity == "today":
        queryset = queryset.filter(last_seen__lt=online_since, last_seen__gte=day_start)
    elif activity == "week":
        queryset = queryset.filter(last_seen__lt=online_since, last_seen__gte=week_since).exclude(last_seen__gte=day_start)
    elif activity == "older":
        queryset = queryset.filter(last_seen__lt=week_since).exclude(last_seen__gte=day_start)
    if device in ("desktop", "mobile", "tablet"):
        queryset = queryset.filter(last_device=device)
    elif device == "unknown":
        queryset = queryset.filter(Q(last_device__isnull=True) | ~Q(last_device__in=("desktop", "mobile", "tablet")))
    return queryset


# --- حركة الحساب: ما فعله بنفسه، وما فُعل على حسابه أو ملفه ---

def user_history(user, *, limit=100, action=None):
    on_account = Q(target_content_type=ContentType.objects.get_for_model(User), target_object_id=user.pk)
    profile = getattr(user, "profile", None)
    if profile is not None:
        on_account |= Q(target_content_type=ContentType.objects.get_for_model(type(profile)), target_object_id=profile.pk)
    rows = (AuditLog.objects.filter(Q(actor=user) | on_account)
            .select_related("target_content_type", "actor__profile").order_by("-created_at"))
    if action:
        rows = rows.filter(action=action)
    return rows[:limit]


def change_own_password(*, user, current_password, new_password, request=None):
    """الموظف يغيّر كلمة مروره بنفسه (بعد إدخال الحالية)، فتُرفع عنه بوابة «يجب تغيير كلمة المرور»."""
    target = User.objects.get(pk=user.pk)
    if not target.check_password(current_password or ""):
        raise ValidationError({"current_password": ["كلمة المرور الحالية غير صحيحة."]})
    if current_password == new_password:
        raise ValidationError({"new_password": ["اختر كلمة مرور مختلفة عن الحالية."]})
    validate_password(new_password, target)
    with transaction.atomic():
        target.set_password(new_password)
        target.must_change_password = False
        target.save(update_fields=["password", "must_change_password", "updated_at"])
        record_event(AuditLog.Action.UPDATE, actor=target, target=target, request=request,
                     changes={"event": "own_password_changed"})
    return target
