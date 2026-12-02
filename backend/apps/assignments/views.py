"""API التكليفات. القرار في الخادم: الرؤية بالنطاق، والانتقالات عبر services."""

import datetime
import json
from decimal import Decimal

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Case, Count, F, IntegerField, Q, Value, When
from django.http import FileResponse
from django.utils import timezone
from rest_framework import serializers, status
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.parsers import FormParser, JSONParser, MultiPartParser
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.authorization import engine
from apps.hr import access as hr_access
from apps.hr.services import staff
from apps.organisation.models import OrganisationUnit, UnitMembership

from . import access, services
from .codes import CANCEL, CREATE, MANAGE_TYPES, VIEW, VIEW_REPORTS
from .models import (
    Assignment,
    AssignmentAttachment,
    AssignmentMember,
    AssignmentRecurrence,
    AssignmentSettings,
    AssignmentTemplate,
    AssignmentCategory,
    AssignmentType,
)

S = Assignment.Status


def _call(service, **kwargs):
    try:
        return service(**kwargs)
    except DjangoValidationError as error:
        body = error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages}
        if getattr(error, "code", None):
            body["code"] = error.code
        raise ValidationError(body) from error
    except DjangoPermissionDenied as refused:
        raise PermissionDenied(str(refused)) from refused


def _named(row):
    if row is None:
        return None
    return {"id": row.pk, "name_en": getattr(row, "name_en", "") or "", "name_ar": getattr(row, "name_ar", None)}


def _person(user):
    if user is None:
        return None
    profile = getattr(user, "profile", None)
    return {"id": user.pk, "name": (profile.name if profile else "") or user.username, "employee_number": user.employee_number}


def _summary(item, actor=None):
    members = list(item.members.all())
    lead = next((row.user for row in members if row.is_lead), None)
    return {
        "id": item.pk, "title": item.title, "status": item.status, "priority": item.priority, "kind": item.kind,
        "target_unit": _named(item.target_unit) if item.target_unit_id else None, "stage_order": item.stage_order,
        "lead": _person(lead),
        "type": _named(item.assignment_type), "unit": _named(item.unit),
        "created_by": _person(item.created_by.user), "reviewer": _person(item.reviewer),
        "assignees": [_person(row.user) for row in members if row.role == AssignmentMember.Role.ASSIGNEE],
        "start_date": item.start_date, "due_date": item.due_date, "assigned_at": item.assigned_at, "overdue": item.overdue,
        "timing": item.timing, **dict(zip(("progress", "progress_source"), services.effective_progress(item))),
        "hold_reason": item.hold_reason, "effective_due": item.effective_due,
        "parent": item.parent_id, "subtasks_count": getattr(item, "subtasks_count", None),
        "created_at": item.created_at, "updated_at": item.updated_at, "completed_at": item.completed_at,
    }


def _detail(item, actor):
    item = Assignment.objects.select_related("assignment_type", "unit", "target_unit", "created_by__user__profile", "reviewer__profile").prefetch_related(
        "members__user__profile").get(pk=item.pk)
    acknowledged = services.acknowledged_ids(item)
    members = list(item.members.all())
    assignee = any(row.user_id == actor.pk and row.role == AssignmentMember.Role.ASSIGNEE for row in members)
    open_ = item.is_open
    subtasks = list(item.subtasks.select_related("assignment_type", "unit", "target_unit", "created_by__user__profile", "reviewer__profile")
                    .prefetch_related("members__user__profile").order_by("stage_order", "pk"))
    pending = services.pending_extension(item)
    asked = services.pending_clarification(item)
    reviewer = item.status == S.IN_REVIEW and access.can_review(actor, item)
    manager = open_ and access.can_manage(actor, item, CREATE)
    return {
        **_summary(item),
        "acknowledged": [{"user": user_id, "at": at} for user_id, at in acknowledged.items()],
        "pending_extension": {"due_date": pending.data.get("new"), "reason": pending.note, "by": _person(pending.actor),
                              "at": pending.created_at} if pending else None,
        "description": item.description, "cancel_reason": item.cancel_reason, "submitted_at": item.submitted_at,
        # السجل الزمني الكامل للمهمة.
        "times": {
            "created_at": item.created_at, "assigned_at": item.assigned_at, "expected_start": item.start_date, "started_at": item.started_at,
            "due_date": item.due_date, "effective_due": item.effective_due, "estimated_hours": float(item.estimated_hours) if item.estimated_hours else None,
            "submitted_at": item.submitted_at, "completed_at": item.completed_at, "paused_days": item.paused_days,
            "paused_hours": round((item.paused_seconds + (int((timezone.now() - item.held_at).total_seconds()) if item.held_at else 0)) / 3600, 1),
            "hold_excluded": AssignmentSettings.current().exclude_hold_from_delay,
        },
        "extensions": [{**row, "by": _person(row["by"]), "decided_by": _person(row["decided_by"])} for row in services.extensions(item)],
        "requires_review": item.assignment_type.requires_review if item.assignment_type_id else True,
        "requires_attachment": bool(item.assignment_type_id and item.assignment_type.requires_attachment),
        "pending_clarification": {"question": asked.note, "by": _person(asked.actor), "at": asked.created_at} if asked else None,
        "submissions": [{**row, "by": _person(row["by"]), "decided_by": _person(row["decided_by"]),
                         "clarifications": [{**entry, "by": _person(entry["by"])} for entry in row["clarifications"]]}
                        for row in services.submissions(item)],
        "blocking": _blocking(item, subtasks),
        "approvals": [{"round": row.round, "level": row.level, "user": _person(row.user), "unit": _named(row.unit), "status": row.status,
                       "decided_at": row.decided_at, "note": row.note}
                      for row in item.approvals.select_related("user__profile", "unit").order_by("-round", "level")
                      if row.round == item.approvals.order_by("-round").values_list("round", flat=True).first()],
        "recurrence": {"id": item.recurrence_id, "cycle": item.cycle_key} if item.recurrence_id else None,
        "links": services.linked(item, actor),
        "watchers": [_person(row.user) for row in members if row.role == AssignmentMember.Role.WATCHER],
        # الفريق: لكل مسؤول دوره (رئيسي أو مشارك) وجزؤه وموعده، وهل أكّد الاستلام.
        "team": [{"person": _person(row.user), "lead": row.is_lead, "part": row.part, "due_date": row.due_date,
                  "overdue": bool(open_ and row.due_date and row.due_date < timezone.localdate()), "acknowledged": row.user_id in acknowledged}
                 for row in sorted(members, key=lambda row: (not row.is_lead, row.pk)) if row.role == AssignmentMember.Role.ASSIGNEE],
        "staged": any(child.stage_order for child in subtasks),
        "subtasks": [{**_summary(child), "locked": _locked(child, subtasks)} for child in subtasks],
        "attachments": [{"id": row.pk, "name": row.original_name, "size": row.size, "created_at": row.created_at}
                        for row in item.attachments.order_by("pk")],
        "events": [{"id": row.pk, "kind": row.kind, "note": row.note, "data": row.data, "at": row.created_at,
                    "actor": _person(row.actor)} for row in item.events.select_related("actor__profile")],
        "can": {
            "edit": manager or (item.status == S.DRAFT and access.can_manage(actor, item, CREATE)),
            "acknowledge": assignee and open_ and actor.pk not in acknowledged,
            "extend": assignee and item.status in (*Assignment.WORKING, S.ON_HOLD) and pending is None,
            "send": item.status == S.DRAFT and access.can_manage(actor, item, CREATE),
            "hold": item.status in Assignment.WORKING and (assignee or manager),
            "resume": item.status == S.ON_HOLD and (assignee or manager),
            "decide_extension": manager and pending is not None,
            "cancel": (open_ or item.status == S.DRAFT) and access.can_manage(actor, item, CANCEL),
            "start": assignee and item.status in (S.NEW, S.ACKNOWLEDGED, S.RETURNED),
            "progress": assignee and item.status in Assignment.WORKING and not subtasks,
            "submit": assignee and item.status in Assignment.WORKING,
            "review": reviewer,
            "clarify": reviewer and asked is None,
            "reassign": manager,
            "link": manager or assignee,
            "answer": assignee and asked is not None,
            "attach": open_ and (assignee or access.is_creator(actor, item) or access.can_review(actor, item)),
            "subtask": open_ and not item.parent_id and (assignee or access.is_creator(actor, item) or access.superuser(actor)),
        },
    }


def _blocking(item, stages):
    row = services.blocking_stage(item, stages)
    if row is None:
        return None
    return {**row, "lead": _person(row["lead"])}


def _locked(child, siblings):
    """المرحلة مقفلة حتى تُنجز التي قبلها."""
    if not child.stage_order or child.stage_order == 1:
        return False
    previous = next((row for row in siblings if row.stage_order == child.stage_order - 1), None)
    return previous is not None and previous.status not in (S.DONE, S.CANCELLED)


def _visible_one(user, pk):
    item = access.visible(user, VIEW).filter(pk=pk).first()
    if item is None:
        raise NotFound()
    return item


class IdsField(serializers.Field):
    def to_internal_value(self, data):
        if isinstance(data, str):
            try:
                data = json.loads(data) if data.strip().startswith("[") else [part for part in data.split(",") if part.strip()]
            except ValueError:
                raise serializers.ValidationError("قائمة غير صالحة.") from None
        if not isinstance(data, (list, tuple)):
            raise serializers.ValidationError("قائمة غير صالحة.")
        try:
            return [int(value) for value in data]
        except (TypeError, ValueError):
            raise serializers.ValidationError("معرّفات غير صالحة.") from None


class JsonListField(serializers.Field):
    """قائمة كائنات من JSON أو من حقل نموذج (multipart)."""

    def to_internal_value(self, data):
        if isinstance(data, str):
            try:
                data = json.loads(data or "[]")
            except ValueError:
                raise serializers.ValidationError("قائمة غير صالحة.") from None
        if not isinstance(data, list) or not all(isinstance(row, dict) for row in data):
            raise serializers.ValidationError("قائمة غير صالحة.")
        return data


class InputSerializer(serializers.Serializer):
    assignment_type = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    title = serializers.CharField(max_length=300, required=False)
    description = serializers.CharField(required=False, allow_blank=True)
    priority = serializers.ChoiceField(choices=Assignment.Priority.choices, required=False)
    unit = serializers.IntegerField(min_value=1, required=False)
    reviewer = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    start_date = serializers.DateField(required=False, allow_null=True)
    due_date = serializers.DateField(required=False, allow_null=True)
    estimated_hours = serializers.DecimalField(max_digits=6, decimal_places=1, required=False, allow_null=True, min_value=Decimal("0.5"))
    assignees = IdsField(required=False)
    watchers = IdsField(required=False)
    parent = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    draft = serializers.BooleanField(required=False, default=False)
    template = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    target_unit = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    team = JsonListField(required=False)
    stages = JsonListField(required=False)


def _values(data):
    values, errors = {}, {}
    for name in ("title", "description", "priority", "start_date", "due_date", "estimated_hours"):
        if name in data:
            values[name] = data[name]
    for name, model in (("assignment_type", AssignmentType), ("unit", OrganisationUnit), ("reviewer", get_user_model())):
        if name in data:
            if data[name] is None:
                values[name] = None
                continue
            row = model.objects.filter(pk=data[name]).first()
            if row is None:
                errors[name] = ["غير موجود."]
            values[name] = row
    if errors:
        raise ValidationError(errors)
    return values


def _date(value):
    try:
        return datetime.date.fromisoformat((value or "").strip())
    except ValueError:
        return None


def _subtree(unit_id):
    ids, frontier = {unit_id}, [unit_id]
    while frontier:
        frontier = list(OrganisationUnit.objects.filter(parent_id__in=frontier).values_list("pk", flat=True))
        ids.update(frontier)
    return ids


def box(user, name):
    """الصناديق: mine (المسندة إليّ)، outgoing (التي كلّفتُ بها)، review (بانتظار مراجعتي)، watching، unit (نطاق العرض)."""
    if name == "mine":
        return Assignment.objects.filter(members__user=user, members__role=AssignmentMember.Role.ASSIGNEE).exclude(status=S.DRAFT)
    if name == "outgoing":
        return Assignment.objects.filter(created_by__user=user)
    if name == "review":
        return Assignment.objects.filter(Q(reviewer=user) | Q(reviewer__isnull=True, created_by__user=user), status=S.IN_REVIEW)
    if name == "watching":
        return Assignment.objects.filter(members__user=user, members__role=AssignmentMember.Role.WATCHER).exclude(status=S.DRAFT)
    return access.visible(user, VIEW)


def search(rows, params):
    today = timezone.localdate()
    text = (params.get("q") or "").strip()
    if text:
        rows = rows.filter(Q(title__icontains=text) | Q(description__icontains=text)
                           | Q(members__user__profile__display_name__icontains=text) | Q(members__user__employee_number__icontains=text))
    state = (params.get("status") or "").strip()
    if state == "open":
        rows = rows.filter(status__in=Assignment.OPEN)
    elif state == "active":
        # المفتوحة مع المسودات (لمن أنشأها) — الافتراضي في «الصادرة».
        rows = rows.filter(status__in=(*Assignment.OPEN, S.DRAFT))
    elif state in S.values:
        rows = rows.filter(status=state)
    if params.get("overdue") == "true":
        rows = rows.filter(status__in=Assignment.OPEN, effective_due__lt=today)
    priority = (params.get("priority") or "").strip()
    if priority in Assignment.Priority.values:
        rows = rows.filter(priority=priority)
    kind = (params.get("type") or "").strip()
    if kind.isdigit():
        rows = rows.filter(assignment_type_id=int(kind))
    unit = (params.get("unit") or "").strip()
    if unit.isdigit():
        rows = rows.filter(unit_id__in=_subtree(int(unit)))
    person = (params.get("assignee") or "").strip()
    if person.isdigit():
        rows = rows.filter(members__user_id=int(person), members__role=AssignmentMember.Role.ASSIGNEE)
    start, end = _date(params.get("due_from")), _date(params.get("due_to"))
    if start:
        rows = rows.filter(due_date__gte=start)
    if end:
        rows = rows.filter(due_date__lte=end)
    if params.get("top") == "true":
        rows = rows.filter(parent__isnull=True)
    return rows


class Pagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 200


ORDER = {"due": ["due_date", "-pk"], "recent": ["-pk"], "priority": ["-priority_rank", "due_date", "-pk"]}


def _ordered(rows, key):
    rank = Case(*[When(priority=value, then=Value(index)) for index, value in enumerate(["LOW", "NORMAL", "HIGH", "URGENT"])],
                output_field=IntegerField())
    return rows.annotate(priority_rank=rank).order_by(*ORDER.get(key, ORDER["recent"]))


class AssignmentsView(APIView):
    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def get(self, request):
        name = request.query_params.get("box", "mine")
        if name == "unit":
            _require(request.user, VIEW, request._request)
        rows = search(box(request.user, name), request.query_params)
        ids = rows.values("pk")
        rows = _ordered(Assignment.objects.filter(pk__in=ids).select_related(
            "assignment_type", "unit", "created_by__user__profile", "reviewer__profile").prefetch_related("members__user__profile")
            .annotate(subtasks_count=Count("subtasks", distinct=True),
                      live_steps=Count("subtasks", filter=~Q(subtasks__status=S.CANCELLED), distinct=True),
                      done_steps=Count("subtasks", filter=Q(subtasks__status=S.DONE), distinct=True)),
            request.query_params.get("order", "recent"))
        paginator = Pagination()
        page = paginator.paginate_queryset(rows, request, view=self)
        return paginator.get_paginated_response([_summary(item) for item in page])

    def post(self, request):
        data = InputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        parent = None
        if values.get("parent"):
            parent = _visible_one(request.user, values["parent"])
        target = None
        if values.get("target_unit"):
            target = OrganisationUnit.objects.filter(pk=values["target_unit"]).first()
            if target is None:
                raise ValidationError({"target_unit": ["غير موجودة."]})
        fields, stages = _values(values), values.get("stages") or ()
        if values.get("template"):
            template = AssignmentTemplate.objects.filter(pk=values["template"], is_active=True).first()
            if template is None:
                raise ValidationError({"template": ["القالب غير موجود أو معطَّل."]})
            fields, stages = services.from_template(template, fields, list(stages), start=fields.get("start_date"))
        item = _call(services.create, actor=request.user, values=fields, assignees=values.get("assignees", []),
                     watchers=values.get("watchers", []), uploads=request.FILES.getlist("files"), parent=parent,
                     team=values.get("team") or None, target_unit=target, stages=stages, draft=values.get("draft", False),
                     request=request._request)
        return Response(_detail(item, request.user), status=status.HTTP_201_CREATED)


def _require(actor, code, request=None):
    """الرمز بأي نطاق؛ الرفض يُسجَّل في التدقيق."""
    if not access.holds_somewhere(actor, code):
        _call(engine.deny, user=actor, decision=engine.Decision(False, code, "NO_GRANT"), resource=None, request=request)


class DashboardView(APIView):
    """أعداد اللوحة: لكل صندوق، ومتأخرة، وبانتظار المراجعة، وأقرب المواعيد."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        user, today = request.user, timezone.localdate()
        soon = today + datetime.timedelta(days=7)

        def counts(rows):
            rows = Assignment.objects.filter(pk__in=rows.values("pk"))
            return {
                "open": rows.filter(status__in=Assignment.OPEN).count(),
                "overdue": rows.filter(status__in=Assignment.OPEN, effective_due__lt=today).count(),
                "due_soon": rows.filter(status__in=Assignment.OPEN, effective_due__gte=today, effective_due__lte=soon).count(),
                "in_review": rows.filter(status=S.IN_REVIEW).count(),
                "on_hold": rows.filter(status=S.ON_HOLD).count(),
                "returned": rows.filter(status=S.RETURNED).count(),
                "drafts": rows.filter(status=S.DRAFT).count(),
                "done_late": rows.filter(status=S.DONE, due_date__isnull=False, completed_at__date__gt=F("due_date")).count(),
                "done": rows.filter(status=S.DONE).count(),
                "total": rows.count(),
                **{state: rows.filter(status=state).count() for state in S.values},
            }

        body = {"mine": counts(box(user, "mine")), "outgoing": counts(box(user, "outgoing")),
                "review": box(user, "review").count(), "watching": box(user, "watching").count(),
                "can_unit": access.holds_somewhere(user, VIEW)}
        if body["can_unit"]:
            body["unit"] = counts(access.visible(user, VIEW))
        upcoming = (Assignment.objects.filter(pk__in=access.mine(user).values("pk"), status__in=Assignment.OPEN, due_date__isnull=False)
                    .select_related("assignment_type", "unit", "created_by__user__profile", "reviewer__profile")
                    .prefetch_related("members__user__profile").order_by("due_date", "pk")[:8])
        body["upcoming"] = [_summary(item) for item in upcoming]
        return Response(body)


class AssignmentView(APIView):
    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def get(self, request, pk):
        return Response(_detail(_visible_one(request.user, pk), request.user))

    def patch(self, request, pk):
        item = _visible_one(request.user, pk)
        data = InputSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        _call(services.update, actor=request.user, assignment=item, values=_values(values),
              assignees=values.get("assignees"), watchers=values.get("watchers"), team=values.get("team") or None,
              request=request._request)
        return Response(_detail(item, request.user))


ACTIONS = {
    "start": lambda request, item: services.start(actor=request.user, assignment=item, request=request._request),
    "progress": lambda request, item: services.progress(actor=request.user, assignment=item, percent=request.data.get("progress"),
                                                        note=request.data.get("note", ""), request=request._request),
    "submit": lambda request, item: services.submit(actor=request.user, assignment=item, note=request.data.get("note", ""),
                                                    request=request._request),
    "approve": lambda request, item: services.approve(actor=request.user, assignment=item, note=request.data.get("note", ""),
                                                      request=request._request),
    "return": lambda request, item: services.send_back(actor=request.user, assignment=item, note=request.data.get("note", ""),
                                                       request=request._request),
    "cancel": lambda request, item: services.cancel(actor=request.user, assignment=item, reason=request.data.get("reason", ""),
                                                    request=request._request),
    "clarify": lambda request, item: services.clarify(actor=request.user, assignment=item, question=request.data.get("note", ""),
                                                      request=request._request),
    "answer": lambda request, item: services.answer_clarification(actor=request.user, assignment=item, text=request.data.get("note", ""),
                                                                  request=request._request),
    "link": lambda request, item: services.link(actor=request.user, assignment=item, kind=request.data.get("kind", ""),
                                                object_id=request.data.get("object_id"), request=request._request),
    "unlink": lambda request, item: services.unlink(actor=request.user, assignment=item, link_id=request.data.get("link"),
                                                    request=request._request),
    "reassign": lambda request, item: services.reassign(
        actor=request.user, assignment=item, from_user=request.data.get("from_user"), to_user=request.data.get("to_user"),
        reason=request.data.get("reason", ""), request=request._request),
    "send": lambda request, item: services.send(actor=request.user, assignment=item, request=request._request),
    "hold": lambda request, item: services.hold(actor=request.user, assignment=item, reason=request.data.get("reason", ""),
                                                request=request._request),
    "resume": lambda request, item: services.resume(actor=request.user, assignment=item, request=request._request),
    "comment": lambda request, item: services.comment(actor=request.user, assignment=item, text=request.data.get("text", ""),
                                                      request=request._request),
    "acknowledge": lambda request, item: services.acknowledge(actor=request.user, assignment=item, request=request._request),
    "extension": lambda request, item: services.request_extension(
        actor=request.user, assignment=item, due_date=request.data.get("due_date", ""), reason=request.data.get("reason", ""),
        request=request._request),
    "extension-decision": lambda request, item: services.decide_extension(
        actor=request.user, assignment=item, approve=request.data.get("approve") in (True, "true", "1", 1), note=request.data.get("note", ""),
        request=request._request),
}


class ActionView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk, action):
        if action not in ACTIONS:
            raise NotFound()
        item = _visible_one(request.user, pk)
        _call(ACTIONS[action], request=request, item=item)
        return Response(_detail(item, request.user))


class AttachmentsView(APIView):
    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser]

    def post(self, request, pk):
        item = _visible_one(request.user, pk)
        _call(services.add_attachments, actor=request.user, assignment=item, uploads=request.FILES.getlist("files"),
              request=request._request)
        return Response(_detail(item, request.user), status=status.HTTP_201_CREATED)


class AttachmentFileView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request, pk, attachment_id):
        row = AssignmentAttachment.objects.filter(pk=attachment_id, assignment_id=pk).select_related("assignment").first()
        handle = services.open_attachment(actor=request.user, attachment=row, request=request._request) if row else None
        if handle is None:
            raise NotFound()
        response = FileResponse(handle, content_type=row.content_type, as_attachment=request.query_params.get("inline") != "1",
                                filename=row.original_name)
        response["Cache-Control"] = "private, no-store"
        response["X-Content-Type-Options"] = "nosniff"
        return response


class OptionsView(APIView):
    """قوائم النموذج: الأنواع، والوحدات، ومن يمكن تكليفهم (نطاق الإنشاء، ونفسك دائماً)."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        user = request.user
        can_assign = access.holds_somewhere(user, CREATE)
        people = staff() if access.superuser(user) else staff().filter(hr_access.people_q(user, CREATE)) if can_assign else staff().none()
        people = people | staff().filter(pk=user.pk)
        today = timezone.localdate()
        my_units = list(UnitMembership.objects.filter(Q(end_date__isnull=True) | Q(end_date__gte=today), profile__user=user,
                                                      is_active=True, start_date__lte=today).values_list("organisation_unit_id", flat=True))
        units = OrganisationUnit.objects.filter(is_active=True, structure_version__is_active=True).order_by("sort_order", "pk")
        return Response({
            "types": [_type_row(row) for row in AssignmentType.objects.all()],
            "categories": [_category_row(row) for row in AssignmentCategory.objects.all()],
            "units": [{**_named(unit), "parent": unit.parent_id} for unit in units],
            "templates": [_template(row) for row in AssignmentTemplate.objects.select_related("assignment_type").order_by("name_ar")],
            "my_units": my_units,
            "staff": [_person(person) for person in people.distinct().select_related("profile").order_by("pk")[:3000]],
            "me": user.pk,
            "can_assign": can_assign,
            "can_view_unit": access.holds_somewhere(user, VIEW),
            "can_report": access.holds_somewhere(user, VIEW_REPORTS),
            "can_manage_types": access.superuser(user) or engine.authorize(user, MANAGE_TYPES).allowed,
        })


class UnitHeadsView(APIView):
    """من سيستلم مهمة موجّهة إلى وحدة: رئيسها الحالي (للمعاينة قبل الحفظ)."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        unit = OrganisationUnit.objects.filter(pk=request.query_params.get("unit") or 0).first()
        if unit is None:
            raise NotFound()
        return Response({"heads": [_person(user) for user in access.unit_heads(unit)]})


class TypesView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk=None):
        values = {name: request.data[name] for name in ("code", "name_ar", "name_en", "requires_review", "requires_attachment", "approval_levels",
                                                          "sort_order", "is_active") if name in request.data}
        if "category" in request.data:
            from .models import AssignmentCategory

            value = request.data.get("category")
            empty = value in (None, "", 0, "0")
            values["category"] = None if empty else AssignmentCategory.objects.filter(pk=value).first()
            if not empty and values["category"] is None:
                raise ValidationError({"category": ["تصنيف غير موجود."]})
        if "approval_levels" in values:
            try:
                values["approval_levels"] = max(0, min(int(values["approval_levels"]), 5))
            except (TypeError, ValueError):
                raise ValidationError({"approval_levels": ["رقم غير صالح."]}) from None
        for name in ("requires_review", "requires_attachment", "is_active"):
            if name in values:
                values[name] = values[name] in (True, "true", "1", 1)
        row = _call(services.save_type, actor=request.user, values=values, type_id=pk, request=request._request)
        return Response(_type_row(row), status=status.HTTP_200_OK if pk else status.HTTP_201_CREATED)


def _type_row(row):
    return {**_named(row), "code": row.code, "category": row.category_id, "requires_review": row.requires_review,
            "requires_attachment": row.requires_attachment, "approval_levels": row.approval_levels, "sort_order": row.sort_order,
            "is_active": row.is_active}


def _category_row(row):
    return {**_named(row), "code": row.code, "sort_order": row.sort_order, "is_active": row.is_active}


class CategoriesView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk=None):
        values = {name: request.data[name] for name in ("code", "name_ar", "name_en", "sort_order", "is_active") if name in request.data}
        if "is_active" in values:
            values["is_active"] = values["is_active"] in (True, "true", "1", 1)
        if "sort_order" in values:
            try:
                values["sort_order"] = max(0, int(values["sort_order"]))
            except (TypeError, ValueError):
                raise ValidationError({"sort_order": ["رقم غير صالح."]}) from None
        row = _call(services.save_category, actor=request.user, values=values, category_id=pk, request=request._request)
        return Response(_category_row(row), status=status.HTTP_200_OK if pk else status.HTTP_201_CREATED)


def _template(row):
    return {**_named(row), "code": row.code, "title": row.title, "description": row.description, "priority": row.priority,
            "type": _named(row.assignment_type), "duration_days": row.duration_days,
            "estimated_hours": float(row.estimated_hours) if row.estimated_hours else None, "steps": row.steps, "is_active": row.is_active}


class TemplatesView(APIView):
    """قوالب المهام: يقرؤها الجميع (من الخيارات)، ويديرها صاحب إدارة التكليفات بنطاق عام."""

    permission_classes = [IsAuthenticated]

    def post(self, request, pk=None):
        values = {name: request.data[name] for name in services.TEMPLATE_FIELDS if name in request.data}
        for name in ("duration_days",):
            if name in values:
                values[name] = int(values[name]) if str(values[name]).strip() else None
        if "estimated_hours" in values:
            values["estimated_hours"] = Decimal(str(values["estimated_hours"])) if str(values["estimated_hours"]).strip() else None
        if "is_active" in values:
            values["is_active"] = values["is_active"] in (True, "true", "1", 1)
        if "assignment_type" in request.data:
            kind = request.data["assignment_type"]
            values["assignment_type"] = AssignmentType.objects.filter(pk=kind).first() if kind else None
        row = _call(services.save_template, actor=request.user, values=values, template_id=pk, request=request._request)
        return Response(_template(row), status=status.HTTP_200_OK if pk else status.HTTP_201_CREATED)


def _recurrence(row):
    people = {user.pk: user for user in get_user_model().objects.filter(pk__in=row.assignee_ids).select_related("profile")}
    return {"id": row.id, "template": _named(row.template), "unit": _named(row.unit), "frequency": row.frequency,
            "next_run": row.next_run, "ends_on": row.ends_on, "is_active": row.is_active, "paused_reason": row.paused_reason,
            "assignees": [_person(people[pk]) for pk in row.assignee_ids if pk in people], "created_by": row.created_by.name,
            "instances": row.instances.filter(parent__isnull=True).count()}


class RecurrencesView(APIView):
    """المهام المتكررة: كل شخص يرى ما أنشأه، والمدير العام الجميع."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        rows = AssignmentRecurrence.objects.select_related("template", "unit", "created_by")
        if not access.superuser(request.user):
            rows = rows.filter(created_by__user=request.user)
        return Response([_recurrence(row) for row in rows])

    def post(self, request, pk=None):
        if pk:
            row = AssignmentRecurrence.objects.filter(pk=pk).select_related("created_by").first()
            if row is None:
                raise NotFound()
            row = _call(services.toggle_recurrence, actor=request.user, recurrence=row, active=request.data.get("active") in (True, "true", 1),
                        request=request._request)
            return Response(_recurrence(row))
        template = AssignmentTemplate.objects.filter(pk=request.data.get("template") or 0).first()
        unit = OrganisationUnit.objects.filter(pk=request.data.get("unit") or 0).first()
        reviewer = get_user_model().objects.filter(pk=request.data.get("reviewer") or 0).first()
        if template is None or unit is None:
            raise ValidationError({"template": ["اختر القالب والوحدة."]})
        try:
            start = datetime.date.fromisoformat(str(request.data.get("start") or ""))
            ends = datetime.date.fromisoformat(str(request.data["ends_on"])) if request.data.get("ends_on") else None
        except ValueError:
            raise ValidationError({"start": ["تاريخ غير صالح."]}) from None
        assignees = request.data.get("assignees") or []
        if isinstance(assignees, str):
            assignees = json.loads(assignees or "[]")
        row = _call(services.create_recurrence, actor=request.user, template=template, unit=unit, assignees=assignees,
                    frequency=request.data.get("frequency", ""), start=start, ends_on=ends, reviewer=reviewer, request=request._request)
        return Response(_recurrence(row), status=status.HTTP_201_CREATED)


class LinkSearchView(APIView):
    """البحث عن معاملة لربطها: فيما يراه المستخدم بصلاحيات تطبيقها فقط."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        from . import links

        kind = request.query_params.get("kind", "")
        if kind not in links.KINDS:
            raise ValidationError({"kind": ["نوع غير معروف."]})
        return Response({"results": links.search(request.user, kind, request.query_params.get("q", ""))})


class SuggestView(APIView):
    """المساعد: اقتراح مدة وخطوات من المهام المنجزة المشابهة في نطاقك. لا يكتب شيئاً."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        params = request.query_params
        type_id = params.get("type", "")
        unit = params.get("unit", "")
        return Response(services.suggest(actor=request.user, type_id=int(type_id) if type_id.isdigit() else None,
                                         title=params.get("title", ""), unit_id=int(unit) if unit.isdigit() else None))


class SettingsView(APIView):
    """إعدادات التنبيه والتصعيد: يقرؤها الجميع (لعرض السياسة)، ويعدّلها صاحب إدارة التكليفات بنطاق عام."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        row = AssignmentSettings.current()
        return Response({name: getattr(row, name) for name in services.SETTING_FIELDS})

    def post(self, request):
        values = {}
        for name in services.SETTING_FIELDS:
            if name not in request.data:
                continue
            value = request.data[name]
            if name in ("reminder_days_before", "escalate_after_days"):
                try:
                    value = int(value)
                except (TypeError, ValueError):
                    raise ValidationError({name: ["رقم غير صالح."]}) from None
            elif name != "escalation_min_priority":
                value = value in (True, "true", "1", 1)
            values[name] = value
        row = _call(services.save_settings, actor=request.user, values=values, request=request._request)
        return Response({name: getattr(row, name) for name in services.SETTING_FIELDS})


class ReportView(APIView):
    """مؤشرات للإدارة (reports.py) ضمن نطاق رمز التقارير. ليست تقييماً وظيفياً."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        from . import reports

        _require(request.user, VIEW_REPORTS, request._request)
        rows = search(access.visible(request.user, VIEW_REPORTS), request.query_params)
        period = request.query_params.get("period") if request.query_params.get("period") in ("month", "half", "year") else "month"
        return Response(reports.report(rows, period=period))
