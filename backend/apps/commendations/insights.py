"""قراءات فوق الكتب: جمهور «كل الموظفين / موظفو وحدة»، والسجل الزمني الموحّد، والتأخر، والتقارير، وسجل الموظف.
لا كتابة هنا إلا ما تمرّره الخدمات؛ وكل قراءة داخل نطاق المستخدم (access.visible)."""

from django.contrib.contenttypes.models import ContentType
from django.core.exceptions import ValidationError
from django.db.models import Count, Q
from django.db.models.functions import ExtractYear
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.hr import access as hr_access
from apps.hr.services import staff
from apps.organisation.models import OrganisationUnit, UnitMembership
from apps.workflow.models import TaskStatus, WorkflowEvent, WorkflowInstance, WorkflowTask

from . import access
from .codes import REGISTER, VIEW, VIEW_REPORTS
from .models import Commendation, CommendationRecipient
from .workflow_subject import COMMENDATION

SPECIFIC, UNIT, ALL = "specific", "unit", "all"


# --- الجمهور: موظفون محددون، أو كل موظفي وحدة (وما تحتها)، أو كل الموظفين ---

def _subtree(unit_id):
    ids, frontier = {unit_id}, [unit_id]
    while frontier:
        frontier = list(OrganisationUnit.objects.filter(parent_id__in=frontier, is_active=True).values_list("pk", flat=True))
        ids.update(frontier)
    return ids


def audience(actor, *, scope, unit_id=None, include_subunits=False, user_ids=()):
    """معرّفات المستفيدين. «الكل» و«الوحدة» تُوسَّع هنا إلى أفراد (لقطة يوم التسجيل)، ضمن من يصل إليهم رمز التسجيل
    فقط؛ والخدمة تعيد فحص كل مستفيد. فلا يُضاف موظف خارج نطاق المسجِّل أبداً."""
    if scope in (None, "", SPECIFIC):
        return list(user_ids)
    people = staff().filter(is_active=True)
    if not access.superuser(actor):
        people = people.filter(hr_access.people_q(actor, REGISTER))
    if scope == UNIT:
        if not unit_id:
            raise ValidationError({"recipient_unit": "اختر الوحدة."})
        units = _subtree(unit_id) if include_subunits else {unit_id}
        today = timezone.localdate()
        members = UnitMembership.objects.filter(
            Q(end_date__isnull=True) | Q(end_date__gte=today), organisation_unit_id__in=units, is_active=True, start_date__lte=today,
        ).values("profile__user_id")
        people = people.filter(pk__in=members)
    elif scope != ALL:
        raise ValidationError({"recipient_scope": "اختر: موظفون محددون، أو موظفو وحدة، أو كل الموظفين."})
    ids = list(people.values_list("pk", flat=True))
    if not ids:
        raise ValidationError({"recipients": "لا يوجد موظفون فعّالون ضمن هذا الاختيار ونطاق صلاحيتك."})
    return ids


# --- التأخر والسجل الزمني ---

def live_tasks(items):
    """المهمة الحية (غير البداية) لكل كتاب قيد التدقيق: عند من الآن، وموعد الرد، وهل تأخر."""
    ids = [item.pk for item in items if item.state == Commendation.State.IN_REVIEW]
    if not ids:
        return {}
    now, found = timezone.now(), {}
    tasks = WorkflowTask.objects.filter(
        instance__subject_type=COMMENDATION.key, instance__subject_id__in=ids, instance__status="ACTIVE",
        status__in=[TaskStatus.OPEN, TaskStatus.BLOCKED],
    ).exclude(step__step_type="START").select_related("instance", "step").order_by("pk")
    for task in tasks:
        found.setdefault(task.instance.subject_id, {
            "step": {"name_en": task.step.name_en, "name_ar": task.step.name_ar}, "status": task.status,
            "position": task.assigned_position_name, "unit": task.assigned_unit_name, "due_at": task.due_at,
            "overdue": bool(task.due_at and task.due_at < now), "since": task.opened_at,
        })
    return found


def overdue_q():
    """كتب قيد التدقيق تجاوزت مهمتها الحية موعد الرد."""
    late = WorkflowTask.objects.filter(
        instance__subject_type=COMMENDATION.key, instance__status="ACTIVE", status=TaskStatus.OPEN, due_at__lt=timezone.now(),
    ).values("instance__subject_id")
    return Q(state=Commendation.State.IN_REVIEW, pk__in=late)


def _name(user):
    if user is None:
        return None
    profile = getattr(user, "profile", None)
    return profile.name if profile is not None else user.username


def timeline(item):
    """سجل واحد مرتب زمنياً: أحداث السجل (التسجيل، التعديل، الإقرار، الإلغاء، التصحيح) من التدقيق، وأحداث المسار
    (التقديم، الوصول، الاعتماد، الإرجاع، الرفض، السحب، الإحالة) من محرك سير العمل، مع الفاعل والسبب."""
    rows = []
    kind = ContentType.objects.get_for_model(Commendation)
    for log in AuditLog.objects.filter(target_content_type=kind, target_object_id=item.pk).exclude(
            action__in=[AuditLog.Action.READ, AuditLog.Action.AUTHZ_DECISION]).select_related("actor__profile").order_by("pk"):
        changes = log.changes or {}
        if log.action == AuditLog.Action.CREATE:
            code, note = ("corrected_from" if changes.get("supersedes") else "registered"), changes.get("duplicate_note") or ""
        elif "cancel_reason" in changes:
            code, note = "cancelled", changes.get("cancel_reason") or ""
        elif "state" in changes:
            code, note = f"state:{changes['state'].get('new')}", ""
            if changes.get("workflow_run") and changes["state"].get("new") == "IN_REVIEW":
                code = "submitted"
        elif "duplicate_acknowledged" in changes:
            code, note = "acknowledged", (changes["duplicate_acknowledged"] or {}).get("note", "") if isinstance(changes["duplicate_acknowledged"], dict) else ""
        else:
            code, note = "edited", ", ".join(sorted(changes))
        diff = [{"field": name, "old": value.get("old"), "new": value.get("new")}
                for name, value in sorted(changes.items()) if isinstance(value, dict) and "old" in value and name != "state"]
        rows.append({"at": log.created_at, "actor": _name(log.actor), "source": "record", "code": code, "note": note, "changes": diff})
    runs = WorkflowInstance.objects.filter(subject_type=COMMENDATION.key, subject_id=item.pk).values("pk")
    for event in WorkflowEvent.objects.filter(instance__in=runs).select_related("actor__profile", "to_step").order_by("created_at", "pk"):
        if event.event_type in ("STARTED", "TASK_CANCELLED"):
            continue
        code = f"action:{event.action}" if event.action else f"event:{event.event_type}"
        step = {"name_en": event.to_step.name_en, "name_ar": event.to_step.name_ar} if event.to_step else None
        rows.append({"at": event.created_at, "actor": _name(event.actor), "source": "workflow", "code": code,
                     "note": event.comment, "step": step})
    rows.sort(key=lambda row: row["at"])
    return rows


# --- التقارير ---

def report_rows(actor, params):
    """الكتب في نطاق المستخدم مع مرشحات التقرير. الافتراضي: المعتمدة فقط."""
    rows = access.visible(actor, VIEW_REPORTS)
    state = params.get("state") or Commendation.State.APPROVED
    if state != "all":
        rows = rows.filter(state=state)
    if params.get("year", "").isdigit():
        rows = rows.filter(letter_date__year=int(params["year"]))
    if params.get("kind", "").isdigit():
        rows = rows.filter(kind_id=int(params["kind"]))
    issuer = params.get("issuer", "")
    if issuer.startswith(("U:", "P:")):
        rows = rows.filter(issuer_key=issuer)
    if params.get("unit", "").isdigit():
        rows = rows.filter(recipients__unit_at_issue_id=int(params["unit"])).distinct()
    if params.get("employee", "").isdigit():
        rows = rows.filter(recipients__user_id=int(params["employee"])).distinct()
    return rows


def report(actor, params):
    letters = report_rows(actor, params)
    ids = letters.values("pk")
    recipients = CommendationRecipient.objects.filter(commendation__in=ids)
    by_year = list(letters.order_by().annotate(year=ExtractYear("letter_date")).values("year").annotate(count=Count("pk", distinct=True)).order_by("year"))
    by_kind = list(letters.order_by().values("kind_id", "kind__name_ar", "kind__name_en").annotate(count=Count("pk", distinct=True)).order_by("-count"))
    by_issuer = list(letters.order_by().values("issuer_key", "issuer_unit__name_ar", "issuer_unit__name_en", "issuer_party__name_ar",
                                               "issuer_party__name_en").annotate(count=Count("pk", distinct=True)).order_by("-count"))
    by_unit = list(recipients.order_by().values("unit_at_issue_id", "unit_at_issue__name_ar", "unit_at_issue__name_en")
                   .annotate(count=Count("pk")).order_by("-count"))
    by_employee = list(recipients.order_by().values("user_id", "user__profile__display_name", "user__username", "user__employee_number")
                       .annotate(count=Count("commendation", distinct=True)).order_by("-count")[:20])
    named = lambda ar, en: {"name_ar": ar, "name_en": en}  # noqa: E731
    return {
        "totals": {"letters": letters.count(), "recipients": recipients.count(), "employees": recipients.values("user_id").distinct().count()},
        "by_year": [{"year": row["year"], "count": row["count"]} for row in by_year],
        "by_kind": [{"id": row["kind_id"], **named(row["kind__name_ar"], row["kind__name_en"]), "count": row["count"]} for row in by_kind],
        "by_issuer": [{"key": row["issuer_key"], **(named(row["issuer_unit__name_ar"], row["issuer_unit__name_en"]) if row["issuer_key"].startswith("U:")
                                                      else named(row["issuer_party__name_ar"], row["issuer_party__name_en"])), "count": row["count"]}
                      for row in by_issuer],
        "by_unit": [{"id": row["unit_at_issue_id"], **named(row["unit_at_issue__name_ar"], row["unit_at_issue__name_en"]), "count": row["count"]}
                    for row in by_unit],
        "by_employee": [{"id": row["user_id"], "name": row["user__profile__display_name"] or row["user__username"],
                         "employee_number": row["user__employee_number"], "count": row["count"]} for row in by_employee],
        "years": sorted({row["year"] for row in access.visible(actor, VIEW_REPORTS).annotate(year=ExtractYear("letter_date")).values("year")}),
    }


EXPORT_HEADERS = ["رقم السجل", "الرقم الداخلي", "رقم الكتاب", "تاريخ الكتاب", "النوع", "الجهة المانحة", "العنوان", "الحالة",
                  "الموظف", "الرقم الوظيفي", "الوحدة وقت الكتاب", "مرجع الأرشيف"]


def export_rows(actor, params):
    """صف لكل مستفيد في كل كتاب (للتصدير)."""
    letters = report_rows(actor, params).values("pk")
    rows = CommendationRecipient.objects.filter(commendation__in=letters).select_related(
        "commendation__kind", "commendation__issuer_unit", "commendation__issuer_party", "user__profile", "unit_at_issue",
    ).order_by("-commendation__letter_date", "commendation_id", "pk")
    for row in rows:
        item = row.commendation
        issuer = item.issuer_unit or item.issuer_party
        yield [item.pk, item.serial_number, item.reference_number, item.letter_date.isoformat(), item.kind.name_ar or item.kind.name_en,
               getattr(issuer, "name_ar", "") or getattr(issuer, "name_en", ""), item.title, item.get_state_display(),
               _name(row.user), row.user.employee_number or "", (row.unit_at_issue.name_ar or row.unit_at_issue.name_en) if row.unit_at_issue else "",
               item.archive_reference]


# --- سجل التكريمات لكل موظف ---

def people(actor, query=""):
    """الموظفون الذين يصل إليهم رمز العرض، مع عدد كتبهم المعتمدة."""
    rows = staff().filter(is_active=True)
    if not access.superuser(actor):
        rows = rows.filter(hr_access.people_q(actor, VIEW))
    if query:
        rows = rows.filter(Q(profile__display_name__icontains=query) | Q(username__icontains=query) | Q(employee_number__icontains=query))
    return rows.annotate(approved=Count("commendations", filter=Q(commendations__commendation__state="APPROVED"), distinct=True)).select_related("profile")


def person_letters(actor, user_id):
    """كتب موظف داخل نطاق المستخدم (كل الحالات لمن يملك العرض). None إن كان الموظف خارج النطاق."""
    user = people(actor).filter(pk=user_id).first()
    if user is None:
        return None, None
    letters = access.visible(actor, VIEW).filter(recipients__user_id=user.pk).distinct().select_related(
        "kind", "issuer_unit", "issuer_party", "registering_unit")
    return user, letters



def current_units(user_ids):
    """وحدات انتماء كل موظف اليوم (للتصفية بالوحدة في اختيار المستفيدين)."""
    today = timezone.localdate()
    rows = UnitMembership.objects.filter(
        Q(end_date__isnull=True) | Q(end_date__gte=today), profile__user_id__in=user_ids, is_active=True, start_date__lte=today,
    ).values_list("profile__user_id", "organisation_unit_id")
    found = {}
    for user_id, unit_id in rows:
        found.setdefault(user_id, []).append(unit_id)
    return found


# --- 7. البحث المتقدم ---

def search(rows, params):
    """رقم الكتاب، السنة، الجهة، الموظف (اسماً أو رقماً وظيفياً)، الوحدة، النوع، أو عبارة من العنوان أو سبب التكريم."""
    from .normalize import reference_key

    text = (params.get("q") or "").strip()
    if text:
        rows = rows.filter(Q(title__icontains=text) | Q(reason__icontains=text) | Q(reference_number__icontains=text)
                           | Q(serial_number__icontains=text)
                           | Q(reference_key__icontains=reference_key(text)) | Q(archive_reference__icontains=text)
                           | Q(recipients__user__profile__display_name__icontains=text)
                           | Q(recipients__user__employee_number__icontains=text)).distinct()
    number = (params.get("number") or "").strip()
    if number:
        rows = rows.filter(Q(reference_key__icontains=reference_key(number)) | Q(reference_number__icontains=number)
                           | Q(serial_number__icontains=number))
    phrase = (params.get("reason") or "").strip()
    if phrase:
        rows = rows.filter(reason__icontains=phrase)
    employee = (params.get("employee") or "").strip()
    if employee.isdigit():
        rows = rows.filter(recipients__user_id=int(employee)).distinct()
    elif employee:
        rows = rows.filter(Q(recipients__user__profile__display_name__icontains=employee)
                           | Q(recipients__user__username__icontains=employee)
                           | Q(recipients__user__employee_number__icontains=employee)).distinct()
    for name, lookup in (("year", "letter_date__year"), ("kind", "kind_id"), ("unit", "recipients__unit_at_issue_id"),
                         ("registering_unit", "registering_unit_id")):
        value = (params.get(name) or "").strip()
        if value.isdigit():
            rows = rows.filter(**{lookup: int(value)}).distinct()
    issuer = (params.get("issuer") or "").strip()
    if issuer.startswith(("U:", "P:")):
        rows = rows.filter(issuer_key=issuer)
    for name, lookup in (("from", "letter_date__gte"), ("to", "letter_date__lte")):
        value = (params.get(name) or "").strip()
        if value:
            rows = rows.filter(**{lookup: value})
    state = (params.get("state") or "").strip()
    if state:
        rows = rows.filter(state=state)
    return rows
