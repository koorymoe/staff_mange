"""كتابة التكليفات: كل انتقال حالة هنا، تحت قفل، ومعه حدث في سجل التكليف وسجل في التدقيق العام."""

import hashlib

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied, ValidationError
from django.db import IntegrityError, transaction
from django.utils import timezone

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.hr import files
from apps.hr.services import is_eligible

from . import access, notify
from .codes import CANCEL, CREATE, MANAGE_TYPES, VIEW
from .models import (
    Assignment,
    AssignmentApproval,
    AssignmentAttachment,
    AssignmentEvent,
    AssignmentLink,
    AssignmentMember,
    AssignmentRecurrence,
    AssignmentSettings,
    AssignmentTemplate,
    AssignmentType,
)

S = Assignment.Status
K = AssignmentEvent.Kind
FIELDS = ("assignment_type_id", "title", "description", "priority", "unit_id", "reviewer_id", "start_date", "due_date", "estimated_hours")
MAX_ATTACHMENTS = 10


def _profile(actor):
    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    if profile is None:
        raise PermissionDenied("هذا الحساب بلا ملف شخصي.")
    return profile


def _users(ids, field):
    ids = sorted({int(pk) for pk in ids or []})
    users = list(get_user_model().objects.filter(pk__in=ids, is_active=True))
    if len(users) != len(ids) or not all(is_eligible(user) for user in users):
        raise ValidationError({field: "بعض الأشخاص ليسوا موظفين فعّالين."})
    return users


def _event(item, actor, kind, note="", **data):
    return AssignmentEvent.objects.create(assignment=item, actor=actor, kind=kind, note=note, data=data)


def _snapshot(item):
    data = {name: getattr(item, name) for name in FIELDS}
    for name in ("start_date", "due_date", "estimated_hours"):
        data[name] = str(data[name]) if data[name] else None
    data["members"] = sorted([user_id, role, lead, part, str(due) if due else None]
                             for user_id, role, lead, part, due in item.members.values_list("user_id", "role", "is_lead", "part", "due_date")
                             ) if item.pk else []
    return data


def _apply(item, values):
    for name in FIELDS:
        key = name[:-3] if name.endswith("_id") else name
        if key in values:
            value = values[key]
            setattr(item, name, value.pk if hasattr(value, "pk") else value)
    item.title = (item.title or "").strip()
    item.description = (item.description or "").strip()
    if not item.title:
        raise ValidationError({"title": "العنوان مطلوب."})
    if item.assignment_type_id and not item.pk and not AssignmentType.objects.filter(pk=item.assignment_type_id, is_active=True).exists():
        raise ValidationError({"assignment_type": "هذا النوع غير فعّال."})


def _team(rows, field="team"):
    """[{user, lead, part, due_date}] ← قائمة (مستخدم، رئيسي، جزء، موعد). مسؤول رئيسي واحد بالضبط (الأول إن لم يُحدَّد)."""
    import datetime

    cleaned, leads = [], 0
    users = {user.pk: user for user in _users([row.get("user") for row in rows], field)}
    for row in rows:
        due = row.get("due_date") or None
        if due and not isinstance(due, datetime.date):
            try:
                due = datetime.date.fromisoformat(str(due))
            except ValueError:
                raise ValidationError({field: "موعد غير صالح لأحد المشاركين."}) from None
        lead = bool(row.get("lead"))
        leads += lead
        cleaned.append({"user": users[int(row["user"])], "lead": lead, "part": str(row.get("part") or "").strip()[:300], "due_date": due})
    if leads > 1:
        raise ValidationError({field: "مسؤول رئيسي واحد فقط."})
    if cleaned and not leads:
        cleaned[0]["lead"] = True
    return cleaned


def _set_members(item, assignees, watchers, team=None):
    """team (اختياري) يحمل تفاصيل المسؤولين: الرئيسي، والجزء، والموعد. بلا team: الأول رئيسي."""
    details = {row["user"].pk: row for row in team} if team else {}
    if not details and assignees:
        details = {assignees[0].pk: {"lead": True, "part": "", "due_date": None}}
    item.members.filter(is_lead=True).exclude(user_id__in=[pk for pk, row in details.items() if row.get("lead")]).update(is_lead=False)
    wanted = {user.pk: AssignmentMember.Role.ASSIGNEE for user in assignees}
    for user in watchers:
        wanted.setdefault(user.pk, AssignmentMember.Role.WATCHER)
    current = {row.user_id: row for row in item.members.all()}
    for user_id, row in current.items():
        if user_id not in wanted:
            row.delete()
    for user_id, role in wanted.items():
        extra = details.get(user_id, {}) if role == AssignmentMember.Role.ASSIGNEE else {}
        values = {"role": role, "is_lead": bool(extra.get("lead")), "part": extra.get("part", ""), "due_date": extra.get("due_date")}
        if user_id in current:
            row = current[user_id]
            if any(getattr(row, name) != value for name, value in values.items()):
                for name, value in values.items():
                    setattr(row, name, value)
                row.save(update_fields=[*values, "updated_at"])
        else:
            AssignmentMember.objects.create(assignment=item, user_id=user_id, **values)


def _lock(item):
    return Assignment.objects.select_for_update(of=("self",)).select_related("created_by", "assignment_type").get(pk=item.pk)


def _status(item, actor, new, kind, note="", request=None, **extra):
    old = item.status
    item.status = new
    fields = ["status", "updated_at"]
    if new == S.IN_PROGRESS and item.started_at is None:
        extra.setdefault("started_at", timezone.now())
    if old == S.ON_HOLD and item.held_at is not None:
        # نهاية توقف: يُضاف إلى المجموع (ويؤثر في الموعد المحتسب إن كانت السياسة تستثنيه).
        extra["paused_seconds"] = item.paused_seconds + int((timezone.now() - item.held_at).total_seconds())
        extra["held_at"] = None
    if new == S.ON_HOLD:
        extra["held_at"] = timezone.now()
    for name, value in extra.items():
        setattr(item, name, value)
        fields.append(name)
    item.full_clean(exclude=["unit", "created_by", "assignment_type", "reviewer", "parent"])
    item.save(update_fields=fields)
    row = _event(item, actor, kind, note, old=old, new=new)
    notify.event(item, kind, actor, note, key=f"{kind.lower()}:{row.pk}")
    record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                 changes={"status": {"old": old, "new": new}, **({"note": note} if note else {})})


# --- الإنشاء والتعديل ---

def create(*, actor, values, assignees=(), watchers=(), uploads=(), parent=None, request=None, team=None, target_unit=None,
           stages=(), stage_order=None, draft=False):
    """الإسناد حسب الهيكل: إلى موظف (assignees)، أو فريق بمسؤول رئيسي وأجزاء (team)، أو وحدة (target_unit ← رئيسها)،
    أو مراحل متتابعة (stages ← مهام فرعية مرتبة). المكلِّف والمنفّذ والمتابع والمعتمد أدوار منفصلة."""
    profile = _profile(actor)
    team = _team(team) if team else None
    if target_unit is not None and not assignees and not team:
        heads = access.unit_heads(target_unit)
        if not heads:
            raise ValidationError({"target_unit": "لا يوجد رئيس محدد لهذه الوحدة الآن؛ أسند المهمة إلى موظف بعينه."})
        team = [{"user": user, "lead": index == 0, "part": "", "due_date": None} for index, user in enumerate(heads)]
    people = [row["user"] for row in team] if team else _users(assignees, "assignees")
    if not people:
        raise ValidationError({"assignees": "اختر مسؤولاً واحداً على الأقل عن التنفيذ."})
    stages = list(stages or [])
    stage_people = _users([row.get("assignee") for row in stages if row.get("assignee")]
                          + [row.get("reviewer") for row in stages if row.get("reviewer")], "stages")
    observers = [user for user in _users(watchers, "watchers") if user.pk not in {person.pk for person in people}]
    item = Assignment(created_by=profile, target_unit=target_unit, stage_order=stage_order,
                      status=S.DRAFT if draft else S.NEW, assigned_at=None if draft else timezone.now())
    _apply(item, values)
    if target_unit is not None and not item.unit_id:
        item.unit = target_unit
    personal = (all(person.pk == actor.pk for person in people) and not observers and target_unit is None and parent is None
                and not stages and not item.reviewer_id)
    item.kind = Assignment.Kind.PERSONAL if personal else Assignment.Kind.ASSIGNED
    if parent is not None:
        if parent.parent_id:
            raise ValidationError({"parent": "المهام الفرعية بمستوى واحد فقط."})
        if not parent.is_open:
            raise ValidationError({"parent": "المهمة الأم منتهية."})
        if not (access.is_creator(actor, parent) or access.is_assignee(actor, parent) or access.superuser(actor)):
            raise PermissionDenied("المهام الفرعية لمكلِّف المهمة أو المسؤول عنها.")
        item.parent = parent
        item.unit_id = item.unit_id or parent.unit_id
    if item.unit_id is None:
        raise ValidationError({"unit": "اختر الوحدة المالكة."})
    reviewer = [item.reviewer] if item.reviewer_id else []
    access.may_create(actor, item.unit, people + observers + reviewer + stage_people, CREATE, request=request)
    if target_unit is not None and not personal:
        # التكليف إلى وحدة يحتاج الصلاحية على تلك الوحدة نفسها أيضاً.
        access.may_create(actor, target_unit, people, CREATE, request=request)
    uploads = list(uploads)
    if len(uploads) > MAX_ATTACHMENTS:
        raise ValidationError({"files": f"الحد الأعلى {MAX_ATTACHMENTS} مرفقات."})
    with transaction.atomic():
        item.full_clean()
        item.save()
        _set_members(item, people, observers, team)
        for upload in uploads:
            _attach(item, upload, actor)
        _event(item, actor, K.CREATED, assignment_kind=item.kind, target_unit=item.target_unit_id, stages=len(stages), draft=draft)
        if not draft:
            notify.event(item, K.CREATED, actor, key="created")
        record_event(AuditLog.Action.CREATE, actor=actor, target=item, request=request,
                     changes={**_snapshot(item), "parent": item.parent_id, "attachments": len(uploads), "kind": item.kind,
                              "target_unit": item.target_unit_id, "stages": len(stages)})
        users = {user.pk: user for user in stage_people}
        import datetime

        # المدة بالأيام تُجمع تراكمياً من تاريخ البدء المتوقع (أو اليوم): المرحلة تبدأ بعد سابقتها.
        cursor = item.start_date or timezone.localdate()
        for order, stage in enumerate(stages, start=1):
            title = str(stage.get("title") or "").strip()
            if not title:
                raise ValidationError({"stages": f"عنوان المرحلة {order} مطلوب."})
            who = users.get(int(stage["assignee"])) if stage.get("assignee") else people[0]
            due = _date_or_none(stage.get("due_date"))
            try:
                days = int(stage.get("days") or 0)
            except (TypeError, ValueError):
                raise ValidationError({"stages": f"مدة المرحلة {order} غير صالحة."}) from None
            if days < 0 or days > 365:
                raise ValidationError({"stages": f"مدة المرحلة {order} بين 0 و365 يوماً."})
            if days:
                cursor = cursor + datetime.timedelta(days=days)
                due = due or cursor
            elif due:
                cursor = due
            _within_parent(item, due, child=True)
            child = Assignment(created_by=profile, parent=item, stage_order=order, unit=item.unit, priority=item.priority,
                               title=title[:300], due_date=due or item.due_date, kind=item.kind, status=item.status,
                               assigned_at=item.assigned_at, reviewer=users.get(int(stage["reviewer"])) if stage.get("reviewer") else None)
            child.full_clean()
            child.save()
            _set_members(child, [who], [])
            _event(child, actor, K.CREATED, stage=order)
            if not draft:
                notify.event(child, K.CREATED, actor, key="created")
    return item


def _date_or_none(value):
    import datetime

    if not value:
        return None
    if isinstance(value, datetime.date):
        return value
    try:
        return datetime.date.fromisoformat(str(value))
    except ValueError:
        raise ValidationError({"stages": "موعد مرحلة غير صالح."}) from None


def _stage_ready(item):
    """مرحلة لا تبدأ ولا تُسلَّم قبل إنجاز المرحلة التي قبلها."""
    if not item.stage_order or item.stage_order == 1:
        return
    previous = Assignment.objects.filter(parent_id=item.parent_id, stage_order=item.stage_order - 1).first()
    if previous is not None and previous.status not in (S.DONE, S.CANCELLED):
        raise ValidationError(f"المرحلة السابقة («{previous.title}») لم تُنجز بعد.", code="previous_stage")


def update(*, actor, assignment, values, assignees=None, watchers=None, request=None, team=None):
    if not access.can_manage(actor, assignment, CREATE):
        raise PermissionDenied("تعديل التكليف لمكلِّفه أو لمن يملك صلاحية التكليف على وحدته.")
    probe = Assignment.objects.select_related("unit").get(pk=assignment.pk)
    _apply(probe, values)
    current = probe.members.select_related("user")
    team = _team(team) if team else None
    if team is None and assignees is None:
        # بلا تغيير في الأشخاص: يبقى الرئيسي والأجزاء والمواعيد كما هي.
        team = [{"user": row.user, "lead": row.is_lead, "part": row.part, "due_date": row.due_date} for row in current if row.role == "ASSIGNEE"]
    people = [row["user"] for row in team] if team else _users(assignees, "assignees")
    if not people:
        raise ValidationError({"assignees": "اختر مسؤولاً واحداً على الأقل عن التنفيذ."})
    observers = _users(watchers, "watchers") if watchers is not None else [row.user for row in current if row.role == "WATCHER"]
    observers = [user for user in observers if user.pk not in {person.pk for person in people}]
    reviewer = [probe.reviewer] if probe.reviewer_id else []
    access.may_create(actor, probe.unit, people + observers + reviewer, CREATE, request=request)
    with transaction.atomic():
        item = _lock(assignment)
        if not item.is_open and item.status != S.DRAFT:
            raise ValidationError("التكليف المنتهي لا يُعدَّل.", code="closed")
        before = _snapshot(item)
        _apply(item, values)
        item.full_clean()
        item.save()
        old_assignees = set(item.members.filter(role="ASSIGNEE").values_list("user_id", flat=True))
        _set_members(item, people, observers, team)
        after = _snapshot(item)
        changes = {name: {"old": before[name], "new": after[name]} for name in after if before[name] != after[name]}
        added = sorted({person.pk for person in people} - old_assignees)
        if added:
            # المسؤول الجديد يُبلَّغ ويؤكد الاستلام من جديد.
            row = _event(item, actor, K.REASSIGNED, added=added, removed=sorted(old_assignees - {person.pk for person in people}))
            notify.reassigned(item, added, actor, key=f"reassigned:{row.pk}")
        if changes:
            row = _event(item, actor, K.EDITED, changes=changes)
            record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request, changes=changes)
            # تغيّر الموعد أو العنوان أو الوصف: يُبلَّغ المسؤولون الحاليون (عدا من أُضيف للتو، فقد وصله تبليغ الإسناد)
            if {"due_date", "title", "description"} & set(changes):
                notify.edited(item, sorted(old_assignees & {person.pk for person in people}), actor, sorted(changes), key=f"edited:{row.pk}")
    return item


# --- دورة التنفيذ ---

def start(*, actor, assignment, request=None):
    with transaction.atomic():
        item = _lock(assignment)
        if not access.is_assignee(actor, item):
            raise PermissionDenied("البدء للمسؤول عن التنفيذ.")
        _stage_ready(item)
        if item.status not in (S.NEW, S.ACKNOWLEDGED, S.RETURNED):
            raise ValidationError("لا يبدأ التنفيذ من هذه الحالة.", code="state")
        _status(item, actor, S.IN_PROGRESS, K.STARTED, request=request)
    return item


def send(*, actor, assignment, request=None):
    """إرسال المسودة للمسؤول: تصير «مسندة»، ويبدأ وقتها، ويُبلَّغ المسؤولون (ومعها مراحلها)."""
    if not access.can_manage(actor, assignment, CREATE):
        raise PermissionDenied("إرسال المسودة لمنشئها.")
    with transaction.atomic():
        item = _lock(assignment)
        if item.status != S.DRAFT:
            raise ValidationError("أُرسلت هذه المهمة من قبل.", code="state")
        if not item.members.filter(role="ASSIGNEE").exists():
            raise ValidationError({"assignees": "اختر مسؤولاً واحداً على الأقل عن التنفيذ."})
        now = timezone.now()
        _status(item, actor, S.NEW, K.SENT, request=request, assigned_at=now)
        notify.event(item, K.CREATED, actor, key="created")
        for child in item.subtasks.select_for_update().filter(status=S.DRAFT):
            _status(child, actor, S.NEW, K.SENT, request=request, assigned_at=now)
            notify.event(child, K.CREATED, actor, key="created")
    return item


def hold(*, actor, assignment, reason, request=None):
    """إيقاف مؤقت بسبب مسجَّل (المسؤول أو المكلِّف). لا يوقف حساب الموعد: التأخير صفة زمنية مستقلة."""
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": "اذكر سبب التوقف."})
    with transaction.atomic():
        item = _lock(assignment)
        if not (access.is_assignee(actor, item) or access.can_manage(actor, item, CREATE)):
            raise PermissionDenied("الإيقاف للمسؤول عن التنفيذ أو المكلِّف.")
        if item.status not in Assignment.WORKING:
            raise ValidationError("لا تُوقف المهمة في هذه الحالة.", code="state")
        _status(item, actor, S.ON_HOLD, K.HELD, reason[:500], request=request, hold_reason=reason[:500])
    return item


def resume(*, actor, assignment, request=None):
    with transaction.atomic():
        item = _lock(assignment)
        if not (access.is_assignee(actor, item) or access.can_manage(actor, item, CREATE)):
            raise PermissionDenied("الاستئناف للمسؤول عن التنفيذ أو المكلِّف.")
        if item.status != S.ON_HOLD:
            raise ValidationError("المهمة ليست متوقفة.", code="state")
        _status(item, actor, S.IN_PROGRESS, K.RESUMED, request=request, hold_reason="")
    return item


def progress(*, actor, assignment, percent, note="", request=None):
    try:
        percent = int(percent)
    except (TypeError, ValueError):
        raise ValidationError({"progress": "نسبة غير صالحة."}) from None
    if not 0 <= percent <= 100:
        raise ValidationError({"progress": "النسبة بين 0 و100."})
    with transaction.atomic():
        item = _lock(assignment)
        if not access.is_assignee(actor, item):
            raise PermissionDenied("تحديث الإنجاز للمسؤول عن التنفيذ.")
        _stage_ready(item)
        if item.status not in Assignment.WORKING:
            raise ValidationError("لا يُحدَّث الإنجاز في هذه الحالة.", code="state")
        old = item.progress
        if item.status != S.IN_PROGRESS:
            _status(item, actor, S.IN_PROGRESS, K.STARTED, request=request)
        item.progress = percent
        item.save(update_fields=["progress", "updated_at"])
        _event(item, actor, K.PROGRESS, (note or "").strip(), old=old, new=percent)
    return item


def submit(*, actor, assignment, note="", request=None):
    """تسليم الإنجاز بملخص (وبمستند إن تطلّبه النوع): للمراجعة إن احتاجها النوع، وإلا يُغلق مباشرة.
    لا يُسلَّم وفيه مهام فرعية مفتوحة. كل تسليم يبقى في السجل ولو أُرجع بعده."""
    note = (note or "").strip()
    with transaction.atomic():
        item = _lock(assignment)
        if not access.is_assignee(actor, item):
            raise PermissionDenied("التسليم للمسؤول عن التنفيذ.")
        if item.status not in Assignment.WORKING:
            raise ValidationError("لا يُسلَّم التكليف في هذه الحالة.", code="state")
        if item.subtasks.filter(status__in=Assignment.OPEN).exists():
            raise ValidationError("أنجز المهام الفرعية أولاً.", code="open_subtasks")
        _stage_ready(item)
        if item.kind != Assignment.Kind.PERSONAL and not note:
            raise ValidationError({"note": "اكتب ملخص ما أنجزته."})
        if item.assignment_type_id and item.assignment_type.requires_attachment:
            assignees = item.members.filter(role="ASSIGNEE").values("user_id")
            since = item.events.filter(kind=K.RETURNED).order_by("-pk").values_list("created_at", flat=True).first()
            uploads = item.attachments.filter(uploaded_by__in=assignees)
            if since:
                uploads = uploads.filter(created_at__gt=since)
            if not uploads.exists():
                raise ValidationError({"files": "هذا النوع يتطلب إرفاق المستند المطلوب قبل التسليم."}, code="attachment_required")
        now = timezone.now()
        # المهمة الشخصية لا تحتاج اعتماداً إدارياً؛ وغيرها حسب سياسة النوع.
        review = False if item.kind == Assignment.Kind.PERSONAL else (
            item.assignment_type.requires_review if item.assignment_type_id else True)
        if review:
            _build_chain(item)
            _status(item, actor, S.IN_REVIEW, K.SUBMITTED, note, request=request, submitted_at=now, progress=100)
        else:
            # إغلاق مباشر بقاعدة النوع، مع بقاء سجل التنفيذ كاملاً.
            _status(item, actor, S.DONE, K.COMPLETED, note, request=request, submitted_at=now, completed_at=now, progress=100)
    return item


def approve(*, actor, assignment, note="", request=None):
    with transaction.atomic():
        item = _lock(assignment)
        if not access.can_review(actor, item):
            raise PermissionDenied("الاعتماد للمراجع.")
        if item.status != S.IN_REVIEW:
            raise ValidationError("التكليف ليس بانتظار المراجعة.", code="state")
        step = access.current_approval(item)
        if step is not None:
            step.status, step.decided_at, step.note = AssignmentApproval.Status.APPROVED, timezone.now(), (note or "").strip()
            step.save(update_fields=["status", "decided_at", "note", "updated_at"])
            following = access.current_approval(item)
            if following is not None:
                # مستوى اعتمد، والذي يليه يُبلَّغ؛ تبقى المهمة بانتظار المراجعة.
                row = _event(item, actor, K.ENDORSED, (note or "").strip(), level=step.level, next=following.user_id)
                record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                             changes={"event": "approval_level", "level": step.level})
                notify.next_approver(item, following.user_id, actor, key=f"approval:{row.pk}")
                return item
        _status(item, actor, S.DONE, K.APPROVED, (note or "").strip(), request=request, completed_at=timezone.now())
    return item


def send_back(*, actor, assignment, note, request=None):
    note = (note or "").strip()
    if not note:
        raise ValidationError({"note": "اكتب ما يجب تعديله."})
    with transaction.atomic():
        item = _lock(assignment)
        if not access.can_review(actor, item):
            raise PermissionDenied("الإرجاع للمراجع.")
        if item.status != S.IN_REVIEW:
            raise ValidationError("التكليف ليس بانتظار المراجعة.", code="state")
        step = access.current_approval(item)
        if step is not None:
            # الإرجاع من أي مستوى يُنهي السلسلة؛ التسليم التالي يبدأ سلسلة جديدة من الأول.
            step.status, step.decided_at, step.note = AssignmentApproval.Status.RETURNED, timezone.now(), note[:2000]
            step.save(update_fields=["status", "decided_at", "note", "updated_at"])
            item.approvals.filter(round=step.round, status="PENDING").update(status=AssignmentApproval.Status.SKIPPED)
        _status(item, actor, S.RETURNED, K.RETURNED, note[:2000], request=request)
    return item


def cancel(*, actor, assignment, reason, request=None):
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": "سبب الإلغاء مطلوب."})
    if not access.can_manage(actor, assignment, CANCEL):
        raise PermissionDenied("الإلغاء لمكلِّف المهمة أو لمن يملك صلاحية الإلغاء على وحدته.")
    with transaction.atomic():
        item = _lock(assignment)
        if not item.is_open and item.status != S.DRAFT:
            raise ValidationError("التكليف منتهٍ أصلاً.", code="closed")
        _status(item, actor, S.CANCELLED, K.CANCELLED, reason[:500], request=request,
                cancelled_at=timezone.now(), cancel_reason=reason[:500], hold_reason="")
        # المهام الفرعية المفتوحة تُلغى معها.
        for child in item.subtasks.select_for_update().filter(status__in=(*Assignment.OPEN, S.DRAFT)):
            _status(child, actor, S.CANCELLED, K.CANCELLED, reason[:500], request=request,
                    cancelled_at=timezone.now(), cancel_reason=f"أُلغيت المهمة الأم: {reason}"[:500], hold_reason="")
    return item


# --- التعليقات والمرفقات ---

def _can_see(actor, item):
    return access.visible(actor, VIEW).filter(pk=item.pk).exists()


def comment(*, actor, assignment, text, request=None):
    text = (text or "").strip()
    if not text:
        raise ValidationError({"text": "التعليق فارغ."})
    if not _can_see(actor, assignment):
        raise PermissionDenied("لا تملك الاطلاع على هذا التكليف.")
    return _event(assignment, actor, K.COMMENT, text[:4000])


def _attach(item, upload, actor):
    content_type = files.inspect(upload)
    digest = hashlib.sha256()
    for chunk in upload.chunks():
        digest.update(chunk)
    upload.seek(0)
    sha = digest.hexdigest()
    if AssignmentAttachment.objects.filter(assignment=item, sha256=sha).exists():
        raise ValidationError({"files": f"«{upload.name}» مرفق بهذا التكليف أصلاً."})
    row = AssignmentAttachment(assignment=item, original_name=(upload.name or "")[:255], content_type=content_type,
                               size=upload.size, sha256=sha, uploaded_by=actor)
    row.file.save(f"x{(upload.name or '')[-10:]}", upload, save=False)
    try:
        with transaction.atomic():
            row.save()
    except IntegrityError:
        raise ValidationError({"files": f"«{upload.name}» مرفق بهذا التكليف أصلاً."}) from None
    return row


def add_attachments(*, actor, assignment, uploads, request=None):
    uploads = list(uploads)
    if not uploads:
        raise ValidationError({"files": "اختر ملفاً."})
    item = Assignment.objects.select_related("created_by").get(pk=assignment.pk)
    if not (access.is_creator(actor, item) or access.is_assignee(actor, item) or access.can_review(actor, item)):
        raise PermissionDenied("المرفقات للمكلِّف والمسؤولين والمراجع.")
    with transaction.atomic():
        item = _lock(assignment)
        if item.attachments.count() + len(uploads) > MAX_ATTACHMENTS:
            raise ValidationError({"files": f"الحد الأعلى {MAX_ATTACHMENTS} مرفقات."})
        rows = [_attach(item, upload, actor) for upload in uploads]
        _event(item, actor, K.ATTACHMENT, ", ".join(row.original_name for row in rows))
        record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                     changes={"attachments_added": [row.original_name for row in rows]})
    return rows


def open_attachment(*, actor, attachment, request=None):
    if not _can_see(actor, attachment.assignment):
        return None
    record_event(AuditLog.Action.READ, actor=actor, target=attachment.assignment, request=request,
                 changes={"event": "assignment_attachment_downloaded", "attachment": attachment.pk})
    return attachment.file.open("rb")


# --- الأنواع ---

def save_type(*, actor, values, type_id=None, request=None):
    access.require_global(actor, MANAGE_TYPES, request=request)
    names = ("code", "name_ar", "name_en", "category", "requires_review", "requires_attachment", "approval_levels", "sort_order",
             "is_active")
    with transaction.atomic():
        row = AssignmentType.objects.select_for_update().get(pk=type_id) if type_id else AssignmentType()
        before = {name: getattr(row, name) for name in names} if type_id else {}
        for name in names:
            if name in values:
                setattr(row, name, values[name].strip() if isinstance(values[name], str) else values[name])
        if type_id and "code" in values and values["code"] != before["code"] and row.assignments.exists():
            raise ValidationError({"code": "رمز النوع لا يتغير بعد استخدامه."})
        row.full_clean()
        row.save()
        after = {name: getattr(row, name) for name in names}
        after["category"] = row.category_id
        before["category"] = getattr(before.get("category"), "pk", None) if type_id else None
        changes = after if not type_id else {k: {"old": before[k], "new": v} for k, v in after.items() if before[k] != v}
        record_event(AuditLog.Action.UPDATE if type_id else AuditLog.Action.CREATE, actor=actor, target=row, request=request,
                     changes=changes)
    return row


def save_category(*, actor, values, category_id=None, request=None):
    """تبويب جديد أو تعديل اسمه وترتيبه وحالته. التعطيل يخفي التبويب ولا يمس الأنواع."""
    from .models import AssignmentCategory

    access.require_global(actor, MANAGE_TYPES, request=request)
    names = ("code", "name_ar", "name_en", "sort_order", "is_active")
    with transaction.atomic():
        row = AssignmentCategory.objects.select_for_update().get(pk=category_id) if category_id else AssignmentCategory()
        before = {name: getattr(row, name) for name in names} if category_id else {}
        for name in names:
            if name in values:
                setattr(row, name, values[name].strip() if isinstance(values[name], str) else values[name])
        row.full_clean()
        row.save()
        after = {name: getattr(row, name) for name in names}
        changes = after if not category_id else {k: {"old": before[k], "new": v} for k, v in after.items() if before[k] != v}
        record_event(AuditLog.Action.UPDATE if category_id else AuditLog.Action.CREATE, actor=actor, target=row, request=request,
                     changes=changes)
    return row


# --- تأكيد الاستلام وطلب التمديد ---

def acknowledged_ids(item):
    """من أكّد استلام التكليف من المسؤولين (بعد آخر إسناد له)."""
    seen = {}
    for event in item.events.filter(kind__in=[K.ACKNOWLEDGED, K.REASSIGNED]).order_by("pk"):
        if event.kind == K.ACKNOWLEDGED:
            seen[event.actor_id] = event.created_at
        else:
            for user_id in event.data.get("added", []):
                seen.pop(user_id, None)
    return seen


def acknowledge(*, actor, assignment, request=None):
    with transaction.atomic():
        item = _lock(assignment)
        if not access.is_assignee(actor, item):
            raise PermissionDenied("تأكيد الاستلام للمسؤول عن التنفيذ.")
        if not item.is_open:
            raise ValidationError("التكليف منتهٍ.", code="closed")
        if actor.pk in acknowledged_ids(item):
            raise ValidationError("أكّدت الاستلام من قبل.", code="already")
        if item.status == S.NEW:
            _status(item, actor, S.ACKNOWLEDGED, K.ACKNOWLEDGED, request=request)
        else:
            _event(item, actor, K.ACKNOWLEDGED)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request, changes={"event": "acknowledged"})
    return item


def pending_extension(item):
    """آخر طلب تمديد لم يُقرَّر بعد، أو None."""
    last = item.events.filter(kind__in=[K.EXT_REQUEST, K.EXT_APPROVED, K.EXT_REJECTED]).order_by("-pk").first()
    return last if last is not None and last.kind == K.EXT_REQUEST else None


def request_extension(*, actor, assignment, due_date, reason, request=None):
    import datetime

    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": "اذكر سبب طلب التمديد."})
    try:
        wanted = due_date if isinstance(due_date, datetime.date) else datetime.date.fromisoformat(str(due_date))
    except ValueError:
        raise ValidationError({"due_date": "تاريخ غير صالح."}) from None
    with transaction.atomic():
        item = _lock(assignment)
        if not access.is_assignee(actor, item):
            raise PermissionDenied("طلب التمديد للمسؤول عن التنفيذ.")
        if item.status not in (*Assignment.WORKING, S.ON_HOLD):
            raise ValidationError("لا يُطلب التمديد في هذه الحالة.", code="state")
        if pending_extension(item) is not None:
            raise ValidationError("يوجد طلب تمديد لم يُقرَّر بعد.", code="pending")
        if item.due_date and wanted <= item.due_date:
            raise ValidationError({"due_date": "اختر موعداً بعد الموعد الحالي."})
        if wanted < timezone.localdate():
            raise ValidationError({"due_date": "الموعد المطلوب في الماضي."})
        _within_parent(item, wanted)
        row = _event(item, actor, K.EXT_REQUEST, reason[:1000], old=str(item.due_date) if item.due_date else None, new=str(wanted))
        record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                     changes={"event": "extension_requested", "due_date": {"old": str(item.due_date), "new": str(wanted)}})
        notify.extension(item, K.EXT_REQUEST, actor, reason, key=f"ext-request:{row.pk}")
    return item


def decide_extension(*, actor, assignment, approve, note="", request=None):
    import datetime

    note = (note or "").strip()
    if not approve and not note:
        raise ValidationError({"note": "اذكر سبب رفض التمديد."})
    if not access.can_manage(actor, assignment, CREATE):
        raise PermissionDenied("قرار التمديد لمكلِّف المهمة أو لمن يملك صلاحية التكليف على وحدته.")
    with transaction.atomic():
        item = _lock(assignment)
        pending = pending_extension(item)
        if pending is None:
            raise ValidationError("لا يوجد طلب تمديد معلّق.", code="none")
        if not item.is_open:
            raise ValidationError("التكليف منتهٍ.", code="closed")
        if approve:
            old = item.due_date
            item.due_date = datetime.date.fromisoformat(pending.data["new"])
            _within_parent(item, item.due_date)
            item.full_clean(exclude=["unit", "created_by", "assignment_type", "reviewer", "parent"])
            item.save(update_fields=["due_date", "updated_at"])
            row = _event(item, actor, K.EXT_APPROVED, note[:1000], old=str(old) if old else None, new=str(item.due_date))
            record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                         changes={"due_date": {"old": str(old), "new": str(item.due_date)}, "event": "extension_approved"})
        else:
            row = _event(item, actor, K.EXT_REJECTED, note[:1000], requested=pending.data.get("new"))
            record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                         changes={"event": "extension_rejected", "note": note})
        notify.extension(item, row.kind, actor, note, key=f"ext-decision:{row.pk}")
    return item


def effective_progress(item):
    """التقدم: من الخطوات المنجزة إن كان للمهمة مهام فرعية أو مراحل، وإلا ما أبلغ عنه المسؤول. لا تقدير آلي."""
    done = getattr(item, "done_steps", None)
    total = getattr(item, "live_steps", None)
    if total is None:
        steps = item.subtasks.exclude(status=S.CANCELLED)
        total, done = steps.count(), steps.filter(status=S.DONE).count()
    if total:
        return round(done * 100 / total), "steps"
    return (100 if item.status == S.DONE else item.progress), "reported"


# --- الإعدادات ---

SETTING_FIELDS = ("reminder_days_before", "notify_on_due_day", "notify_creator_when_late", "escalation_enabled",
                  "escalate_after_days", "escalation_min_priority", "exclude_hold_from_delay")


def save_settings(*, actor, values, request=None):
    """إعدادات التنبيه والتصعيد (نطاق عام). تغيير سياسة التوقف يعيد حساب الموعد المحتسب للمفتوحة."""
    access.require_global(actor, MANAGE_TYPES, request=request)
    with transaction.atomic():
        row = AssignmentSettings.objects.select_for_update().order_by("pk").first() or AssignmentSettings()
        before = {name: getattr(row, name) for name in SETTING_FIELDS}
        for name in SETTING_FIELDS:
            if name in values:
                setattr(row, name, values[name])
        row.full_clean()
        row.save()
        changes = {name: {"old": before[name], "new": getattr(row, name)} for name in SETTING_FIELDS if before[name] != getattr(row, name)}
        if changes:
            record_event(AuditLog.Action.UPDATE, actor=actor, target=row, request=request, changes=changes)
        if "exclude_hold_from_delay" in changes:
            for item in Assignment.objects.select_for_update().filter(status__in=Assignment.OPEN, paused_seconds__gt=0):
                item.save(update_fields=["effective_due"])
    return row


def extensions(item):
    """التمديدات السابقة بأسبابها وقراراتها، بالترتيب."""
    rows, pending = [], {}
    for event in item.events.filter(kind__in=[K.EXT_REQUEST, K.EXT_APPROVED, K.EXT_REJECTED]).select_related("actor__profile").order_by("pk"):
        if event.kind == K.EXT_REQUEST:
            pending = {"requested_at": event.created_at, "by": event.actor, "reason": event.note, "from": event.data.get("old"),
                       "to": event.data.get("new"), "status": "PENDING", "decided_by": None, "decided_at": None, "note": ""}
            rows.append(pending)
        elif pending:
            pending.update(status="APPROVED" if event.kind == K.EXT_APPROVED else "REJECTED", decided_by=event.actor,
                           decided_at=event.created_at, note=event.note)
            pending = {}
    return rows


# --- طلب التوضيح ---

def pending_clarification(item):
    """آخر طلب توضيح لم يُجب عنه (ولم يُعَد التسليم بعده)، أو None."""
    last = item.events.filter(kind__in=[K.CLARIFY_ASK, K.CLARIFY_ANS, K.SUBMITTED, K.RETURNED, K.APPROVED]).order_by("-pk").first()
    return last if last is not None and last.kind == K.CLARIFY_ASK else None


def clarify(*, actor, assignment, question, request=None):
    """المراجع يطلب توضيحاً إضافياً دون إرجاع: تبقى المهمة بانتظار المراجعة حتى يجيب المسؤول."""
    question = (question or "").strip()
    if not question:
        raise ValidationError({"note": "اكتب ما تحتاج توضيحه."})
    with transaction.atomic():
        item = _lock(assignment)
        if not access.can_review(actor, item):
            raise PermissionDenied("طلب التوضيح للمراجع.")
        if item.status != S.IN_REVIEW:
            raise ValidationError("التكليف ليس بانتظار المراجعة.", code="state")
        if pending_clarification(item) is not None:
            raise ValidationError("يوجد طلب توضيح لم يُجب عنه بعد.", code="pending")
        row = _event(item, actor, K.CLARIFY_ASK, question[:2000])
        record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request, changes={"event": "clarification_requested"})
        notify.clarification(item, K.CLARIFY_ASK, actor, question, key=f"clarify:{row.pk}")
    return item


def answer_clarification(*, actor, assignment, text, request=None):
    text = (text or "").strip()
    if not text:
        raise ValidationError({"note": "اكتب التوضيح."})
    with transaction.atomic():
        item = _lock(assignment)
        if not access.is_assignee(actor, item):
            raise PermissionDenied("التوضيح للمسؤول عن التنفيذ.")
        if pending_clarification(item) is None:
            raise ValidationError("لا يوجد طلب توضيح معلّق.", code="none")
        row = _event(item, actor, K.CLARIFY_ANS, text[:4000])
        record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request, changes={"event": "clarification_answered"})
        notify.clarification(item, K.CLARIFY_ANS, actor, text, key=f"clarify-answer:{row.pk}")
    return item


def submissions(item):
    """كل تسليم بملخصه ونتيجته (قُبل، أُرجع، أُغلق، أو بانتظار القرار) — لا يضيع تسليم سابق بالإرجاع."""
    rows, current = [], None
    for event in item.events.filter(kind__in=[K.SUBMITTED, K.COMPLETED, K.RETURNED, K.APPROVED, K.CLARIFY_ASK, K.CLARIFY_ANS]
                                    ).select_related("actor__profile").order_by("pk"):
        if event.kind in (K.SUBMITTED, K.COMPLETED):
            current = {"at": event.created_at, "by": event.actor, "summary": event.note,
                       "outcome": "COMPLETED" if event.kind == K.COMPLETED else "PENDING", "decided_at": None, "decided_by": None,
                       "decision_note": "", "clarifications": []}
            rows.append(current)
        elif current is not None and event.kind in (K.CLARIFY_ASK, K.CLARIFY_ANS):
            current["clarifications"].append({"kind": event.kind, "at": event.created_at, "by": event.actor, "text": event.note})
        elif current is not None and current["outcome"] == "PENDING":
            current.update(outcome="APPROVED" if event.kind == K.APPROVED else "RETURNED", decided_at=event.created_at,
                           decided_by=event.actor, decision_note=event.note)
    return rows


def blocking_stage(item, stages=None):
    """أين تقف المهمة المرحلية: أول مرحلة غير منجزة، ومسؤولها، وهل تأخرت — بدل «متوقفة» بلا تفسير."""
    stages = stages if stages is not None else list(item.subtasks.filter(stage_order__isnull=False).prefetch_related("members__user__profile"))
    for stage in sorted((row for row in stages if row.stage_order), key=lambda row: row.stage_order):
        if stage.status not in (S.DONE, S.CANCELLED):
            lead = next((member.user for member in stage.members.all() if member.is_lead), None)
            return {"id": stage.pk, "order": stage.stage_order, "title": stage.title, "status": stage.status, "lead": lead,
                    "timing": stage.timing, "overdue": stage.overdue, "due_date": stage.due_date}
    return None


# --- سلسلة الاعتماد حسب التسلسل الإداري ---

def approval_chain(item):
    """رؤساء الوحدات صعوداً بعدد مستويات النوع: رئيس الوحدة، ثم الأعلى، ثم الأعلى… يُتخطى المسؤول عن التنفيذ والمكرر،
    وتُتخطى الوحدة بلا رئيس محدد (يصعد إلى التي فوقها). القائمة [(مستخدم، وحدة)]."""
    levels = item.assignment_type.approval_levels if item.assignment_type_id else 0
    if not levels or item.kind == Assignment.Kind.PERSONAL:
        return []
    skip = set(item.members.filter(role="ASSIGNEE").values_list("user_id", flat=True))
    chain, seen, unit = [], set(), item.unit
    while unit is not None and len(chain) < levels:
        heads = [user for user in access.unit_heads(unit) if user.pk not in skip and user.pk not in seen]
        if heads:
            chain.append((heads[0], unit))
            seen.add(heads[0].pk)
        unit = unit.parent
    return chain


def _build_chain(item):
    chain = approval_chain(item)
    if not chain:
        return
    number = item.events.filter(kind=K.SUBMITTED).count() + 1
    AssignmentApproval.objects.bulk_create([
        AssignmentApproval(assignment=item, round=number, level=level, user=user, unit=unit)
        for level, (user, unit) in enumerate(chain, start=1)
    ])


# --- إعادة الإسناد بسبب موثّق ---

def reassign(*, actor, assignment, from_user, to_user, reason, request=None):
    """نقل مسؤولية مسؤول (إجازة، انتقال…) إلى غيره: للمكلِّف أو المخوّل على الوحدة، بسبب إلزامي.
    يحتفظ المسؤول الجديد بدور سابقه (رئيسي أو مشارك) وجزئه وموعده، ويُبلَّغ ويؤكد الاستلام من جديد."""
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": "اذكر سبب إعادة الإسناد."})
    if not access.can_manage(actor, assignment, CREATE):
        raise PermissionDenied("إعادة الإسناد لمكلِّف المهمة أو لمن يملك صلاحية التكليف على وحدته.")
    target = _users([to_user], "to_user")[0]
    access.may_create(actor, assignment.unit, [target], CREATE, request=request)
    with transaction.atomic():
        item = _lock(assignment)
        if not item.is_open:
            raise ValidationError("التكليف منتهٍ.", code="closed")
        member = item.members.filter(user_id=from_user, role="ASSIGNEE").first()
        if member is None:
            raise ValidationError({"from_user": "هذا الشخص ليس مسؤولاً عن هذه المهمة."})
        if item.members.filter(user=target).exists():
            raise ValidationError({"to_user": "الشخص المختار عضو في المهمة أصلاً."})
        member.user = target
        member.save(update_fields=["user", "updated_at"])
        row = _event(item, actor, K.REASSIGNED, reason[:1000], added=[target.pk], removed=[int(from_user)])
        record_event(AuditLog.Action.UPDATE, actor=actor, target=item, request=request,
                     changes={"event": "reassigned", "from": int(from_user), "to": target.pk, "reason": reason[:1000]})
        notify.reassigned(item, [target.pk], actor, key=f"reassigned:{row.pk}")
    return item


# --- القوالب ---

TEMPLATE_FIELDS = ("code", "name_ar", "name_en", "title", "description", "priority", "duration_days", "estimated_hours", "steps", "is_active")


def _clean_steps(steps):
    cleaned = []
    for row in steps or []:
        title = str((row or {}).get("title") or "").strip()
        if not title:
            continue
        try:
            days = int(row.get("days") or 0)
        except (TypeError, ValueError):
            raise ValidationError({"steps": "مدة خطوة غير صالحة."}) from None
        if days < 0 or days > 365:
            raise ValidationError({"steps": "مدة الخطوة بين 0 و365 يوماً."})
        cleaned.append({"title": title[:300], "days": days})
    return cleaned


def save_template(*, actor, values, template_id=None, request=None):
    access.require_global(actor, MANAGE_TYPES, request=request)
    with transaction.atomic():
        row = AssignmentTemplate.objects.select_for_update().get(pk=template_id) if template_id else AssignmentTemplate()
        for name in TEMPLATE_FIELDS:
            if name in values:
                value = values[name]
                setattr(row, name, _clean_steps(value) if name == "steps" else value.strip() if isinstance(value, str) else value)
        if "assignment_type" in values:
            row.assignment_type = values["assignment_type"]
        row.full_clean()
        row.save()
        record_event(AuditLog.Action.UPDATE if template_id else AuditLog.Action.CREATE, actor=actor, target=row, request=request,
                     changes={name: str(getattr(row, name)) for name in ("code", "name_ar", "title", "duration_days")})
    return row


def from_template(template, values, stages, start=None):
    """القيم الافتراضية من القالب، وما يُدخله المستخدم يغلبها. الخطوات تصير مراحل إن لم يحدد مراحل بنفسه."""
    import datetime

    merged = {"title": template.title, "description": template.description, "priority": template.priority,
              "assignment_type": template.assignment_type, "estimated_hours": template.estimated_hours}
    merged.update({key: value for key, value in values.items() if value not in (None, "")})
    if not values.get("due_date") and template.duration_days:
        merged["due_date"] = (start or timezone.localdate()) + datetime.timedelta(days=template.duration_days)
    return merged, (stages or [dict(step) for step in template.steps])


# --- المهام المتكررة ---

def _advance(day, frequency):
    import calendar
    import datetime

    if frequency == AssignmentRecurrence.Frequency.WEEKLY:
        return day + datetime.timedelta(days=7)
    if frequency == AssignmentRecurrence.Frequency.MONTHLY:
        month = day.month % 12 + 1
        year = day.year + (day.month == 12)
        return day.replace(year=year, month=month, day=min(day.day, calendar.monthrange(year, month)[1]))
    try:
        return day.replace(year=day.year + 1)
    except ValueError:  # 29 شباط
        return day.replace(year=day.year + 1, day=28)


def create_recurrence(*, actor, template, unit, assignees, frequency, start, ends_on=None, reviewer=None, request=None):
    if frequency not in AssignmentRecurrence.Frequency.values:
        raise ValidationError({"frequency": "اختر: أسبوعية، أو شهرية، أو سنوية."})
    if not template.is_active:
        raise ValidationError({"template": "هذا القالب معطَّل."})
    people = _users(assignees, "assignees")
    if not people:
        raise ValidationError({"assignees": "اختر مسؤولاً واحداً على الأقل."})
    access.may_create(actor, unit, people + ([reviewer] if reviewer else []), CREATE, request=request)
    row = AssignmentRecurrence(template=template, unit=unit, created_by=_profile(actor), assignee_ids=[user.pk for user in people],
                               reviewer=reviewer, frequency=frequency, next_run=start, ends_on=ends_on)
    row.full_clean()
    row.save()
    record_event(AuditLog.Action.CREATE, actor=actor, target=row, request=request,
                 changes={"template": template.code, "frequency": frequency, "next_run": str(start), "assignees": row.assignee_ids})
    return row


def toggle_recurrence(*, actor, recurrence, active, request=None):
    if not (access.superuser(actor) or recurrence.created_by.user_id == actor.pk):
        raise PermissionDenied("إيقاف المهمة المتكررة لمنشئها.")
    recurrence.is_active, recurrence.paused_reason = bool(active), "" if active else "أوقفها منشئها."
    recurrence.save(update_fields=["is_active", "paused_reason", "updated_at"])
    record_event(AuditLog.Action.UPDATE, actor=actor, target=recurrence, request=request, changes={"is_active": recurrence.is_active})
    return recurrence


def run_recurrences(today=None):
    """ينشئ تكليف كل دورة حان وقتها (نسخة مستقلة)، باسم منشئ القاعدة وصلاحياته اليوم. آمن للتكرار (مفتاح الدورة).
    إن فقد المنشئ صلاحيته أو صار المسؤول خارج نطاقه، تتوقف القاعدة بسبب مسجَّل بدل إنشاء ما لا يحق."""
    today = today or timezone.localdate()
    created = 0
    for rule in AssignmentRecurrence.objects.filter(is_active=True, next_run__lte=today).select_related("template", "unit", "created_by__user"):
        cycles = 0
        while rule.is_active and rule.next_run <= today and cycles < 3:
            if rule.ends_on and rule.next_run > rule.ends_on:
                rule.is_active, rule.paused_reason = False, "انتهت مدة التكرار."
                break
            key = rule.next_run.isoformat()
            if not Assignment.objects.filter(recurrence=rule, cycle_key=key).exists():
                values, stages = from_template(rule.template, {"unit": rule.unit, "reviewer": rule.reviewer}, [], start=rule.next_run)
                values["start_date"] = rule.next_run
                try:
                    with transaction.atomic():
                        item = create(actor=rule.created_by.user, values=values, assignees=rule.assignee_ids, stages=stages)
                        Assignment.objects.filter(pk__in=[item.pk, *item.subtasks.values_list("pk", flat=True)]).update(recurrence=rule)
                        Assignment.objects.filter(pk=item.pk).update(cycle_key=key)
                    created += 1
                except (PermissionDenied, ValidationError) as error:
                    rule.is_active = False
                    rule.paused_reason = f"أُوقفت تلقائياً: {'; '.join(getattr(error, 'messages', [str(error)]))}"[:300]
                    break
            rule.next_run = _advance(rule.next_run, rule.frequency)
            cycles += 1
        rule.save(update_fields=["next_run", "is_active", "paused_reason", "updated_at"])
    return created


# --- الربط بالمعاملات ---

def link(*, actor, assignment, kind, object_id, request=None):
    """يربط من يعمل على التكليف (المكلِّف، أو المسؤول، أو المخوّل) معاملةً يراها هو بصلاحيات تطبيقها."""
    from . import links

    if kind not in links.KINDS:
        raise ValidationError({"kind": "نوع ربط غير معروف."})
    if not (access.can_manage(actor, assignment, CREATE) or access.is_assignee(actor, assignment)):
        raise PermissionDenied("الربط للمكلِّف أو المسؤول عن التنفيذ.")
    target = links.find(actor, kind, object_id)
    if target is None:
        raise ValidationError({"object_id": "المعاملة غير موجودة أو لا تملك الاطلاع عليها."})
    row, created = AssignmentLink.objects.get_or_create(assignment=assignment, kind=kind, object_id=target.pk,
                                                        defaults={"created_by": actor})
    if created:
        record_event(AuditLog.Action.UPDATE, actor=actor, target=assignment, request=request,
                     changes={"event": "linked", "kind": kind, "object_id": target.pk})
    return row


def unlink(*, actor, assignment, link_id, request=None):
    if not (access.can_manage(actor, assignment, CREATE) or access.is_assignee(actor, assignment)):
        raise PermissionDenied("فك الربط للمكلِّف أو المسؤول عن التنفيذ.")
    row = AssignmentLink.objects.filter(pk=link_id, assignment=assignment).first()
    if row is None:
        raise ValidationError({"link": "الرابط غير موجود."})
    record_event(AuditLog.Action.UPDATE, actor=actor, target=assignment, request=request,
                 changes={"event": "unlinked", "kind": row.kind, "object_id": row.object_id})
    row.delete()


def linked(item, viewer):
    """الروابط كما يراها viewer: التفاصيل لمن يرى المعاملة فقط."""
    from . import links

    rows = []
    for row in item.links.order_by("pk"):
        target = links.find(viewer, row.kind, row.object_id)
        rows.append({"id": row.pk, **(links.describe(target, row.kind) if target is not None
                                        else {"kind": row.kind, "id_ref": None, "label": None, "url": None, "hidden": True}),
                     "link_id": row.pk})
    return rows


# --- المساعد: اقتراحات من سجل المهام المنجزة، والقرار للمستخدم ---

def suggest(*, actor, type_id=None, title="", unit_id=None):
    """يقترح المدة (وسيط مدة الإنجاز الفعلية لمهام منجزة مشابهة) وتقسيماً إلى خطوات (المراحل الأكثر استعمالاً قبلاً).
    إحصائي وشفاف: يذكر عدد المهام التي بُني عليها. لا يُنشئ ولا يغيّر شيئاً."""
    import statistics

    from django.db.models import Count

    pool = access.visible(actor, VIEW).filter(status=S.DONE, assigned_at__isnull=False, completed_at__isnull=False, parent__isnull=True)
    pool = pool.exclude(kind=Assignment.Kind.PERSONAL)
    basis, source = pool.none(), None
    if type_id:
        basis, source = pool.filter(assignment_type_id=type_id), "type"
    words = [word for word in (title or "").split() if len(word) > 2][:4]
    if not basis.exists() and words:
        condition = Q()
        for word in words:
            condition |= Q(title__icontains=word)
        basis, source = pool.filter(condition), "title"
    if not basis.exists() and unit_id:
        basis, source = pool.filter(unit_id=unit_id), "unit"
    durations = sorted(max((done - assigned).total_seconds() / 86400, 0) for assigned, done in basis.values_list("assigned_at", "completed_at")[:200])
    stages = (Assignment.objects.filter(parent__in=basis.values("pk"), stage_order__isnull=False)
              .values("stage_order", "title").annotate(n=Count("pk")).order_by("stage_order", "-n"))
    steps, seen = [], set()
    for row in stages:
        if row["stage_order"] in seen:
            continue
        seen.add(row["stage_order"])
        similar = Assignment.objects.filter(parent__in=basis.values("pk"), stage_order=row["stage_order"], title=row["title"],
                                            status=S.DONE, assigned_at__isnull=False, completed_at__isnull=False)
        days = [max((done - assigned).days, 1) for assigned, done in similar.values_list("assigned_at", "completed_at")[:50]]
        steps.append({"title": row["title"], "days": round(statistics.median(days)) if days else None, "used": row["n"]})
    return {
        "duration_days": round(statistics.median(durations)) if durations else None,
        "range_days": [round(durations[len(durations) // 4]), round(durations[(len(durations) * 3) // 4])] if len(durations) >= 4 else None,
        "basis": len(durations), "source": source if durations else None, "steps": steps[:10],
    }


def _within_parent(item, due, child=False):
    """موعد المهمة الفرعية أو المرحلة لا يتجاوز موعد المهمة الرئيسية؛ وإلا تبدو الرئيسية «ضمن الوقت» ومراحلها متأخرة.
    child=True: item هو الأم نفسها (عند إنشاء المراحل)."""
    parent = item if child else item.parent
    if parent is None or not parent.due_date or not due or due <= parent.due_date:
        return
    raise ValidationError({"due_date": f"الموعد ({due:%Y-%m-%d}) بعد موعد المهمة الرئيسية ({parent.due_date:%Y-%m-%d})؛ مدّد الرئيسية أولاً."},
                          code="beyond_parent")
