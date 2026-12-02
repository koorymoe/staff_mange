"""طلبات تعديل ملفي: يرى الموظف كل طلب على ملفه وحالته (جاري المصادقة / معتمد / مرفوض وسببه)،
والقيمة القديمة مقابل الجديدة بكلام مفهوم. ما أخفته سياسة الملف عنه لا يُرسل له.
"""

from . import policy
from .models import PersonalRecord, RecordChangeRequest

LIMIT = 50


def _shown(field, value):
    """القيمة كما يقرؤها الإنسان: اسم الخيار، واسم المرجع (دولة، محافظة...)، ونعم/لا."""
    if value in (None, ""):
        return ""
    if getattr(field, "choices", None):
        return str(dict(field.flatchoices).get(value, value))
    if field.is_relation:
        row = field.related_model.objects.filter(pk=value).first()
        return str(row) if row is not None else str(value)
    if isinstance(value, bool):
        return "نعم" if value else "لا"
    return str(value)


def _field(key):
    """(القسم في سياسة الملف، الاسم المعروض، دالة عرض القيمة) لمفتاح طلب مثل first_name_ar أو profile.gender."""
    from apps.profile import contact
    from apps.profile.models import Profile, ProfileAddress

    if "." not in key:
        model_field = PersonalRecord._meta.get_field(key)
        return policy.section_of(key, "record"), str(model_field.verbose_name), lambda value: _shown(model_field, value)
    prefix, name = key.split(".", 1)
    if prefix == "contact":
        return "contact", contact.LABELS.get(name, name), lambda value: value or ""
    model = {"profile": Profile, "address": ProfileAddress}[prefix]
    section = {"profile": "personal", "address": "address"}[prefix]
    model_field = model._meta.get_field(name)
    return section, str(model_field.verbose_name), lambda value: _shown(model_field, value)


def _name(user):
    if user is None:
        return None
    profile = getattr(user, "profile", None)
    return (profile.name if profile is not None else "") or user.get_username()


def rows_for(user):
    cache = policy.snapshot(user)
    changes = (RecordChangeRequest.objects.filter(user=user)
               .select_related("requested_by__profile", "reviewed_by__profile").order_by("-created_at", "-pk")[:LIMIT])
    results = []
    for change in changes:
        fields = []
        for key, new in change.changes.items():
            try:
                section, label, show = _field(key)
            except Exception:  # مفتاح قديم لم يعد له حقل: لا يُكسر العرض بسببه
                continue
            name = key.split(".", 1)[-1]
            if section and policy.field_mode(section, name, cache) == policy.Mode.HIDDEN:
                continue
            fields.append({"key": key, "label": label, "old": show(change.previous.get(key)), "new": show(new)})
        results.append({
            "id": change.pk, "status": change.status, "status_label": change.get_status_display(),
            "created_at": change.created_at, "reviewed_at": change.reviewed_at,
            "reviewed_by": _name(change.reviewed_by), "rejection_reason": change.rejection_reason,
            "self_request": change.requested_by_id == user.pk, "requested_by": _name(change.requested_by),
            "fields": fields,
        })
    counts = {key: RecordChangeRequest.objects.filter(user=user, status=key).count() for key in RecordChangeRequest.Status.values}
    return {"counts": counts, "results": results}
