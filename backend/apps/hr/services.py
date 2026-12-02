from django.contrib.auth import get_user_model
from django.core.exceptions import ObjectDoesNotExist, PermissionDenied
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine

from . import access, codes
from .models import HEALTH_FIELDS, RECORD_FIELDS, PersonalRecord, RecordChangeRequest

User = get_user_model()


class NotEligible(ObjectDoesNotExist):
    pass


# --- الصلاحيات والأهلية ---

def holds(actor, *wanted):
    return bool(set(wanted) & set(engine.held_codes(actor)))


def is_eligible(user):
    return user.user_types.filter(code__in=codes.ELIGIBLE_TYPES).exists()


def staff():
    return User.objects.filter(user_types__code__in=codes.ELIGIBLE_TYPES).distinct()


def staff_member(actor, user_id, read_codes=codes.READ_CODES):
    """read_codes: الصلاحيات التي تكفي لهذا المسار (الافتراضي: أي صلاحية موارد بشرية؛ الوثائق تمرّر DOCUMENT_READ_CODES)."""
    if not holds(actor, *read_codes) and not access._active_superuser(actor):
        raise PermissionDenied("ليس لديك صلاحية على ملفات الموارد البشرية.")
    user = staff().filter(pk=user_id).select_related("profile").first()
    # خارج نطاق الصلاحية يُعامل كغير موجود، فلا يُكشف وجود ملف في وحدة أخرى.
    if user is None or not access.may_any(actor, user, *read_codes):
        raise NotEligible("لا يوجد موظف أو تدريسي بهذا المعرّف.")
    return user


def visible_staff(actor, read_codes=codes.READ_CODES):
    """الموظفون الذين تصل إليهم صلاحية الموارد البشرية لدى الحساب، بنطاقها."""
    return staff().filter(access.people_q(actor, *read_codes))


def can_read_documents(actor, user):
    return actor.pk == user.pk or access.may_any(actor, user, *codes.DOCUMENT_READ_CODES)


def can_change(actor, user):
    return access.may(actor, codes.CHANGE_RECORD, user)


# --- القراءة: صاحب الملف نفسه، أو من يملك صلاحية الموارد البشرية ---

def record_of(user):
    return PersonalRecord.objects.select_related(
        "birth_governorate", "birth_district", "updated_by__profile",
    ).filter(user=user).first()


def own_record(actor):
    if not is_eligible(actor):
        raise NotEligible("الملف الشخصي الوظيفي للموظفين والتدريسيين فقط.")
    return record_of(actor)


# --- الحفظ: الموارد البشرية فقط، ويُسجَّل في التدقيق ---

def _value(record, field):
    value = getattr(record, field)
    return value.pk if hasattr(value, "pk") else (value.isoformat() if hasattr(value, "isoformat") else value)


def can_approve(actor, user):
    return access.may(actor, codes.APPROVE_RECORD, user)


def pending_change(user):
    return RecordChangeRequest.objects.select_related("requested_by__profile").filter(
        user=user, status=RecordChangeRequest.Status.PENDING).first()


def _apply(record, values):
    from apps.geo.models import AdministrativeDivision
    import datetime

    for field, value in values.items():
        if field in ("birth_governorate", "birth_district"):
            value = AdministrativeDivision.objects.filter(pk=value).first() if value else None
        elif field == "birth_date" and isinstance(value, str):
            value = datetime.date.fromisoformat(value)
        setattr(record, field, value)


def save_record(*, actor, user, request=None, **fields):
    from . import policy

    unknown = set(fields) - set(RECORD_FIELDS)
    if unknown:
        raise PermissionDenied(f"حقول غير مسموحة: {', '.join(sorted(unknown))}")
    if actor.pk == user.pk:
        return _save_own(actor=actor, user=user, request=request, fields=fields)
    for section in sorted({policy.section_of(field) for field in fields}):
        if not policy.hr_can(actor, user, section):
            raise PermissionDenied("ليس لديك صلاحية تعديل هذا القسم من الملف.")
    with transaction.atomic():
        record = PersonalRecord.objects.select_for_update().filter(user=user).first()
        if record is not None:
            return _request_change(actor=actor, user=user, record=record, request=request, fields=fields)
        created = record is None
        if created:
            record = PersonalRecord(user=user)
        before = {field: _value(record, field) for field in RECORD_FIELDS}
        for field, value in fields.items():
            setattr(record, field, value)
        record.updated_by = actor
        record.full_clean(exclude=["user"])
        record.save()
        after = {field: _value(record, field) for field in RECORD_FIELDS}
        changed = {
            field: ({"changed": True} if field in HEALTH_FIELDS else {"old": before[field], "new": after[field]})
            for field in RECORD_FIELDS if before[field] != after[field]
        }
        record_event(AuditLog.Action.CREATE if created else AuditLog.Action.UPDATE, actor=actor, target=record,
                     request=request, changes={"event": "personal_record_saved", "user": user.pk, "changed": changed})
    return record_of(user)


# --- الموظف وملفه: «يعدّل مباشرة» يُحفظ فوراً، «بموافقة» يصير طلباً، وغيرهما مرفوض ---

def _save_own(*, actor, user, request, fields):
    from django.core.exceptions import ValidationError

    from . import policy

    if not is_eligible(user):
        raise NotEligible("الملف الشخصي الوظيفي للموظفين والتدريسيين فقط.")
    with transaction.atomic():
        record = PersonalRecord.objects.select_for_update().filter(user=user).first() or PersonalRecord(user=user)
        changed = {field: value for field, value in fields.items() if _value_of(value) != _value(record, field)}
        if not changed:
            raise ValidationError({"detail": "لا يوجد تغيير عن الملف الحالي."})
        direct, requested = {}, {}
        cache = policy.snapshot(user)
        for field, value in changed.items():
            mode = policy.field_mode(policy.section_of(field), field, cache)
            if mode == policy.Mode.DIRECT:
                direct[field] = value
            elif mode == policy.Mode.REQUEST:
                requested[field] = value
            else:
                raise PermissionDenied("هذا القسم لا يعدّله الموظف بنفسه حسب سياسة الملف.")
        created = record.pk is None
        if direct or created:
            before = {field: _value(record, field) for field in direct}
            for field, value in direct.items():
                setattr(record, field, value)
            record.updated_by = actor
            record.full_clean(exclude=["user"])
            record.save()
            record_event(AuditLog.Action.CREATE if created else AuditLog.Action.UPDATE, actor=actor, target=record,
                         request=request, changes={"event": "personal_record_self_saved", "user": user.pk, "changed": {
                             field: ({"changed": True} if field in HEALTH_FIELDS else {"old": before[field], "new": _value(record, field)})
                             for field in direct}})
        if requested:
            _request_change(actor=actor, user=user, record=record, request=request, fields=requested)
    return record_of(user)


# --- الملف القائم: التعديل يصير طلباً، ويُدمج مع طلب معلّق إن وُجد ---

def _request_change(*, actor, user, record, request, fields):
    from django.core.exceptions import ValidationError

    trial = PersonalRecord.objects.get(pk=record.pk)
    pending = RecordChangeRequest.objects.select_for_update().filter(user=user, status=RecordChangeRequest.Status.PENDING).first()
    if pending and pending.requested_by_id != actor.pk:
        raise ValidationError({"detail": "يوجد طلب تعديل معلّق على هذا الملف من شخص آخر؛ يُراجَع أولاً."})
    other = {key: value for key, value in (pending.changes if pending else {}).items() if "." in key}
    merged = {**(pending.changes if pending else {})}
    for field, value in fields.items():
        merged[field] = _value_of(value)
    _apply(trial, {key: value for key, value in merged.items() if "." not in key})
    trial.full_clean(exclude=["user"])
    merged = {field: _value(trial, field) for field in merged if "." not in field and _value(trial, field) != _value(record, field)}
    if not merged and not other:
        if pending:
            pending.delete()
        raise ValidationError({"detail": "لا يوجد تغيير عن الملف الحالي."})
    previous = {**{key: pending.previous.get(key) for key in other}, **{field: _value(record, field) for field in merged}}
    merged = {**other, **merged}
    if pending:
        pending.changes, pending.previous, pending.requested_by = merged, previous, actor
        pending.save(update_fields=["changes", "previous", "requested_by", "updated_at"])
    else:
        pending = RecordChangeRequest.objects.create(user=user, requested_by=actor, changes=merged, previous=previous)
    record_event(AuditLog.Action.UPDATE, actor=actor, target=record, request=request,
                 changes={"event": "record_change_requested", "user": user.pk, "request": pending.pk,
                          "fields": sorted(merged)})
    from . import notify

    notify.change_requested(pending, actor)
    return record_of(user)


def apply_profile_changes(user, changes, by):
    """مفاتيح profile.<حقل> و address.<حقل> في الطلب: تُطبَّق على الملف التفصيلي والعنوان بقيمها الخام (معرّفات للمراجع)."""
    from apps.profile.models import Profile, ProfileAddress

    groups = {"profile": {}, "address": {}, "contact": {}}
    for key, value in changes.items():
        if "." in key:
            prefix, field = key.split(".", 1)
            groups[prefix][field] = value
    if groups["contact"]:
        from apps.profile import contact

        contact.apply(user, groups["contact"], actor=by)
    if not groups["profile"] and not groups["address"]:
        return
    profile, _ = Profile.objects.select_for_update().get_or_create(user=user)
    if groups["profile"]:
        for field, value in groups["profile"].items():
            setattr(profile, Profile._meta.get_field(field).attname, value)
        profile.updated_by = by
        profile.full_clean(exclude=["user"])
        profile.save()
    if groups["address"]:
        place = ProfileAddress.objects.filter(profile=profile).first() or ProfileAddress(profile=profile)
        for field, value in groups["address"].items():
            setattr(place, ProfileAddress._meta.get_field(field).attname, value)
        place.full_clean(exclude=["profile"])
        place.save()


def request_profile_change(*, actor, user, changes, previous, request=None):
    """طلب تعديل للملف التفصيلي أو العنوان (مفاتيح profile.* و address.*)، يُدمج مع طلب الشخص نفسه المعلّق إن وُجد."""
    from django.core.exceptions import ValidationError

    with transaction.atomic():
        pending = RecordChangeRequest.objects.select_for_update().filter(user=user, status=RecordChangeRequest.Status.PENDING).first()
        if pending and pending.requested_by_id != actor.pk:
            raise ValidationError({"detail": "يوجد طلب تعديل معلّق على هذا الملف من شخص آخر؛ يُراجَع أولاً."})
        if pending:
            pending.changes = {**pending.changes, **changes}
            pending.previous = {**previous, **pending.previous}
            pending.save(update_fields=["changes", "previous", "updated_at"])
        else:
            pending = RecordChangeRequest.objects.create(user=user, requested_by=actor, changes=changes, previous=previous)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=pending, request=request,
                     changes={"event": "profile_change_requested", "user": user.pk, "request": pending.pk, "fields": sorted(changes)})
        from . import notify

        notify.change_requested(pending, actor)
    return pending


def _value_of(value):
    return value.pk if hasattr(value, "pk") else (value.isoformat() if hasattr(value, "isoformat") else value)


def review_change(*, actor, user, change_id, approve, reason="", request=None):
    from django.core.exceptions import ObjectDoesNotExist as Missing, ValidationError
    from django.utils import timezone

    if not can_approve(actor, user):
        raise PermissionDenied("الموافقة على تعديل الملفات تحتاج صلاحية الموافقة.")
    with transaction.atomic():
        change = RecordChangeRequest.objects.select_for_update().filter(
            pk=change_id, user=user, status=RecordChangeRequest.Status.PENDING).first()
        if change is None:
            raise Missing("لا يوجد طلب تعديل معلّق بهذا المعرّف.")
        if change.requested_by_id == actor.pk:
            raise PermissionDenied("لا يمكنك الموافقة على تعديل طلبته بنفسك.")
        if not approve and not reason.strip():
            raise ValidationError({"reason": "اذكر سبب الرفض."})
        if approve:
            own = {key: value for key, value in change.changes.items() if "." not in key}
            if own:
                record = PersonalRecord.objects.select_for_update().get(user=user)
                _apply(record, own)
                record.updated_by = change.requested_by
                record.full_clean(exclude=["user"])
                record.save()
            apply_profile_changes(user, change.changes, change.requested_by)
        change.status = RecordChangeRequest.Status.APPROVED if approve else RecordChangeRequest.Status.REJECTED
        change.reviewed_by, change.reviewed_at = actor, timezone.now()
        change.rejection_reason = "" if approve else reason.strip()[:500]
        change.save()
        record_event(AuditLog.Action.UPDATE, actor=actor, target=change, request=request,
                     changes={"event": "record_change_reviewed", "user": user.pk, "approved": approve,
                              "fields": sorted(change.changes),
                              "changed": {field: ({"changed": True} if field in HEALTH_FIELDS else
                                                  {"old": change.previous.get(field), "new": value})
                                          for field, value in change.changes.items()}})
        from . import notify

        notify.change_reviewed(change, actor)
    return change
