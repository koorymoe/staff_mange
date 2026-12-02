"""خدمات كتب الشكر والتقدير. كل كتابة هنا: الصلاحية، التحقق، فحص التكرار تحت قفل، والتدقيق.

دورة الحياة (state): DRAFT ← (تقديم) IN_REVIEW ← (نهاية المسار) APPROVED / REJECTED، أو DRAFT إن سُحب أو أُلغي
المسار. الإلغاء CANCELLED بسبب، ولا حذف أبداً. التصحيح: كتاب بديل (supersedes) يلغي الأصل حين يُعتمد.
"""

import hashlib

from django.contrib.auth import get_user_model
from django.core.exceptions import ObjectDoesNotExist, PermissionDenied, ValidationError
from django.db import IntegrityError, transaction
from django.db.models import Q
from django.utils import timezone

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.hr import files
from apps.hr.services import is_eligible
from apps.organisation.models import UnitMembership
from apps.authorization import engine
from apps.workflow.codes import ACT, START
from apps.workflow.models import (
    DefinitionStatus,
    InstanceStatus,
    StepType,
    TaskStatus,
    TransitionAction,
    WorkflowDefinition,
    WorkflowInstance,
    WorkflowTask,
)
from apps.workflow.services.runtime import start_workflow, take_action

from . import access, duplicates, serials
from .codes import ACKNOWLEDGE, CANCEL, REGISTER, WORKFLOW_CODE
from .models import Commendation, CommendationKind, CommendationRecipient
from .normalize import issuer_key, reference_key
from .workflow_subject import COMMENDATION

FIELDS = ("kind_id", "title", "reason", "issuer_unit_id", "issuer_party_id", "reference_number", "letter_date",
          "received_on", "registering_unit_id", "archive_reference")
DUPLICATE = "duplicate"
POSSIBLE = "possible_duplicate"


class DuplicateFound(Exception):
    """تكرار مؤكد (kind=duplicate: يُمنع دائماً) أو تشابه محتمل (possible_duplicate: يتطلب إقراراً)."""

    def __init__(self, kind, rows):
        super().__init__(kind)
        self.kind, self.rows = kind, rows


def _profile(actor):
    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    if profile is None:
        raise PermissionDenied("هذا الحساب بلا ملف شخصي.")
    return profile


def _snapshot(item):
    data = {name: getattr(item, name) for name in FIELDS}
    data = {name: str(value) if value is not None and name in ("letter_date", "received_on") else value for name, value in data.items()}
    data["recipients"] = sorted(item.recipients.values_list("user_id", flat=True)) if item.pk else []
    data["file"] = item.original_name
    return data


def _recipients(user_ids):
    ids = sorted({int(pk) for pk in user_ids or []})
    if not ids:
        raise ValidationError({"recipients": "اختر مستفيداً واحداً على الأقل."})
    users = list(get_user_model().objects.filter(pk__in=ids, is_active=True))
    if len(users) != len(ids) or not all(is_eligible(user) for user in users):
        raise ValidationError({"recipients": "بعض المستفيدين ليسوا موظفين فعّالين."})
    return users


def _unit_on(user, day):
    """وحدة الموظف الأساسية يوم الكتاب (لقطة)، أو أي انتماء فعّال يومها إن لم يكن له أساسي."""
    rows = UnitMembership.objects.filter(
        Q(end_date__isnull=True) | Q(end_date__gte=day), profile__user_id=user.pk, is_active=True, start_date__lte=day,
    ).order_by("-membership_type__is_primary", "pk")
    first = rows.first()
    return first.organisation_unit_id if first else None


def _apply_values(item, values):
    for name in FIELDS:
        key = name[:-3] if name.endswith("_id") else name
        if key in values:
            setattr(item, name, values[key].pk if hasattr(values[key], "pk") else values[key])
    item.title = (item.title or "").strip()
    item.reason = (item.reason or "").strip()
    item.reference_number = (item.reference_number or "").strip()
    item.archive_reference = (item.archive_reference or "").strip()
    item.issuer_key = issuer_key(unit_id=item.issuer_unit_id, party_id=item.issuer_party_id)
    item.reference_key = reference_key(item.reference_number)
    if item.kind_id and not CommendationKind.objects.filter(pk=item.kind_id, is_active=True).exists() and not item.pk:
        raise ValidationError({"kind": "هذا النوع غير فعّال."})


def _attach(item, upload):
    content_type = files.inspect(upload)
    digest = hashlib.sha256()
    for chunk in upload.chunks():
        digest.update(chunk)
    upload.seek(0)
    item.sha256 = digest.hexdigest()
    item.original_name, item.content_type, item.size = (upload.name or "")[:255], content_type, upload.size
    return upload


def check(*, actor, values, user_ids, upload=None, exclude_id=None):
    """فحص قبل الحفظ (للواجهة). لا يكتب شيئاً."""
    access.require_somewhere(actor, REGISTER)
    probe = Commendation()
    _apply_values(probe, values)
    sha = ""
    if upload is not None:
        files.inspect(upload)
        digest = hashlib.sha256()
        for chunk in upload.chunks():
            digest.update(chunk)
        upload.seek(0)
        sha = digest.hexdigest()
    return _find(probe, user_ids, sha, exclude_id)


def _find(item, user_ids, sha, exclude_id=None):
    excluded = [exclude_id, item.supersedes_id]
    return duplicates.find(issuer_key=item.issuer_key, reference_key=item.reference_key, letter_date=item.letter_date,
                           kind_id=item.kind_id, user_ids=list(user_ids), sha256=sha, exclude_ids=excluded, title=item.title)


def _guard_duplicates(actor, item, user_ids, acknowledge, note, request):
    """تحت القفل: المؤكد يُرفض دائماً؛ المحتمل يتطلب إقراراً بسبب وصلاحية الإقرار."""
    duplicates.lock(item.issuer_key, item.reference_key, item.sha256)
    found = _find(item, user_ids, item.sha256, item.pk)
    if found["confirmed"]:
        raise DuplicateFound(DUPLICATE, found["confirmed"])
    if found["possible"]:
        if not acknowledge:
            raise DuplicateFound(POSSIBLE, found["possible"])
        if not (note or "").strip():
            raise ValidationError({"duplicate_note": "اكتب سبب الاستمرار رغم التشابه."})
        access.require_code(actor, ACKNOWLEDGE, item if item.pk else None, request=request)
        item.duplicate_acknowledged, item.duplicate_note = True, note.strip()[:500]
        return found["possible"]
    return []


def _set_recipients(item, users):
    current = {row.user_id: row for row in item.recipients.all()}
    wanted = {user.pk for user in users}
    for user_id, row in current.items():
        if user_id not in wanted:
            row.delete()
    for user in users:
        if user.pk not in current:
            CommendationRecipient.objects.create(commendation=item, user=user, unit_at_issue_id=_unit_on(user, item.letter_date))


def _save(item, upload):
    try:
        with transaction.atomic():
            if upload is not None:
                item.file.save(f"x{upload.name[-10:]}", upload, save=False)
            item.full_clean(exclude=["file"])
            item.save()
    except IntegrityError:
        # القيد الفريد في القاعدة حَكَم أخير (لو مرّ تزامن غير متوقع).
        raise DuplicateFound(DUPLICATE, []) from None


def create(*, actor, values, user_ids, upload=None, acknowledge=False, note="", request=None, supersedes=None):
    access.require_somewhere(actor, REGISTER, request=request)
    profile = _profile(actor)
    users = _recipients(user_ids)
    item = Commendation(registrar=profile, supersedes=supersedes)
    _apply_values(item, values)
    if item.registering_unit_id is None:
        raise ValidationError({"registering_unit": "اختر الوحدة المسجِّلة."})
    # قرار النطاق قبل فتح المعاملة، فيبقى سجل الرفض ولا يتراجع معها.
    access.may_register(actor, item.registering_unit, users, request=request)
    with transaction.atomic():
        if upload is not None:
            _attach(item, upload)
        elif supersedes is not None:
            item.file, item.original_name, item.content_type = supersedes.file.name, supersedes.original_name, supersedes.content_type
            item.size, item.sha256 = supersedes.size, supersedes.sha256
        acknowledged = _guard_duplicates(actor, item, [user.pk for user in users], acknowledge, note, request)
        _save(item, upload)
        _set_recipients(item, users)
        record_event(AuditLog.Action.CREATE, actor=actor, target=item, request=request,
                     changes={**_snapshot(item), "supersedes": item.supersedes_id,
                              "duplicate_acknowledged": [row["id"] for row in acknowledged] if acknowledged else None,
                              "duplicate_note": item.duplicate_note or None})
    return item


def _open_start_task(item, profile):
    run = run_of(item)
    if run is None or run.status != InstanceStatus.ACTIVE:
        return None
    return run.tasks.filter(status=TaskStatus.OPEN, step__step_type=StepType.START, assignee=profile).first()


def editable(item, actor):
    """مسودة، أو أُعيدت إلى مسجّلها للتصحيح. المعتمد والمرفوض والملغى لا يُعدَّل أبداً."""
    if item.state == Commendation.State.DRAFT:
        return True
    if item.state == Commendation.State.IN_REVIEW:
        profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
        return profile is not None and _open_start_task(item, profile) is not None
    return False


def update(*, actor, commendation, values, user_ids=None, upload=None, acknowledge=False, note="", request=None):
    access.require_code(actor, REGISTER, commendation, request=request)
    probe = Commendation.objects.get(pk=commendation.pk)
    _apply_values(probe, values)
    users = _recipients(user_ids) if user_ids is not None else [row.user for row in probe.recipients.select_related("user")]
    access.may_register(actor, probe.registering_unit, users, request=request)
    with transaction.atomic():
        item = Commendation.objects.select_for_update().get(pk=commendation.pk)
        if not editable(item, actor):
            raise ValidationError("لا يُعدَّل هذا الكتاب في حالته الحالية؛ صحّحه بكتاب بديل.", code="not_editable")
        before = _snapshot(item)
        _apply_values(item, values)
        if upload is not None:
            _attach(item, upload)
        item.duplicate_acknowledged, item.duplicate_note = False, ""
        acknowledged = _guard_duplicates(actor, item, [user.pk for user in users], acknowledge, note, request)
        _save(item, upload)
        _set_recipients(item, users)
        after = _snapshot(item)
        changes = {name: {"old": before[name], "new": after[name]} for name in after if before[name] != after[name]}
        if acknowledged:
            changes["duplicate_acknowledged"] = {"with": [row["id"] for row in acknowledged], "note": item.duplicate_note}
        if changes:
            record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request, changes=changes)
    return item


def run_of(item):
    return WorkflowInstance.objects.filter(subject_type=COMMENDATION.key, subject_id=item.pk).order_by("-started_at", "-pk").first()


def _definition():
    definition = WorkflowDefinition.objects.filter(code=WORKFLOW_CODE, subject_type=COMMENDATION.key,
                                                  status=DefinitionStatus.ACTIVE).first()
    if definition is None:
        raise ValidationError(f"لا يوجد مسار منشور بالرمز «{WORKFLOW_CODE}» لكتب الشكر والتقدير.", code="no_workflow")
    return definition


def _require_flow_rights(actor, item, profile, request):
    """يُقرَّر حق البدء والتنفيذ قبل فتح المعاملة، فيُحفظ سجل الرفض ولا يتراجع معها (نمط requests.submit_request).
    المحرك يعيد الفحص كاملاً داخل المعاملة؛ هذا للتسجيل فقط ولا يمنح شيئاً."""
    if item.state == Commendation.State.DRAFT:
        definition = _definition()
        engine.require(actor, START, WorkflowInstance(definition=definition, workflow_code=definition.code,
                                                      subject_type=COMMENDATION.key, subject_owner_id=profile.pk,
                                                      started_by=actor), request=request)
        engine.require(actor, ACT, WorkflowTask(assignee_id=profile.pk), request=request)
        return
    task = _open_start_task(item, profile)
    if task is not None:
        engine.require(actor, ACT, task, request=request)


def submit(*, actor, commendation, request=None):
    """تقديم للتدقيق: يبدأ المسار (أو يعيد التقديم بعد إرجاع) ويفتح المهمة التالية."""
    access.require_code(actor, REGISTER, commendation, request=request)
    profile = _profile(actor)
    _require_flow_rights(actor, Commendation.objects.get(pk=commendation.pk), profile, request)
    with transaction.atomic():
        item = Commendation.objects.select_for_update().get(pk=commendation.pk)
        if not item.recipients.exists():
            raise ValidationError({"recipients": "اختر مستفيداً واحداً على الأقل."})
        if item.state == Commendation.State.DRAFT:
            definition = _definition()
            run = start_workflow(definition=definition, subject_id=item.pk, actor=actor, request=request)
            item.state = Commendation.State.IN_REVIEW
            item.save(update_fields=["state", "updated_at"])
            record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                         changes={"state": {"old": "DRAFT", "new": "IN_REVIEW"}, "workflow_run": run.pk})
        task = _open_start_task(item, profile)
        if task is None:
            raise ValidationError("هذا الكتاب لا ينتظر تقديمك.", code="not_with_registrar")
        take_action(task=task, action=TransitionAction.SUBMIT, actor=actor, request=request)
        if run_of(item).tasks.filter(status=TaskStatus.BLOCKED).exists():
            raise ValidationError("لا يوجد من يدقق هذا الكتاب الآن (المقعد شاغر أو غير محدد).", code="blocked")
    item.refresh_from_db()
    return item


def apply_outcome(run, actor):
    """يستدعيه المحرك حين تنتهي المعاملة (داخل معاملته): الحالة تتبع نتيجة المسار، وحده."""
    item = Commendation.objects.select_for_update().filter(pk=run.subject_id).first()
    if item is None or item.state != Commendation.State.IN_REVIEW:
        return
    new = {InstanceStatus.COMPLETED: Commendation.State.APPROVED, InstanceStatus.REJECTED: Commendation.State.REJECTED}.get(
        run.status, Commendation.State.DRAFT)
    old, item.state = item.state, new
    changes = {"state": {"old": old, "new": new}, "workflow_run": run.pk, "workflow_status": run.status}
    fields = ["state", "updated_at"]
    if new == Commendation.State.APPROVED:
        # الرقم الداخلي يُمنح هنا فقط، في معاملة الاعتماد نفسها: إن تراجعت المعاملة تراجع الحجز معها.
        changes.update(serials.assign(item))
        fields += serials.SERIAL_FIELDS
    item.save(update_fields=fields)
    record_event(AuditLog.Action.UPDATE, actor=actor, target=item, changes=changes)
    from . import notify

    notify.outcome(item, actor)
    if new == Commendation.State.APPROVED and item.supersedes_id:
        original = Commendation.objects.select_for_update().get(pk=item.supersedes_id)
        if original.state != Commendation.State.CANCELLED:
            _cancel(original, actor, f"صُحّح بالكتاب #{item.pk}", None)


def _cancel(item, actor, reason, request):
    old = item.state
    item.state, item.cancelled_at, item.cancelled_by, item.cancel_reason = Commendation.State.CANCELLED, timezone.now(), actor, reason
    item.save(update_fields=["state", "cancelled_at", "cancelled_by", "cancel_reason", "updated_at"])
    record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                 changes={"state": {"old": old, "new": "CANCELLED"}, "cancel_reason": reason})
    from . import notify

    notify.cancelled(item, actor, old == Commendation.State.APPROVED)


def cancel(*, actor, commendation, reason, request=None):
    access.require_code(actor, CANCEL, commendation, request=request)
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": "سبب الإلغاء مطلوب."})
    with transaction.atomic():
        item = Commendation.objects.select_for_update().get(pk=commendation.pk)
        if item.state == Commendation.State.CANCELLED:
            raise ValidationError("هذا الكتاب ملغى أصلاً.", code="cancelled")
        if item.state == Commendation.State.IN_REVIEW:
            raise ValidationError("الكتاب قيد التدقيق؛ اسحبه من المسار أولاً.", code="in_review")
        _cancel(item, actor, reason[:500], request)
    return item


def correct(*, actor, commendation, request=None):
    """التصحيح: كتاب بديل (مسودة) بالبيانات نفسها، يلغي الأصل حين يُعتمد. الأصل يبقى كما هو حتى ذلك."""
    original = Commendation.objects.get(pk=commendation.pk)
    if original.state != Commendation.State.APPROVED:
        raise ValidationError("التصحيح للكتاب المعتمد فقط.", code="not_approved")
    if original.replacements.exclude(state__in=[Commendation.State.CANCELLED, Commendation.State.REJECTED]).exists():
        raise ValidationError("يوجد تصحيح قائم لهذا الكتاب.", code="correction_exists")
    values = {name[:-3] if name.endswith("_id") else name: getattr(original, name) for name in FIELDS}
    return create(actor=actor, values=values, user_ids=original.recipients.values_list("user_id", flat=True),
                  request=request, supersedes=original)


def open_file(*, actor, commendation, request=None):
    """التنزيل: من يرى الكتاب بالصلاحية، أو مستفيده بعد اعتماده. لا رابط عام."""
    item = commendation
    if not item.file:
        raise ObjectDoesNotExist("لا توجد وثيقة لهذا الكتاب.")
    record_event(AuditLog.Action.READ, actor=actor, target=item, request=request, changes={"event": "commendation_file_downloaded"})
    return item.file.open("rb"), item


def mine(actor):
    """«إنجازاتي»: الكتب المعتمدة التي أنا من مستفيديها فقط."""
    return Commendation.objects.filter(state=Commendation.State.APPROVED, recipients__user_id=getattr(actor, "pk", None)).distinct()
