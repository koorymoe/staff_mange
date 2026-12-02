from django.core.exceptions import ObjectDoesNotExist, PermissionDenied, ValidationError
from django.db import transaction
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from . import files
from .models import PersonalDocument, PersonalDocumentVersion, Qualification
from . import policy

QUALIFICATION_FIELDS = (
    "degree", "status", "general_specialization", "specific_specialization", "institution", "university", "college",
    "department", "country", "study_type", "graduation_year", "gpa", "gpa_scale", "grade", "academic_rank", "thesis_title",
    "award_date", "certificate_number", "start_date", "expected_end_date", "current_stage", "notes",
)
DOCUMENT_FIELDS = ("kind", "title", "number", "issuer", "issuing_institution", "issue_date", "expiry_date", "qualification", "notes")


def _can_change(actor, user, section):
    """الموظف على ملفه حسب سياسة القسم، والموارد البشرية بصلاحية القسم (أو العامة) بنطاقها."""
    policy.require_edit(actor, user, section)


def _plain(value):
    if hasattr(value, "pk"):
        return value.pk
    if hasattr(value, "isoformat"):
        return value.isoformat()
    return str(value) if value is not None and not isinstance(value, (str, int, bool)) else value


def _snapshot(item, fields):
    return {field: _plain(getattr(item, field)) for field in fields}


def _diff(before, after):
    return {field: {"old": before.get(field), "new": after[field]} for field in after if before.get(field) != after[field]}


def qualifications_of(user):
    return Qualification.objects.filter(user=user).select_related("institution", "updated_by__profile").prefetch_related("documents")


def documents_of(user):
    return PersonalDocument.objects.filter(user=user).select_related("qualification", "issuing_institution__parent", "updated_by__profile")


def _owned(model, user, item_id):
    rows = model.objects.all() if hasattr(model, "objects") else model
    item = rows.filter(user=user, pk=item_id).first()
    if item is None:
        raise ObjectDoesNotExist("غير موجود لهذا الموظف.")
    return item


# --- الشهادات ---

def save_qualification(*, actor, user, item_id=None, request=None, **fields):
    _can_change(actor, user, "qualifications")
    with transaction.atomic():
        item = Qualification(user=user) if item_id is None else _owned(Qualification.objects.select_for_update(), user, item_id)
        before = _snapshot(item, QUALIFICATION_FIELDS) if item_id else {}
        for field, value in fields.items():
            setattr(item, field, value)
        item.updated_by = actor
        item.full_clean(exclude=["user"])
        item.save()
        record_event(AuditLog.Action.UPDATE if item_id else AuditLog.Action.CREATE, actor=actor, target=item, request=request,
                     changes={"event": "qualification_saved", "user": user.pk,
                              "changed": _diff(before, _snapshot(item, QUALIFICATION_FIELDS))})
    return item


def delete_qualification(*, actor, user, item_id, request=None):
    _can_change(actor, user, "qualifications")
    with transaction.atomic():
        item = _owned(Qualification, user, item_id)
        record_event(AuditLog.Action.DELETE, actor=actor, target=item, request=request,
                     changes={"event": "qualification_deleted", "user": user.pk, "was": _snapshot(item, QUALIFICATION_FIELDS)})
        item.delete()


# --- الوثائق مع ملفاتها ---

def save_document(*, actor, user, item_id=None, upload=None, remove_file=False, request=None, **fields):
    written = []
    try:
        return _save_document(actor=actor, user=user, item_id=item_id, upload=upload, remove_file=remove_file,
                              request=request, written=written, **fields)
    except BaseException:
        # فشلت العملية بعد كتابة الملف الجديد: تراجعت القاعدة، فيُحذف الملف الجديد ما لم يعد مستعملاً في أي سجل.
        for name in written:
            if not (PersonalDocument.all_objects.filter(file=name).exists() or PersonalDocumentVersion.objects.filter(file=name).exists()):
                PersonalDocument._meta.get_field("file").storage.delete(name)
        raise


def _save_document(*, actor, user, item_id=None, upload=None, remove_file=False, request=None, written, **fields):
    _can_change(actor, user, "documents")
    content_type = files.inspect(upload) if upload is not None else None
    old_file = None
    with transaction.atomic():
        item = PersonalDocument(user=user) if item_id is None else _owned(PersonalDocument.objects.select_for_update(), user, item_id)
        before = {**_snapshot(item, DOCUMENT_FIELDS), "file": item.original_name} if item_id else {}
        for field, value in fields.items():
            setattr(item, field, value)
        if upload is not None or remove_file:
            old_file = item.file.name or None
            if old_file:
                # الملف القديم يبقى نسخةً سابقة بدل حذفه. من رفعه ومتى: من حدث رفعه في سجل التدقيق؛ وإن لم يوجد يبقى فارغاً.
                uploaded = file_upload_event(item)
                PersonalDocumentVersion.objects.create(
                    document=item, file=old_file, original_name=item.original_name, content_type=item.content_type, size=item.size,
                    uploaded_at=uploaded[1] if uploaded else None, uploaded_by=uploaded[0] if uploaded else None,
                    verification_status=item.verification_status, replaced_by=actor)
                old_file = None
            item.file, item.original_name, item.content_type, item.size = None, "", "", 0
        if item_id and (upload is not None or remove_file or any(before.get(f) != _plain(getattr(item, f)) for f in DOCUMENT_FIELDS)):
            _reset_review(item)
        if upload is not None:
            item.file = upload
            item.original_name, item.content_type, item.size = upload.name[:255], content_type, upload.size
        item.updated_by = actor
        item.full_clean(exclude=["user", "file"])
        item.save()
        if upload is not None and item.file:
            written.append(item.file.name)
        record_event(AuditLog.Action.UPDATE if item_id else AuditLog.Action.CREATE, actor=actor, target=item, request=request,
                     changes={"event": "document_saved", "user": user.pk,
                              "changed": _diff(before, {**_snapshot(item, DOCUMENT_FIELDS), "file": item.original_name})})
        if old_file:
            name, storage = old_file, item.file.storage
            transaction.on_commit(lambda: storage.delete(name))
    return item


def _reset_review(item):
    item.verification_status = PersonalDocument.Verification.PENDING
    item.verified_by, item.verified_at, item.rejection_reason = None, None, ""


# --- التوثيق: الموارد البشرية تدقّق، ولا يدقّق أحد وثيقته؛ أي تعديل يعيدها للمراجعة ---

def file_upload_event(item, before=None):
    """حدث رفع الملف الحالي للوثيقة (أو ما كان حالياً قبل لحظة before) من سجل التدقيق: (المنفّذ، الوقت) أو None.
    المصدر هو حدث document_saved الذي غيّر «file» إلى قيمة غير فارغة — وحده يدل على من رفع الملف، لا updated_by."""
    from django.contrib.contenttypes.models import ContentType

    rows = AuditLog.objects.filter(target_content_type=ContentType.objects.get_for_model(PersonalDocument),
                                   target_object_id=item.pk, changes__event="document_saved").order_by("-created_at", "-pk")
    if before is not None:
        rows = rows.filter(created_at__lte=before)
    for row in rows.select_related("actor").only("actor", "created_at", "changes"):
        new = ((row.changes or {}).get("changed") or {}).get("file", {})
        if isinstance(new, dict) and new.get("new"):
            return row.actor, row.created_at
    return None


def review_document(*, actor, user, item_id, decision, reason="", request=None):
    if actor.pk == user.pk:
        raise PermissionDenied("لا يمكنك توثيق وثائقك بنفسك.")
    _can_change(actor, user, "documents")
    current = _owned(PersonalDocument, user, item_id)
    uploaded = file_upload_event(current) if current.file else None
    if current.file and uploaded is None:
        raise PermissionDenied("تعذّر تحديد رافع الملف من سجل التدقيق؛ لا يُوثَّق دون معرفة الرافع.")
    if uploaded is not None and uploaded[0] is not None and uploaded[0].pk == actor.pk:
        raise PermissionDenied("رافع الملف لا يوثّقه؛ يراجعه شخص آخر مخوّل.")
    decision = decision.upper()
    if decision not in (PersonalDocument.Verification.VERIFIED, PersonalDocument.Verification.REJECTED):
        raise ValidationError({"decision": "اختر توثيق أو رفض."})
    reason = (reason or "").strip()
    if decision == PersonalDocument.Verification.REJECTED and not reason:
        raise ValidationError({"reason": "اذكر سبب الرفض."})
    with transaction.atomic():
        item = _owned(PersonalDocument.objects.select_for_update(), user, item_id)
        if decision == PersonalDocument.Verification.VERIFIED and not item.file:
            raise ValidationError({"decision": "لا تُوثَّق وثيقة بلا ملف مرفوع."})
        previous = item.verification_status
        item.verification_status = decision
        item.verified_by, item.verified_at = actor, timezone.now()
        item.rejection_reason = reason if decision == PersonalDocument.Verification.REJECTED else ""
        item.save(update_fields=["verification_status", "verified_by", "verified_at", "rejection_reason", "updated_at"])
        record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                     changes={"event": "document_reviewed", "user": user.pk, "old": previous, "new": decision,
                              "reason": item.rejection_reason})
        from . import notify

        notify.document_reviewed(item, actor)
    return item


FINAL_DELETE_MESSAGE = ("الحذف النهائي للوثائق الشخصية موقوف بقرار إداري؛ الوثيقة تبقى بنسخها وسجلها. "
                        "الأرشفة بدل الحذف تنتظر اعتماد تغيير قاعدة البيانات.")


def delete_document(*, actor, user, item_id, request=None):
    """موقوف: لا حذف نهائي للوثيقة ولا لنسخها أو ملفاتها. البديل: archive_document."""
    raise PermissionDenied(FINAL_DELETE_MESSAGE)


def archive_document(*, actor, user, item_id, reason="", request=None):
    """أرشفة بدل الحذف: تبقى الوثيقة وملفها ونسخها، وتخرج من الملف والاكتمال. الموظف يؤرشف غير الموثّقة فقط."""
    policy.require_edit(actor, user, "documents")
    reason = (reason or "").strip()
    with transaction.atomic():
        item = _owned(PersonalDocument.objects.select_for_update(), user, item_id)
        if actor.pk == user.pk and item.verification_status == PersonalDocument.Verification.VERIFIED:
            raise PermissionDenied("الوثيقة الموثّقة لا يؤرشفها صاحبها؛ راجع الموارد البشرية.")
        if actor.pk != user.pk and not reason:
            raise ValidationError({"reason": "اكتب سبب الأرشفة."})
        item.archived_at, item.archived_by, item.archive_reason = timezone.now(), actor, reason[:500]
        item.save(update_fields=["archived_at", "archived_by", "archive_reason", "updated_at"])
        record_event(AuditLog.Action.SOFT_DELETE, actor=actor, target=item, request=request,
                     changes={"event": "document_archived", "user": user.pk, "kind": item.kind, "reason": item.archive_reason})
    return item


def archived_documents(*, actor, user):
    """قائمة المؤرشفة: للموارد البشرية (من يعدّل وثائق هذا الموظف) فقط."""
    if not policy.hr_can(actor, user, "documents"):
        raise PermissionDenied("عرض الوثائق المؤرشفة للموارد البشرية فقط.")
    return (PersonalDocument.all_objects.filter(user=user, archived_at__isnull=False)
            .select_related("archived_by__profile").order_by("-archived_at"))


def restore_document(*, actor, user, item_id, request=None):
    if not policy.hr_can(actor, user, "documents"):
        raise PermissionDenied("استرجاع الوثائق المؤرشفة للموارد البشرية فقط.")
    with transaction.atomic():
        item = _owned(PersonalDocument.all_objects.select_for_update().filter(archived_at__isnull=False), user, item_id)
        item.archived_at, item.archived_by, item.archive_reason = None, None, ""
        item.save(update_fields=["archived_at", "archived_by", "archive_reason", "updated_at"])
        record_event(AuditLog.Action.RESTORE, actor=actor, target=item, request=request,
                     changes={"event": "document_restored", "user": user.pk, "kind": item.kind})
    return item


def open_document(*, actor, user, item_id, version=None, request=None):
    policy.require_view(actor, user, "documents")
    item = _owned(PersonalDocument, user, item_id)
    if version is not None:
        old = PersonalDocumentVersion.objects.filter(document=item, pk=version).first()
        if old is None:
            raise ObjectDoesNotExist("لا توجد نسخة بهذا المعرّف.")
        record_event(AuditLog.Action.READ, actor=actor, target=item, request=request,
                     changes={"event": "document_version_downloaded", "user": user.pk, "version": old.pk})
        return old.file.open("rb"), old
    if not item.file:
        raise ObjectDoesNotExist("لا يوجد ملف مرفوع لهذه الوثيقة.")
    record_event(AuditLog.Action.READ, actor=actor, target=item, request=request, changes={"event": "document_downloaded", "user": user.pk})
    return item.file.open("rb"), item



# --- السجل الزمني لملف الموظف: من سجل التدقيق نفسه — الوثائق، الشهادات، البيانات الشخصية، طلبات التعديل ومراجعتها ---

EVENTS = {
    "document_saved": "documents", "document_reviewed": "documents", "document_deleted": "documents",
    "qualification_saved": "education", "qualification_deleted": "education",
    "academic_saved": "education", "academic_deleted": "education",
    "personal_record_saved": "record", "personal_record_self_saved": "record",
    "record_change_requested": "request", "profile_change_requested": "request", "record_change_reviewed": "request",
    "profile_saved": "profile", "emergency_contact_saved": "profile",
}


def _field_filter(viewer, user):
    """أي أسماء حقول يراها الناظر: صاحب الملف ما لم يكن الحقل مخفياً عنه؛ الموارد البشرية حسب صلاحية قسم الحقل."""
    from . import access, codes

    if viewer is None:
        return lambda field: True
    if viewer.pk == user.pk:
        cache = policy.snapshot(user)

        def own(field):
            section = policy.section_of(field)
            return section is None or policy.field_mode(section, field, cache) != policy.Mode.HIDDEN
        return own
    whole = access.may_any(viewer, user, codes.VIEW_RECORD, codes.CHANGE_RECORD)

    def staff(field):
        section = policy.section_of(field)
        return whole or (section is not None and access.may(viewer, policy.section_code(section), user))
    return staff


def document_history(user, limit=150, area=None, viewer=None):
    from django.contrib.contenttypes.models import ContentType

    kinds = dict(PersonalDocument.Kind.choices)
    names = {row.pk: (row.title or kinds.get(row.kind, row.kind)) for row in PersonalDocument.objects.filter(user=user)}
    doc_type = ContentType.objects.get_for_model(PersonalDocument)
    events = [name for name, group in EVENTS.items() if area is None or group == area]
    rows = (AuditLog.objects.filter(changes__user=user.pk, changes__event__in=events)
            .select_related("actor__profile").order_by("-created_at")[:limit])
    shown = _field_filter(viewer, user)
    out = []
    for row in rows:
        change = row.changes or {}
        event = change.get("event")
        changed = change.get("changed") or {}
        title = ""
        if event == "document_reviewed":
            kind = "verified" if change.get("new") == PersonalDocument.Verification.VERIFIED else "rejected"
        elif event in ("document_deleted", "qualification_deleted"):
            kind = "deleted"
        elif event == "record_change_reviewed":
            kind = "approved" if change.get("approved") else "rejected"
            title = "طلب تعديل الملف"
        elif event in ("record_change_requested", "profile_change_requested"):
            kind, title = "requested", "طلب تعديل الملف"
        elif row.action == AuditLog.Action.CREATE:
            kind = "added"
        else:
            kind = "replaced" if "file" in changed else "updated"
        if not title:
            if row.target_content_type_id == doc_type.pk:
                was = change.get("was") or {}
                title = names.get(row.target_object_id) or kinds.get(was.get("kind"), was.get("title") or "وثيقة")
            else:
                title = {"education": "شهادة دراسية", "record": "البيانات الشخصية", "profile": "الملف التفصيلي"}.get(EVENTS[event], "")
                if event == "emergency_contact_saved":
                    title = "جهة اتصال للطوارئ"
        actor = row.actor
        out.append({"id": row.pk, "at": row.created_at, "kind": kind, "area": EVENTS[event], "title": title,
                    "document": row.target_object_id if row.target_content_type_id == doc_type.pk else None,
                    "reason": change.get("reason") or "", "self": bool(actor and actor.pk == user.pk),
                    "fields": sorted(key for key in (changed if isinstance(changed, dict) else {}) if key != "file" and shown(key))[:8],
                    "actor": {"id": actor.pk, "name": actor.profile.name if hasattr(actor, "profile") else actor.get_username()} if actor else None})
    return out
