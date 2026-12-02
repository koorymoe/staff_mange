"""دورة طلب الإجازة.

التقديم: تحقق (الأهلية، الوحدة، المدة، القواعد المعتمدة، التداخل، المستند) ← حفظ الطلب ولقطة القواعد ← حجز الرصيد
(للأنواع التي تخصم) ← بدء معاملة سير العمل وتنفيذ «تقديم» ← إشعار من وصلته المهمة. كله في معاملة قاعدة واحدة:
أي رفض يعيد كل شيء.

النتيجة (on_finished من المحرك): موافقة نهائية ← خصم (مرة واحدة) | رفض ← تحرير الحجز | إلغاء أو سحب ← تحرير الحجز.
الإرجاع للتعديل لا ينهي المعاملة: يبقى الحجز حتى يُعاد التقديم (فيُحرَّر القديم ويُحجز الجديد) أو تنتهي.

الإلغاء بعد الموافقة النهائية غير مُنفَّذ الآن (قرار مؤجل). البنية تستوعبه: حركة RELEASE/ADJUST عكسية مرتبطة بالطلب.
"""

import datetime
from decimal import Decimal

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import transaction
from django.db.models import Q, Sum
from django.utils import timezone

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.hr import files as hr_files
from apps.organisation.models import OrganisationUnit, UnitMembership
from apps.workflow.codes import START
from apps.workflow.models import (
    DefinitionStatus, InstanceStatus, StepType, TaskStatus, TransitionAction, WorkflowDefinition, WorkflowInstance,
)
from apps.workflow.services.runtime import start_workflow, take_action, withdraw_instance

from . import balance, calendar, notify, reach, rules
from .models import LeaveAttachment, LeaveProfile, LeaveRequest, LeaveType, RuleKey
from .workflow_subject import LEAVE

Status = LeaveRequest.Status
MAX_FILES = 5
COUNTED = (Status.PENDING, Status.RETURNED, Status.APPROVED)


# --- أدوات ---

def _profile(actor):
    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    if profile is None:
        raise PermissionDenied("هذا الحساب بلا ملف شخصي.")
    return profile


def allowed_units(actor):
    """وحدات انتماءات الموظف الفعّالة اليوم، في نسخة الهيكل الفعّالة (عليها يُوجَّه الطلب)."""
    today = timezone.localdate()
    members = UnitMembership.objects.filter(Q(end_date__isnull=True) | Q(end_date__gte=today), profile__user=actor,
                                            is_active=True, start_date__lte=today).values("organisation_unit_id")
    return OrganisationUnit.objects.filter(pk__in=members, is_active=True, structure_version__is_active=True).order_by("sort_order", "pk")


def leave_profile(user):
    return LeaveProfile.objects.filter(user=user).select_related("user_type").first()


def definition_for(leave_type):
    if not leave_type.workflow_code:
        return None
    return WorkflowDefinition.objects.filter(code=leave_type.workflow_code, subject_type=LEAVE.key,
                                             status=DefinitionStatus.ACTIVE).first()


def eligibility(actor, leave_type):
    """None إن كان الموظف مؤهلاً للتقديم على النوع، وإلا سبب واضح."""
    if not leave_type.is_active:
        return "هذا النوع غير متاح."
    if definition_for(leave_type) is None:
        return "لا مسار موافقة منشور لهذا النوع بعد."
    profile = leave_profile(actor)
    if profile is None or profile.user_type_id is None:
        return "فئتك الوظيفية للإجازات غير معتمدة بعد؛ راجع مسؤول الإجازات."
    if not leave_type.user_types.filter(pk=profile.user_type_id).exists():
        return "هذا النوع غير مشمول لفئتك الوظيفية."
    return None


def available_types(actor):
    return [(kind, eligibility(actor, kind)) for kind in LeaveType.objects.filter(is_active=True).prefetch_related("user_types")]


def instance_of(row):
    return WorkflowInstance.objects.filter(subject_type=LEAVE.key, subject_id=row.pk).order_by("-started_at", "-pk").first()


def current_status(row, instance=None):
    """الحالة المعروضة: «مُعاد للتعديل» حين تنتظر مهمة البداية صاحبها."""
    if row.status != Status.PENDING:
        return row.status
    instance = instance or instance_of(row)
    if instance and instance.status == InstanceStatus.ACTIVE and instance.tasks.filter(
            status=TaskStatus.OPEN, step__step_type=StepType.START).exists():
        return Status.RETURNED
    return row.status


# --- التحقق ---

def _rule_value(leave_type, key, user_type, day):
    return rules.resolve(leave_type, key, user_type, day)


def _overlaps(profile, start, end, leave_type, exclude=None):
    rows = LeaveRequest.objects.filter(requester=profile, status__in=COUNTED, start_date__lte=end, end_date__gte=start)
    if exclude is not None:
        rows = rows.exclude(pk=exclude.pk)
    if leave_type.unit == LeaveType.Unit.HOUR:
        # الساعية لا تقع في يوم إجازة بالأيام؛ ويمكن أكثر من ساعية في اليوم نفسه.
        rows = rows.exclude(leave_type__unit=LeaveType.Unit.HOUR)
    return rows.exists()


def validate(actor, profile, leave_type, start, end, part, hours, *, files_count=0, exclude=None):
    """يعيد (المدة، لقطة القواعد) أو يرفض بأسباب واضحة."""
    reason = eligibility(actor, leave_type)
    if reason:
        raise ValidationError({"leave_type": reason})
    lp = leave_profile(actor)
    amount = calendar.duration(leave_type, start, end, part=part, hours=hours)
    today = timezone.localdate()
    user_type = lp.user_type
    used = {}
    for key in RuleKey.values:
        used[key] = rules.snapshot(_rule_value(leave_type, key, user_type, start))
    errors = {}

    def value(key):
        found = used.get(key)
        return Decimal(found["value"]) if found else None

    if start < today:
        if not leave_type.allows_past:
            errors["start_date"] = "هذا النوع لا يُقدَّم بأثر رجعي."
        elif value(RuleKey.MAX_BACKDATE_DAYS) is not None and (today - start).days > value(RuleKey.MAX_BACKDATE_DAYS):
            errors["start_date"] = "تجاوز الحد المعتمد للتقديم بأثر رجعي (%s يوماً)." % value(RuleKey.MAX_BACKDATE_DAYS)
    elif value(RuleKey.NOTICE_DAYS) is not None and (start - today).days < value(RuleKey.NOTICE_DAYS):
        errors["start_date"] = "يُقدَّم هذا النوع قبل %s يوماً على الأقل." % value(RuleKey.NOTICE_DAYS)
    if value(RuleKey.MIN_PER_REQUEST) is not None and amount < value(RuleKey.MIN_PER_REQUEST):
        errors["end_date"] = "أدنى مدة معتمدة للطلب %s." % value(RuleKey.MIN_PER_REQUEST)
    if value(RuleKey.MAX_PER_REQUEST) is not None and amount > value(RuleKey.MAX_PER_REQUEST):
        errors["end_date"] = "أقصى مدة معتمدة للطلب %s." % value(RuleKey.MAX_PER_REQUEST)
    if value(RuleKey.MAX_PER_YEAR) is not None:
        taken = LeaveRequest.objects.filter(requester=profile, leave_type=leave_type, status__in=COUNTED,
                                            start_date__year=start.year)
        if exclude is not None:
            taken = taken.exclude(pk=exclude.pk)
        total = taken.aggregate(total=Sum("amount"))["total"] or Decimal("0")
        if total + amount > value(RuleKey.MAX_PER_YEAR):
            errors["end_date"] = "يتجاوز الحد السنوي المعتمد (%s؛ المستخدم والمعلّق %s)." % (value(RuleKey.MAX_PER_YEAR), total)
    needs_document = leave_type.requires_document or (value(RuleKey.DOCUMENT_AFTER) is not None and amount > value(RuleKey.DOCUMENT_AFTER))
    if needs_document and files_count == 0:
        errors["files"] = "يتطلب هذا الطلب مستنداً: %s" % (leave_type.document_note or "أرفق المستند المطلوب.")
    if _overlaps(profile, start, end, leave_type, exclude=exclude):
        errors["start_date"] = "تتداخل الفترة مع طلب إجازة آخر لك."
    if errors:
        raise ValidationError(errors)
    return amount, {key: snap for key, snap in used.items() if snap is not None}


def _save_files(row, files, actor):
    if len(files) > MAX_FILES:
        raise ValidationError({"files": "أقصى عدد للمرفقات %d." % MAX_FILES})
    for upload in files:
        content_type = hr_files.inspect(upload)
        LeaveAttachment.objects.create(request=row, file=upload, original_name=upload.name[:255], content_type=content_type,
                                       size=upload.size, uploaded_by=actor)


def _submit(instance, actor, request):
    task = instance.tasks.filter(status=TaskStatus.OPEN, step__step_type=StepType.START).first()
    if task is None:
        raise ValidationError({"detail": "الطلب لا ينتظر صاحبه."})
    take_action(task=task, action=TransitionAction.SUBMIT, actor=actor, request=request)
    blocked = instance.tasks.filter(status=TaskStatus.BLOCKED).first()
    if blocked is not None:
        from apps.workflow import seats

        raise ValidationError({"organisation_unit": str(seats.MESSAGES.get(blocked.blocked_reason, "تعذّر توجيه الطلب إلى الموافق."))})
    _refuse_unroutable(instance)


OWN_SEAT = "أنت شاغل منصب الموافق على طلبك، ولا يوجد وكيل أو تصعيد صالح؛ لا يمكن توجيه الطلب. راجع مسؤول الإجازات."
VACANT_SEAT = ("منصب الموافق على هذا الطلب شاغر (لا شاغل ولا وكيل)؛ لا يمكن توجيه الطلب الآن. "
               "راجع مسؤول الإجازات لتكليف شاغل المنصب.")


def _refuse_unroutable(instance):
    """يُرفض التقديم (وتُعاد المعاملة كلها) في حالتين فقط:
    - مهمة منصب لا شاغل لها غير صاحب الطلب (شاغر، أو صاحب الطلب هو شاغله ولا وكيل ولا تصعيد) — حتى يُصلح المحرك العام.
    - مهمة وحدة لا يعالجها اعتيادياً أحد سوى صاحب الطلب نفسه (المحرك يمنعه من قرار طلبه).
    مهمة الوحدة بلا مخوّل لأي سبب آخر تُقبل: حالة التوجيه تُعرض (needs_intervention / no_actor) وتُتابَع، ولا تُغيَّر
    حالة المهمة ولا الطلب."""
    from apps.organisation.services import seat_holders

    owner = instance.subject_owner_id
    ctx = reach._Context()
    for task in reach.decision_tasks(instance):
        if task.status != TaskStatus.OPEN:
            continue
        if task.assigned_position_id is not None:
            holders = {held.profile_id for held in seat_holders(task.assigned_position, task.assigned_unit)} - {owner}
            if not holders:
                raise ValidationError({"organisation_unit": OWN_SEAT if _occupied_by(owner, task) else VACANT_SEAT})
        elif not reach.routine_actors(task, instance, ctx) and reach.requester_alone(task, instance, ctx):
            raise ValidationError({"organisation_unit": "أنت المخوّل الوحيد بقرار هذه الخطوة، ولا يُقرّ أحد طلبه بنفسه؛ "
                                                        "لا يوجد مسار صالح. راجع مسؤول الإجازات."})


def _occupied_by(profile_id, task):
    from apps.workflow import seats

    return seats.occupies(profile_id, task.assigned_position, task.assigned_unit)


def _reserves(leave_type):
    return leave_type.deducts


# --- التقديم ---

def submit(*, actor, leave_type, organisation_unit, start_date, end_date, part=LeaveRequest.Part.FULL, hours=None,
           reason="", files=(), request=None):
    profile = _profile(actor)
    if organisation_unit is None or not allowed_units(actor).filter(pk=organisation_unit.pk).exists():
        raise ValidationError({"organisation_unit": "اختر وحدة تنتمي إليها الآن."})
    files = list(files or [])
    # فحص أولي خارج القفل لرسائل سريعة، ثم إعادة الفحص تحت قفل الموظف داخل المعاملة نفسها التي تُنشئ الطلب وتحجز الرصيد:
    # طلبان متزامنان للموظف نفسه يتسلسلان، فلا يتجاوزان فحص التداخل أو الحد السنوي (لكل الأنواع، خاصمة أو لا).
    validate(actor, profile, leave_type, start_date, end_date, part, hours, files_count=len(files))
    definition = definition_for(leave_type)
    probe = WorkflowInstance(definition=definition, workflow_code=definition.code, subject_type=LEAVE.key,
                             subject_owner_id=profile.pk, started_by=actor)
    engine.require(actor, START, probe, request=request)
    with transaction.atomic():
        balance.lock_person(actor.pk)
        amount, snapshot = validate(actor, profile, leave_type, start_date, end_date, part, hours, files_count=len(files))
        row = LeaveRequest.objects.create(
            requester=profile, organisation_unit=organisation_unit, leave_type=leave_type, start_date=start_date,
            end_date=end_date, part=part, hours=hours, amount=amount, reason=(reason or "").strip(), rules_snapshot=snapshot,
        )
        _save_files(row, files, actor)
        if _reserves(leave_type):
            balance.reserve(row, leave_type.balance_type, actor)
        record_event(AuditLog.Action.CREATE, actor=actor, target=row, request=request, changes={
            "event": "leave_submitted", "leave_type": leave_type.code, "start": str(start_date), "end": str(end_date),
            "amount": str(amount), "rules": {key: snap["id"] for key, snap in snapshot.items()}})
        instance = start_workflow(definition=definition, subject_id=row.pk, actor=actor, request=request)
        _submit(instance, actor, request)
        notify.record_routing(row, instance, actor, request)
        notify.reached_approver(row, instance)
    return row, instance


def resubmit(*, actor, row, start_date=None, end_date=None, part=None, hours=None, reason=None, files=(), request=None):
    """بعد الإرجاع: يعدّل صاحب الطلب ويعيد التقديم. يُحرَّر حجز الدورة السابقة ويُحجز للجديدة."""
    profile = _profile(actor)
    with transaction.atomic():
        balance.lock_person(actor.pk)
        locked = LeaveRequest.objects.select_for_update().select_related("leave_type").get(pk=row.pk)
        if locked.requester_id != profile.pk:
            raise PermissionDenied("يعيد صاحب الطلب تقديمه فقط.")
        instance = instance_of(locked)
        if current_status(locked, instance) != Status.RETURNED:
            raise ValidationError({"detail": "الطلب لا ينتظر تعديلك."})
        kind = locked.leave_type
        new = {"start_date": start_date or locked.start_date, "end_date": end_date or locked.end_date,
               "part": part or locked.part, "hours": locked.hours if hours is None else hours}
        files = list(files or [])
        amount, snapshot = validate(actor, profile, kind, new["start_date"], new["end_date"], new["part"], new["hours"],
                                    files_count=locked.attachments.count() + len(files), exclude=locked)
        if _reserves(kind):
            balance.release(locked, kind.balance_type, actor, note="إعادة تقديم بعد الإرجاع")
        before = {"start": str(locked.start_date), "end": str(locked.end_date), "amount": str(locked.amount)}
        for field, value in new.items():
            setattr(locked, field, value)
        locked.amount, locked.rules_snapshot, locked.round = amount, snapshot, locked.round + 1
        if reason is not None:
            locked.reason = reason.strip()
        locked.save()
        _save_files(locked, files, actor)
        if _reserves(kind):
            balance.reserve(locked, kind.balance_type, actor)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request, changes={
            "event": "leave_resubmitted", "before": before, "after": {"start": str(locked.start_date), "end": str(locked.end_date),
                                                                      "amount": str(amount)}, "round": locked.round})
        _submit(instance, actor, request)
        notify.record_routing(locked, instance, actor, request)
        notify.reached_approver(locked, instance)
    return locked


def withdraw(*, actor, row, reason="", request=None):
    """سحب صاحب الطلب له وفق سياسة المسار (قبل أن يعمل عليه أحد، أو حتى نهايته). النتيجة تُطبَّق في apply_outcome."""
    if row.requester.user_id != actor.pk:
        raise PermissionDenied("يسحب صاحب الطلب طلبه فقط.")
    instance = instance_of(row)
    if instance is None or instance.status != InstanceStatus.ACTIVE:
        raise ValidationError({"detail": "انتهت معاملة هذا الطلب."})
    return withdraw_instance(instance=instance, actor=actor, reason=reason, request=request)


# --- النتيجة (من محرك سير العمل، داخل معاملته) ---

def apply_outcome(run, actor):
    row = LeaveRequest.objects.select_for_update().select_related("leave_type", "requester__user").get(pk=run.subject_id)
    if row.status not in LeaveRequest.OPEN:
        return
    kind = row.leave_type
    if run.status == InstanceStatus.COMPLETED:
        if _reserves(kind):
            balance.commit(row, kind.balance_type, actor)
        row.status = Status.APPROVED
    elif run.status == InstanceStatus.REJECTED:
        if _reserves(kind):
            balance.release(row, kind.balance_type, actor, note="رفض الطلب")
        row.status = Status.REJECTED
    else:
        if _reserves(kind):
            balance.release(row, kind.balance_type, actor, note="سحب الطلب أو إلغاؤه")
        row.status = Status.WITHDRAWN
    row.decided_at = timezone.now()
    row.save(update_fields=["status", "decided_at", "updated_at"])
    record_event(AuditLog.Action.UPDATE, actor=actor, target=row, changes={"event": "leave_decided", "status": row.status})
    notify.decided(row, actor)


__all__ = ["datetime"]
