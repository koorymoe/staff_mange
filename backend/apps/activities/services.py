"""كتابة النشاطات: كل قرار صلاحية ونطاق هنا، وكل تغيير يُسجَّل في التدقيق بقيمه القديمة والجديدة."""

import hashlib

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied, ValidationError
from django.db import IntegrityError, connection, transaction
from django.db.models import Q
from django.utils import timezone

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.hr import files
from apps.hr.services import is_eligible
from apps.organisation.models import UnitMembership

from . import access
from .codes import CANCEL, MANAGE_TYPES, REGISTER, VIEW
from .models import Activity, ActivityAttachment, ActivityParticipant, ActivityType

FIELDS = ("activity_type_id", "title", "description", "start_date", "end_date", "hours", "location", "organizer",
          "organizing_unit_id", "notes")
DATES = ("start_date", "end_date")
MAX_ATTACHMENTS = 10


class PossibleDuplicate(Exception):
    """نشاط مشابه قائم: يتطلب إقراراً بسبب قبل الحفظ."""

    def __init__(self, rows):
        super().__init__("possible_duplicate")
        self.rows = rows


def _profile(actor):
    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    if profile is None:
        raise PermissionDenied("هذا الحساب بلا ملف شخصي.")
    return profile


def _snapshot(item):
    data = {name: getattr(item, name) for name in FIELDS}
    for name in DATES:
        data[name] = str(data[name]) if data[name] is not None else None
    data["hours"] = str(data["hours"]) if data["hours"] is not None else None
    data["participants"] = sorted(
        [user_id, role] for user_id, role in item.participants.values_list("user_id", "role")) if item.pk else []
    return data


def _participants(rows):
    """[(user_id, role)] بلا تكرار؛ موظفون فعّالون فقط."""
    wanted = {}
    for user_id, role in rows or []:
        if role not in ActivityParticipant.Role.values:
            raise ValidationError({"participants": "نوع مشاركة غير معروف."})
        wanted[int(user_id)] = role
    if not wanted:
        raise ValidationError({"participants": "اختر موظفاً واحداً على الأقل."})
    users = {user.pk: user for user in get_user_model().objects.filter(pk__in=wanted, is_active=True)}
    if len(users) != len(wanted) or not all(is_eligible(user) for user in users.values()):
        raise ValidationError({"participants": "بعض المشاركين ليسوا موظفين فعّالين."})
    return [(users[user_id], role) for user_id, role in sorted(wanted.items())]


def unit_on(user_id, day):
    """وحدة الموظف الأساسية يوم النشاط (لقطة)، أو أي انتماء فعّال يومها إن لم يكن له أساسي."""
    row = UnitMembership.objects.filter(
        Q(end_date__isnull=True) | Q(end_date__gte=day), profile__user_id=user_id, is_active=True, start_date__lte=day,
    ).order_by("-membership_type__is_primary", "pk").first()
    return row.organisation_unit_id if row else None


def _apply(item, values):
    for name in FIELDS:
        key = name[:-3] if name.endswith("_id") else name
        if key in values:
            value = values[key]
            setattr(item, name, value.pk if hasattr(value, "pk") else value)
    for name in ("title", "description", "location", "organizer", "notes"):
        setattr(item, name, (getattr(item, name) or "").strip())
    if item.activity_type_id and not item.pk and not ActivityType.objects.filter(pk=item.activity_type_id, is_active=True).exists():
        raise ValidationError({"activity_type": "هذا النوع غير فعّال."})


# --- التكرار المحتمل ---

def _normal(text):
    return " ".join((text or "").replace("ة", "ه").replace("أ", "ا").replace("إ", "ا").replace("آ", "ا").split()).lower()


def find_similar(*, activity_type_id, start_date, end_date, title, user_ids, exclude_id=None):
    """نشاطات قائمة من النوع نفسه تتقاطع فترتها مع هذا النشاط، ولها مشارك مشترك أو العنوان نفسه."""
    if not (activity_type_id and start_date):
        return []
    end = end_date or start_date
    rows = (Activity.objects.filter(state=Activity.State.ACTIVE, activity_type_id=activity_type_id, start_date__lte=end)
            .filter(Q(end_date__gte=start_date) | Q(end_date__isnull=True, start_date__gte=start_date))
            .exclude(pk=exclude_id).prefetch_related("participants"))
    found, title_key, users = [], _normal(title), set(user_ids)
    for row in rows[:50]:
        shared = len(users & {participant.user_id for participant in row.participants.all()})
        same_title = bool(title_key) and _normal(row.title) == title_key
        if shared or same_title:
            reasons = (["shared_participants"] if shared else []) + (["same_title"] if same_title else [])
            found.append({"id": row.pk, "title": row.title, "start_date": str(row.start_date), "shared_participants": shared,
                          "reasons": reasons})
    return found


def _guard_similar(item, users, acknowledge, note):
    # قفل استشاري على (النوع، اليوم): تسجيلان متزامنان للنشاط نفسه يُفحصان واحداً بعد الآخر.
    with connection.cursor() as cursor:
        cursor.execute("SELECT pg_advisory_xact_lock(hashtext(%s))", [f"activities:{item.activity_type_id}:{item.start_date}"])
    found = find_similar(activity_type_id=item.activity_type_id, start_date=item.start_date, end_date=item.end_date,
                         title=item.title, user_ids=[user.pk for user, _role in users], exclude_id=item.pk)
    item.duplicate_acknowledged, item.duplicate_note = False, ""
    if not found:
        return []
    if not acknowledge:
        raise PossibleDuplicate(found)
    if not (note or "").strip():
        raise ValidationError({"duplicate_note": "اكتب سبب الاستمرار رغم التشابه."})
    item.duplicate_acknowledged, item.duplicate_note = True, note.strip()[:500]
    return found


def _set_participants(item, users):
    """يعيد معرّفات المشاركين الجدد (لإشعارهم)."""
    current = {row.user_id: row for row in item.participants.all()}
    wanted = {user.pk: role for user, role in users}
    for user_id, row in current.items():
        if user_id not in wanted:
            row.delete()
            continue
        # لقطة الوحدة تتبع تاريخ النشاط: إن تغيّر التاريخ تُعاد لمن بقي.
        unit_id = unit_on(user_id, item.start_date)
        if row.role != wanted[user_id] or row.unit_at_activity_id != unit_id:
            row.role, row.unit_at_activity_id = wanted[user_id], unit_id
            row.save(update_fields=["role", "unit_at_activity", "updated_at"])
    for user, role in users:
        if user.pk not in current:
            ActivityParticipant.objects.create(activity=item, user=user, role=role, unit_at_activity_id=unit_on(user.pk, item.start_date))
    return [user.pk for user, _role in users if user.pk not in current]


def _save(item):
    item.full_clean()
    item.save()


def create(*, actor, values, participants, acknowledge=False, note="", uploads=(), request=None):
    access.require_somewhere(actor, REGISTER, request=request)
    profile = _profile(actor)
    users = _participants(participants)
    item = Activity(registrar=profile)
    _apply(item, values)
    if item.organizing_unit_id is None:
        raise ValidationError({"organizing_unit": "اختر الوحدة المسجِّلة."})
    access.may_register(actor, item.organizing_unit, [user for user, _role in users], REGISTER, request=request)
    uploads = list(uploads)
    if len(uploads) > MAX_ATTACHMENTS:
        raise ValidationError({"files": f"الحد الأعلى {MAX_ATTACHMENTS} مرفقات."})
    with transaction.atomic():
        acknowledged = _guard_similar(item, users, acknowledge, note)
        _save(item)
        new = _set_participants(item, users)
        from . import notify

        notify.added(item, new, actor)
        for upload in uploads:
            _attach(item, upload, actor)
        record_event(AuditLog.Action.CREATE, actor=actor, target=item, request=request, changes={
            **_snapshot(item), "attachments": len(uploads),
            "duplicate_acknowledged": [row["id"] for row in acknowledged] or None, "duplicate_note": item.duplicate_note or None,
        })
    return item


def update(*, actor, activity, values, participants=None, acknowledge=False, note="", request=None):
    access.require_on(actor, REGISTER, activity, request=request)
    probe = Activity.objects.get(pk=activity.pk)
    _apply(probe, values)
    current = probe.participants.select_related("user")
    reach = access.reachable(actor, REGISTER, current)
    hidden = [(row.user, row.role) for row in current.exclude(pk__in=reach.values("pk"))]
    if participants is None:
        mine = [(row.user, row.role) for row in reach]
    else:
        # المسجِّل لا يرى هؤلاء فلا يرسلهم؛ إرسال أحدهم صراحةً يمر بفحص النطاق أدناه كأي موظف.
        mine = _participants(participants) if participants else []
        if not mine and not hidden:
            raise ValidationError({"participants": "اختر موظفاً واحداً على الأقل."})
    access.may_register(actor, probe.organizing_unit, [user for user, _role in mine], REGISTER, request=request)
    sent = {user.pk for user, _role in mine}
    users = mine + [(user, role) for user, role in hidden if user.pk not in sent]
    with transaction.atomic():
        item = Activity.objects.select_for_update().get(pk=activity.pk)
        if item.state != Activity.State.ACTIVE:
            raise ValidationError("النشاط الملغى لا يُعدَّل.", code="cancelled")
        before = _snapshot(item)
        _apply(item, values)
        acknowledged = _guard_similar(item, users, acknowledge, note)
        _save(item)
        new = _set_participants(item, users)
        from . import notify

        notify.added(item, new, actor)
        after = _snapshot(item)
        changes = {name: {"old": before[name], "new": after[name]} for name in after if before[name] != after[name]}
        if acknowledged:
            changes["duplicate_acknowledged"] = {"with": [row["id"] for row in acknowledged], "note": item.duplicate_note}
        if changes:
            record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request, changes=changes)
    return item


def cancel(*, actor, activity, reason, request=None):
    access.require_on(actor, CANCEL, activity, request=request)
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": "سبب الإلغاء مطلوب."})
    with transaction.atomic():
        item = Activity.objects.select_for_update().get(pk=activity.pk)
        if item.state == Activity.State.CANCELLED:
            raise ValidationError("هذا النشاط ملغى أصلاً.", code="cancelled")
        item.state, item.cancelled_at, item.cancelled_by, item.cancel_reason = (
            Activity.State.CANCELLED, timezone.now(), actor, reason[:500])
        item.save(update_fields=["state", "cancelled_at", "cancelled_by", "cancel_reason", "updated_at"])
        record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                     changes={"state": {"old": "ACTIVE", "new": "CANCELLED"}, "cancel_reason": item.cancel_reason})
        from . import notify

        notify.cancelled(item, actor)
    return item


# --- المرفقات ---

def _attach(item, upload, actor):
    content_type = files.inspect(upload)
    digest = hashlib.sha256()
    for chunk in upload.chunks():
        digest.update(chunk)
    upload.seek(0)
    sha = digest.hexdigest()
    if ActivityAttachment.objects.filter(activity=item, sha256=sha).exists():
        raise ValidationError({"files": f"«{upload.name}» مرفق بهذا النشاط أصلاً."})
    row = ActivityAttachment(activity=item, original_name=(upload.name or "")[:255], content_type=content_type,
                             size=upload.size, sha256=sha, uploaded_by=actor)
    row.file.save(f"x{(upload.name or '')[-10:]}", upload, save=False)
    try:
        with transaction.atomic():
            row.save()
    except IntegrityError:
        raise ValidationError({"files": f"«{upload.name}» مرفق بهذا النشاط أصلاً."}) from None
    return row


def add_attachments(*, actor, activity, uploads, request=None):
    access.require_on(actor, REGISTER, activity, request=request)
    uploads = list(uploads)
    if not uploads:
        raise ValidationError({"files": "اختر ملفاً."})
    with transaction.atomic():
        item = Activity.objects.select_for_update().get(pk=activity.pk)
        if item.state != Activity.State.ACTIVE:
            raise ValidationError("النشاط الملغى لا يُعدَّل.", code="cancelled")
        if item.attachments.count() + len(uploads) > MAX_ATTACHMENTS:
            raise ValidationError({"files": f"الحد الأعلى {MAX_ATTACHMENTS} مرفقات."})
        rows = [_attach(item, upload, actor) for upload in uploads]
        record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                     changes={"attachments_added": [row.original_name for row in rows]})
    return rows


def open_attachment(*, actor, attachment, request=None):
    """التنزيل لمن يرى النشاط بالصلاحية أو لمشارك فيه. يُسجَّل في التدقيق."""
    item = attachment.activity
    allowed = (access.visible(actor, VIEW).filter(pk=item.pk).exists()
               or item.participants.filter(user_id=getattr(actor, "pk", None)).exists())
    if not allowed:
        return None
    record_event(AuditLog.Action.READ, actor=actor, target=item, request=request,
                 changes={"event": "activity_attachment_downloaded", "attachment": attachment.pk})
    return attachment.file.open("rb")


# --- أنواع النشاط ---

def save_type(*, actor, values, type_id=None, request=None):
    access.require_global(actor, MANAGE_TYPES, request=request)
    with transaction.atomic():
        row = ActivityType.objects.select_for_update().get(pk=type_id) if type_id else ActivityType()
        before = {name: getattr(row, name) for name in ("code", "name_ar", "name_en", "sort_order", "is_active")} if type_id else {}
        for name in ("code", "name_ar", "name_en", "sort_order", "is_active"):
            if name in values:
                setattr(row, name, values[name].strip() if isinstance(values[name], str) else values[name])
        if type_id and "code" in values and values["code"] != before["code"] and row.activities.exists():
            raise ValidationError({"code": "رمز النوع لا يتغير بعد استخدامه."})
        row.full_clean()
        row.save()
        after = {name: getattr(row, name) for name in ("code", "name_ar", "name_en", "sort_order", "is_active")}
        changes = after if not type_id else {k: {"old": before[k], "new": v} for k, v in after.items() if before[k] != v}
        record_event(AuditLog.Action.UPDATE if type_id else AuditLog.Action.CREATE, actor=actor, target=row, request=request,
                     changes=changes)
    return row
