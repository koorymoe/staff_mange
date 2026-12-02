import logging
from pathlib import Path

from django.conf import settings
from django.contrib.auth import get_user_model
from django.core.exceptions import ValidationError
from django.core.mail import EmailMultiAlternatives, get_connection
from django.db import IntegrityError, transaction
from django.db.models import Count, Q
from django.template.loader import render_to_string
from django.utils import timezone

from apps.accounts.models import UserType
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.organisation.models import OrganisationUnit, Position, PositionAssignment
from apps.organisation.services import effective_assignments

from .models import MAX_ATTACHMENTS, Notification, NotificationAttachment, NotificationAudience, NotificationDelivery

logger = logging.getLogger(__name__)
User = get_user_model()

SEND = "notifications.send_notification"
REPORT = "notifications.view_notification_report"
WITHDRAW = "notifications.withdraw_notification"
MAX_EMAIL_ATTEMPTS = 3
Kind = NotificationAudience.Kind


# --- صلاحيات المرسل ---

def can_send(actor):
    return SEND in engine.held_codes(actor)


def can_target_everyone(actor):
    return engine.authorize(actor, SEND).allowed


def targetable_units(actor):
    units = OrganisationUnit.objects.filter(is_active=True, structure_version__is_active=True)
    return engine.scope_queryset(actor, SEND, units)


def sender_titles(actor):
    profile = getattr(actor, "profile", None)
    if profile is None:
        return []
    titles = []
    for assignment in effective_assignments(profile):
        title = f"{assignment.position.name_ar or assignment.position.name_en} — {assignment.organisation_unit.name}"
        if title not in titles:
            titles.append(title)
    return titles


def current_assignments():
    today = timezone.localdate()
    return PositionAssignment.objects.filter(
        Q(is_active=True, start_date__lte=today) & (Q(end_date__isnull=True) | Q(end_date__gte=today))
    )


def unit_with_descendants(unit):
    rows = OrganisationUnit.objects.filter(structure_version_id=unit.structure_version_id, is_active=True)
    children = {}
    for pk, parent_id in rows.values_list("pk", "parent_id"):
        children.setdefault(parent_id, []).append(pk)
    found, pending = [unit.pk], [unit.pk]
    while pending:
        for child in children.get(pending.pop(), []):
            if child not in found:
                found.append(child)
                pending.append(child)
    return found


def _unit_ids(audience):
    return unit_with_descendants(audience.unit) if audience.include_descendants else [audience.unit.pk]


# --- التحقق من الجمهور ---

def _decision(actor, audience, allowed_units):
    if audience.kind in (Kind.ALL, Kind.USER_TYPE):
        return engine.authorize(actor, SEND), None
    if audience.kind == Kind.POSITION:
        return engine.authorize(actor, SEND, audience.position), audience.position
    if audience.kind == Kind.UNIT:
        decision = engine.authorize(actor, SEND, audience.unit)
        if decision and audience.include_descendants:
            outside = [pk for pk in _unit_ids(audience) if pk not in allowed_units()]
            if outside:
                unit = OrganisationUnit.objects.get(pk=outside[0])
                return engine.authorize(actor, SEND, unit), unit
        return decision, audience.unit
    decision = engine.authorize(actor, SEND, audience.user)
    if decision:
        return decision, audience.user
    held = current_assignments().filter(profile__user=audience.user).values_list("organisation_unit_id", flat=True)
    shared = [pk for pk in held if pk in allowed_units()]
    if shared:
        unit = OrganisationUnit.objects.get(pk=shared[0])
        return engine.authorize(actor, SEND, unit), unit
    return decision, audience.user


def build_audiences(rows):
    audiences = []
    for row in rows or []:
        kind = row.get("kind") if isinstance(row, dict) else None
        if kind not in Kind.values:
            raise ValidationError({"audiences": "نوع جمهور غير معروف."})
        audience = NotificationAudience(kind=kind, include_descendants=bool(row.get("include_descendants", True)))
        try:
            if kind == Kind.UNIT:
                audience.unit = OrganisationUnit.objects.get(
                    pk=row.get("id"), is_active=True, structure_version__is_active=True)
            elif kind == Kind.POSITION:
                audience.position = Position.objects.get(pk=row.get("id"), is_active=True)
            elif kind == Kind.USER_TYPE:
                audience.user_type = UserType.objects.get(code=row.get("id"), is_active=True)
            elif kind == Kind.USER:
                audience.user = User.objects.get(pk=row.get("id"), is_active=True)
        except (OrganisationUnit.DoesNotExist, Position.DoesNotExist, UserType.DoesNotExist, User.DoesNotExist,
                ValueError, TypeError):
            raise ValidationError({"audiences": "أحد المستلمين المحددين غير موجود أو غير فعّال."})
        if kind != Kind.UNIT:
            audience.include_descendants = False
        audiences.append(audience)
    if not audiences:
        raise ValidationError({"audiences": "اختر جمهوراً واحداً على الأقل."})
    everyone = [audience for audience in audiences if audience.kind == Kind.ALL]
    return everyone[:1] or audiences


def authorize_audiences(actor, audiences, request=None):
    cache = {}

    def allowed_units():
        if "units" not in cache:
            cache["units"] = set(targetable_units(actor).values_list("pk", flat=True))
        return cache["units"]

    for audience in audiences:
        decision, resource = _decision(actor, audience, allowed_units)
        if not decision:
            engine.deny(actor, decision, resource=resource, request=request)


# --- حساب المستلمين ---

def resolve_recipients(audiences, exclude=None):
    users = User.objects.filter(is_active=True)
    if any(audience.kind == Kind.ALL for audience in audiences):
        matched = users
    else:
        condition = Q(pk__in=[])
        unit_ids, position_ids = set(), set()
        for audience in audiences:
            if audience.kind == Kind.UNIT:
                unit_ids.update(_unit_ids(audience))
            elif audience.kind == Kind.POSITION:
                position_ids.add(audience.position_id)
            elif audience.kind == Kind.USER_TYPE:
                condition |= Q(user_types=audience.user_type)
            elif audience.kind == Kind.USER:
                condition |= Q(pk=audience.user_id)
        if unit_ids or position_ids:
            holders = current_assignments().filter(
                Q(organisation_unit_id__in=unit_ids) | Q(position_id__in=position_ids)
            ).values_list("profile__user_id", flat=True)
            condition |= Q(pk__in=holders)
        matched = users.filter(condition)
    if exclude is not None:
        matched = matched.exclude(pk=exclude.pk)
    return User.objects.filter(pk__in=matched.values("pk"))


def preview(actor, rows, request=None):
    if not can_send(actor):
        engine.require(actor, SEND, request=request)
    audiences = build_audiences(rows)
    authorize_audiences(actor, audiences, request)
    return resolve_recipients(audiences, exclude=actor).count()


# --- الإرسال والسحب ---

def send_notification(*, actor, request=None, audiences, title, body, priority=Notification.Priority.NORMAL,
                      category=Notification.Category.ANNOUNCEMENT, sender_title="", requires_acknowledgement=False,
                      send_email=False, publish_at=None, expires_at=None, attachments=()):
    if not can_send(actor):
        engine.require(actor, SEND, request=request)
    audiences = build_audiences(audiences)
    if sender_title and sender_title not in sender_titles(actor):
        raise ValidationError({"sender_title": "الصفة المختارة لا تطابق مناصبك الحالية."})
    attachments = list(attachments)
    if len(attachments) > MAX_ATTACHMENTS:
        raise ValidationError({"attachments": f"الحد الأعلى {MAX_ATTACHMENTS} مرفقات."})
    files = [NotificationAttachment(file=upload, name=Path(upload.name).name[:255], size=upload.size) for upload in attachments]
    for row in files:
        try:
            row.full_clean(exclude=["notification"])
        except ValidationError as error:
            raise ValidationError({"attachments": f"{row.name}: " + " ".join(error.messages)})
    now = timezone.now()
    publish_at = publish_at if publish_at and publish_at > now else now
    if expires_at is not None and expires_at <= publish_at:
        raise ValidationError({"expires_at": "وقت الانتهاء يجب أن يكون بعد وقت النشر."})
    authorize_audiences(actor, audiences, request)
    with transaction.atomic():
        notification = Notification(
            title=title.strip(), body=body.strip(), priority=priority, category=category, sender=actor,
            sender_title=sender_title, requires_acknowledgement=requires_acknowledgement, send_email=send_email,
            publish_at=publish_at, expires_at=expires_at,
        )
        notification.full_clean()
        recipients = list(resolve_recipients(audiences, exclude=actor).only("pk", "email"))
        if not recipients:
            raise ValidationError({"audiences": "لا يوجد مستلمون حاليون ضمن الجمهور المختار."})
        notification.save()
        for audience in audiences:
            audience.notification = notification
        NotificationAudience.objects.bulk_create(audiences)
        for row in files:
            row.notification = notification
            row.save()
        NotificationDelivery.objects.bulk_create([
            NotificationDelivery(
                notification=notification, recipient=user, email=user.email if send_email else "",
                email_status=(NotificationDelivery.Email.NONE if not send_email
                              else NotificationDelivery.Email.PENDING if user.email
                              else NotificationDelivery.Email.NOT_AVAILABLE),
            )
            for user in recipients
        ], batch_size=500)
        record_event(AuditLog.Action.CREATE, actor=actor, target=notification, request=request, changes={
            "recipients": len(recipients),
            "audiences": sorted({audience.kind for audience in audiences}),
            "send_email": send_email,
            "attachments": len(files),
        })
        if send_email:
            transaction.on_commit(dispatch_due_emails)
    return notification


def can_manage(actor, notification, code):
    return notification.sender_id == actor.pk or engine.authorize(actor, code).allowed


def withdraw(*, actor, notification, request=None):
    if not can_manage(actor, notification, WITHDRAW):
        engine.require(actor, WITHDRAW, request=request)
    with transaction.atomic():
        notification = Notification.objects.select_for_update().get(pk=notification.pk)
        if notification.withdrawn_at is not None:
            raise ValidationError({"detail": "التبليغ مسحوب مسبقاً."})
        notification.withdrawn_at, notification.withdrawn_by = timezone.now(), actor
        notification.save(update_fields=["withdrawn_at", "withdrawn_by", "updated_at"])
        notification.deliveries.filter(email_status=NotificationDelivery.Email.PENDING).update(
            email_status=NotificationDelivery.Email.NONE)
        record_event(AuditLog.Action.SOFT_DELETE, actor=actor, target=notification, request=request,
                     changes={"event": "withdrawn"})
    return notification


# --- صندوق الوارد ---

def inbox(user):
    now = timezone.now()
    return (
        NotificationDelivery.objects.filter(
            recipient=user, notification__withdrawn_at__isnull=True, notification__publish_at__lte=now,
        )
        .filter(Q(notification__expires_at__isnull=True) | Q(notification__expires_at__gt=now))
        .select_related("notification", "notification__sender__profile")
        .prefetch_related("notification__attachments")
        .order_by("-notification__publish_at", "-pk")
    )


def mark_read(delivery, request=None):
    if delivery.read_at is None:
        delivery.read_at = timezone.now()
        delivery.save(update_fields=["read_at", "updated_at"])
        record_event(AuditLog.Action.DELIVERY_READ, actor=delivery.recipient, target=delivery.notification,
                     request=request)
    return delivery


def mark_all_read(user):
    return inbox(user).filter(read_at__isnull=True).update(read_at=timezone.now())


def acknowledge(delivery, request=None):
    if not delivery.notification.requires_acknowledgement:
        raise ValidationError({"detail": "هذا التبليغ لا يتطلب إقراراً."})
    if delivery.acknowledged_at is None:
        now = timezone.now()
        delivery.acknowledged_at = now
        delivery.read_at = delivery.read_at or now
        delivery.save(update_fields=["acknowledged_at", "read_at", "updated_at"])
        record_event(AuditLog.Action.DELIVERY_ACKNOWLEDGED, actor=delivery.recipient,
                     target=delivery.notification, request=request)
    return delivery


# --- المرفقات ---

def can_open_attachment(user, attachment):
    notification = attachment.notification
    if notification.sender_id == user.pk or engine.authorize(user, REPORT).allowed:
        return True
    return inbox(user).filter(notification=notification).exists()


# --- التقارير ---

def sent_queryset(actor):
    # إشعارات النظام ليست «مرسَلة» من أحد: لا تظهر في القائمة ولا في تقاريرها.
    queryset = Notification.objects.filter(is_system=False).select_related("sender__profile").prefetch_related("attachments")
    if not engine.authorize(actor, REPORT).allowed:
        queryset = queryset.filter(sender=actor)
    return queryset.annotate(
        total=Count("deliveries", distinct=True),
        read=Count("deliveries", filter=Q(deliveries__read_at__isnull=False), distinct=True),
        acknowledged=Count("deliveries", filter=Q(deliveries__acknowledged_at__isnull=False), distinct=True),
    ).order_by("-publish_at", "-pk")


def email_summary(notification):
    rows = notification.deliveries.values("email_status").annotate(total=Count("pk"))
    return {row["email_status"]: row["total"] for row in rows}


# --- البريد الإلكتروني ---

def _email_message(delivery, connection):
    notification = delivery.notification
    base = getattr(settings, "FRONTEND_BASE_URL", "") or "http://localhost:3000"
    context = {
        "notification": notification,
        "sender": notification.sender_title or notification.sender.get_username(),
        "link": f"{base.rstrip('/')}/notifications?open={notification.pk}",
    }
    message = EmailMultiAlternatives(
        subject=f"[{notification.get_priority_display()}] {notification.title}",
        body=render_to_string("notifications/email.txt", context),
        to=[delivery.email], connection=connection,
    )
    message.attach_alternative(render_to_string("notifications/email.html", context), "text/html")
    for attachment in notification.attachments.all():
        with attachment.file.open("rb") as handle:
            message.attach(attachment.name, handle.read())
    return message


def _due_emails():
    return NotificationDelivery.objects.filter(
        email_status=NotificationDelivery.Email.PENDING, email_attempts__lt=MAX_EMAIL_ATTEMPTS,
        notification__withdrawn_at__isnull=True, notification__publish_at__lte=timezone.now(),
    )


# --- كل رسالة تُقفل قبل إرسالها حتى لا يرسلها تشغيلان متزامنان ---

def dispatch_due_emails(limit=500):
    sent, seen = 0, set()
    if not _due_emails().exists():
        return sent
    with get_connection() as connection:
        while len(seen) < limit:
            with transaction.atomic():
                delivery = (
                    _due_emails().exclude(pk__in=seen)
                    .select_for_update(skip_locked=True, of=("self",))
                    .select_related("notification", "notification__sender").order_by("pk").first()
                )
                if delivery is None:
                    break
                seen.add(delivery.pk)
                delivery.email_attempts += 1
                try:
                    _email_message(delivery, connection).send()
                except Exception as error:
                    logger.warning("Notification email %s failed: %s", delivery.pk, type(error).__name__)
                    delivery.email_error = type(error).__name__
                    if delivery.email_attempts >= MAX_EMAIL_ATTEMPTS:
                        delivery.email_status = NotificationDelivery.Email.FAILED
                        record_event(AuditLog.Action.DELIVERY_FAILED, target=delivery.notification,
                                     changes={"recipient": delivery.recipient_id})
                else:
                    delivery.email_status = NotificationDelivery.Email.SENT
                    delivery.email_sent_at, delivery.email_error = timezone.now(), ""
                    sent += 1
                delivery.save(update_fields=["email_status", "email_sent_at", "email_attempts", "email_error", "updated_at"])
    return sent


def notify_system(*, recipients, title, body, event_key, sender, priority=Notification.Priority.NORMAL, source="", link=""):
    """إشعار نظام لأشخاص محددين (لا جمهور عام): لا يشترط صلاحية الإرسال، ولا بريد، ولا يتكرر للحدث نفسه.

    يُستدعى بعد نجاح معاملة الحدث (transaction.on_commit)، فلا يصل إشعار عن حدث تراجع.
    يعيد الإشعار، أو None إن لم يبقَ مستلم أو أُرسل الحدث من قبل."""
    users = list(User.objects.filter(pk__in=[getattr(user, "pk", user) for user in recipients], is_active=True).only("pk"))
    if not users or not event_key:
        return None
    if Notification.objects.filter(event_key=event_key).exists():
        return None
    try:
        with transaction.atomic():
            notification = Notification(
                title=title.strip()[:200], body=body.strip(), priority=priority, category=Notification.Category.SYSTEM,
                sender=sender, is_system=True, event_key=event_key[:200], publish_at=timezone.now(),
                source=source[:30], link=link[:300],
            )
            notification.full_clean(exclude=["event_key", "is_system", "source", "link"])
            notification.save()
            NotificationDelivery.objects.bulk_create(
                [NotificationDelivery(notification=notification, recipient=user, email_status=NotificationDelivery.Email.NONE)
                 for user in users], batch_size=500)
            record_event(AuditLog.Action.CREATE, actor=sender, target=notification,
                         changes={"system": True, "event_key": event_key, "recipients": len(users)})
    except IntegrityError:
        # حدث متزامن سبق إلى المفتاح نفسه: لا تكرار.
        return None
    return notification
