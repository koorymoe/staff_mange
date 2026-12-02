from django.core.exceptions import ObjectDoesNotExist, PermissionDenied
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.hr import policy
from apps.hr.services import is_eligible, request_profile_change, staff_member

from .models import ADDRESS_FIELDS, CONTACT_FIELDS, PROFILE_FIELDS, EmergencyContact, Profile, ProfileAddress


# --- من يرى ومن يعدّل: صاحب الملف حسب سياسة كل قسم، والموارد البشرية بصلاحية القسم أو الصلاحية العامة ---

SECTIONS = ("personal", "address", "contact", "emergency")


def person_for(actor, user_id):
    """(الشخص، ما يستطيعه الطالب في كل قسم: edit / request / view / hidden)."""
    if user_id is None:
        if not is_eligible(actor):
            raise ObjectDoesNotExist("الملف التفصيلي للموظفين والتدريسيين فقط.")
        cache = policy.snapshot(actor)
        modes = cache[0]
        sections = {key: {"direct": "edit", "request": "request"}.get(modes[key], modes[key]) for key in SECTIONS}
        # القسم قابل للتعديل إن كان فيه حقل واحد على الأقل مسموح؛ وتفاصيل كل حقل في fields.
        for key in ("personal", "address", "contact"):
            field_modes = {field: policy.field_mode(key, field, cache) for field in policy.SECTIONS[key][1]}
            if sections[key] in ("view", "hidden") and any(mode in ("direct", "request") for mode in field_modes.values()):
                sections[key] = "partial"
        return actor, sections
    user = staff_member(actor, user_id)
    return user, {key: "edit" if policy.hr_can(actor, user, key) else "view" for key in SECTIONS}


def _can_change(actor, user):
    policy.require_edit(actor, user, "emergency")


def profile_of(user):
    return (Profile.objects.select_related("nationality", "address__country", "address__administrative_division",
                                           "address__locality", "updated_by")
            .prefetch_related("emergency_contacts").filter(user=user).first())


def _plain(value):
    return value.pk if hasattr(value, "pk") else value


def _snap(item, fields):
    return {field: _plain(getattr(item, field)) for field in fields} if item is not None else {}


# --- حفظ الملف والعنوان معاً؛ العنوان يُسجَّل في التدقيق كـ«تغيّر» بلا قيمه ---

def _changed(item, values, fields):
    return {field: value for field, value in (values or {}).items()
            if field in fields and _plain(value) != (_plain(getattr(item, field)) if item is not None else None)}


def save_profile(*, actor, user, profile=None, address=None, request=None):
    current = profile_of(user)
    place = getattr(current, "address", None) if current is not None else None
    wanted = {"personal": _changed(current, profile, PROFILE_FIELDS), "address": _changed(place, address, ADDRESS_FIELDS)}
    requested = {}
    cache = policy.snapshot(user)
    for section, values in wanted.items():
        if not values:
            continue
        if actor.pk != user.pk:
            if not policy.hr_can(actor, user, section):
                raise PermissionDenied("ليس لديك صلاحية تعديل هذا القسم من الملف.")
            continue
        for field, value in values.items():
            mode = policy.field_mode(section, field, cache)
            if mode == policy.Mode.REQUEST:
                requested.setdefault(section, {})[field] = value
            elif mode != policy.Mode.DIRECT:
                raise PermissionDenied("هذا الحقل لا يعدّله الموظف بنفسه حسب سياسة الملف.")
    if requested:
        _request(actor, user, current, place, requested, request)
        profile = {key: value for key, value in (profile or {}).items() if key not in requested.get("personal", {})}
        if address is not None:
            address = {key: value for key, value in address.items() if key not in requested.get("address", {})}
        if not _changed(current, profile, PROFILE_FIELDS) and not (address and _changed(place, address, ADDRESS_FIELDS)):
            return profile_of(user)
    with transaction.atomic():
        item, created = Profile.objects.select_for_update().get_or_create(user=user)
        before = _snap(item, PROFILE_FIELDS)
        for field, value in (profile or {}).items():
            if field in PROFILE_FIELDS:
                setattr(item, field, value)
        item.updated_by = actor
        item.full_clean(exclude=["user"])
        item.save()
        changed = {field: {"old": before.get(field), "new": value}
                   for field, value in _snap(item, PROFILE_FIELDS).items() if before.get(field) != value}
        if address is not None:
            place = ProfileAddress.objects.filter(profile=item).first() or ProfileAddress(profile=item)
            old = _snap(place, ADDRESS_FIELDS)
            for field, value in address.items():
                if field in ADDRESS_FIELDS:
                    setattr(place, field, value)
            place.full_clean(exclude=["profile"])
            place.save()
            if old != _snap(place, ADDRESS_FIELDS):
                changed["address"] = {"changed": True}
        record_event(AuditLog.Action.CREATE if created else AuditLog.Action.UPDATE, actor=actor, target=item,
                     request=request, changes={"event": "profile_saved", "user": user.pk, "self": actor.pk == user.pk, "changed": changed})
    return profile_of(user)


def save_contact_info(*, actor, user, values, request=None):
    """البريد ورقم الهاتف بسياسة الملف: الموارد البشرية بـ hr.change_contact، والموظف بخيار كل حقل (مباشرة أو بموافقة)."""
    from . import contact

    before = contact.current(user)
    wanted = {field: value for field, value in values.items() if field in contact.FIELDS and (value or "") != before[field]}
    if not wanted:
        return
    if actor.pk != user.pk:
        if not policy.hr_can(actor, user, "contact"):
            raise PermissionDenied("ليس لديك صلاحية تعديل معلومات التواصل لهذا الملف.")
        contact.apply(user, wanted, actor=actor, request=request)
        return
    cache = policy.snapshot(user)
    direct, requested = {}, {}
    for field, value in wanted.items():
        mode = policy.field_mode("contact", field, cache)
        if mode == policy.Mode.DIRECT:
            direct[field] = value
        elif mode == policy.Mode.REQUEST:
            requested[field] = value
        else:
            raise PermissionDenied("هذا الحقل لا يعدّله الموظف بنفسه حسب سياسة الملف.")
    if requested:
        contact.validate(user, requested)
        request_profile_change(actor=actor, user=user, changes={f"contact.{key}": value for key, value in requested.items()},
                               previous={f"contact.{key}": before[key] or None for key in requested}, request=request)
    if direct:
        contact.apply(user, direct, actor=actor, request=request)


def _request(actor, user, current, place, requested, request):
    """يتحقق من القيم على نسخة تجريبية ثم يسجّلها طلباً بانتظار الموارد البشرية."""
    from .models import Profile, ProfileAddress

    trial = Profile(user=user, **{field: getattr(current, field) for field in PROFILE_FIELDS} if current else {})
    for field, value in requested.get("personal", {}).items():
        setattr(trial, field, value)
    trial.full_clean(exclude=["user"])
    if "address" in requested:
        spot = ProfileAddress(**{field: getattr(place, field) for field in ADDRESS_FIELDS} if place else {})
        for field, value in requested["address"].items():
            setattr(spot, field, value)
        spot.full_clean(exclude=["profile"])
    prefix = {"personal": "profile", "address": "address"}
    changes, previous = {}, {}
    for section, values in requested.items():
        source = current if section == "personal" else place
        for field, value in values.items():
            changes[f"{prefix[section]}.{field}"] = _plain(value)
            previous[f"{prefix[section]}.{field}"] = _plain(getattr(source, field)) if source is not None else None
    request_profile_change(actor=actor, user=user, changes=changes, previous=previous, request=request)


def save_contact(*, actor, user, contact_id=None, request=None, **fields):
    _can_change(actor, user)
    with transaction.atomic():
        profile, _ = Profile.objects.get_or_create(user=user)
        if contact_id is None:
            contact = EmergencyContact(profile=profile)
        else:
            contact = EmergencyContact.objects.select_for_update().filter(profile=profile, pk=contact_id).first()
            if contact is None:
                raise ObjectDoesNotExist("جهة الاتصال غير موجودة لهذا الموظف.")
        for field, value in fields.items():
            if field in CONTACT_FIELDS:
                setattr(contact, field, value)
        if contact.is_primary and contact.is_active:
            profile.emergency_contacts.exclude(pk=contact.pk).filter(is_primary=True).update(is_primary=False)
        contact.full_clean(exclude=["profile"])
        contact.save()
        record_event(AuditLog.Action.UPDATE if contact_id else AuditLog.Action.CREATE, actor=actor, target=contact,
                     request=request, changes={"event": "emergency_contact_saved", "user": user.pk,
                                               "active": contact.is_active, "primary": contact.is_primary})
    return contact
