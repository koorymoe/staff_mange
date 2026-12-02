"""API النشاطات الوظيفية. كل قرار في الخادم: الرؤية والإحصاءات والتصدير بالنطاق، والكتابة عبر services."""

import csv
import io
import json
from decimal import Decimal

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Count
from django.http import FileResponse, HttpResponse
from django.utils import timezone
from rest_framework import serializers, status
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.parsers import FormParser, JSONParser, MultiPartParser
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.hr import access as hr_access
from apps.hr.services import staff
from apps.organisation.models import OrganisationUnit

from . import access, insights, services
from .codes import CANCEL, MANAGE_TYPES, REGISTER, VIEW, VIEW_REPORTS
from .models import Activity, ActivityAttachment, ActivityParticipant, ActivityType


def _call(service, **kwargs):
    try:
        return service(**kwargs)
    except services.PossibleDuplicate as found:
        raise ValidationError({"code": "possible_duplicate", "matches": found.rows}) from found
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
    profile = getattr(user, "profile", None)
    return {"id": user.pk, "name": (profile.name if profile else "") or user.username, "employee_number": user.employee_number}


def _summary(item):
    return {
        "id": item.pk, "title": item.title, "state": item.state, "type": _named(item.activity_type),
        "start_date": item.start_date, "end_date": item.end_date, "days": item.days,
        "hours": float(item.hours) if item.hours is not None else None, "location": item.location, "organizer": item.organizer,
        "organizing_unit": _named(item.organizing_unit),
        "participants_count": getattr(item, "participants_count", None), "attachments_count": getattr(item, "attachments_count", None),
        "duplicate_acknowledged": item.duplicate_acknowledged, "created_at": item.created_at, "updated_at": item.updated_at,
    }


def _detail(item, user):
    every = item.participants.select_related("user__profile", "unit_at_activity").order_by("pk")
    # من هو خارج نطاق المستخدم يُعدّ فقط: لا اسم ولا رقم وظيفي ولا وحدة ولا نوع مشاركة.
    participants = list(access.reachable(user, VIEW, every))
    seen = {row.user_id for row in participants}
    attachments = item.attachments.order_by("pk")
    active = item.state == Activity.State.ACTIVE
    return {
        **_summary(item), "participants_count": every.count(), "hidden_participants": every.count() - len(participants),
        "attachments_count": len(attachments),
        "description": item.description, "notes": item.notes,
        "duplicate_note": item.duplicate_note, "cancel_reason": item.cancel_reason, "cancelled_at": item.cancelled_at,
        "participants": [{**_person(row.user), "role": row.role, "unit_at_activity": _named(row.unit_at_activity)} for row in participants],
        "attachments": [{"id": row.pk, "name": row.original_name, "size": row.size, "content_type": row.content_type,
                         "created_at": row.created_at} for row in attachments],
        "history": _history(item, seen if access.reach_q(user, VIEW) is not None else None),
        "can_edit": active and (access.superuser(user) or engine.authorize(user, REGISTER, item).allowed),
        "can_cancel": active and (access.superuser(user) or engine.authorize(user, CANCEL, item).allowed),
    }


def _mask(name, value, seen):
    """قائمة المشاركين في سجل التعديلات: تُحذف منها معرّفات من هو خارج النطاق."""
    if seen is None or name != "participants" or not isinstance(value, list):
        return value
    return [entry for entry in value if isinstance(entry, list) and entry and entry[0] in seen]


def _history(item, seen=None):
    """سجل التعديلات من التدقيق: من غيّر ماذا ومتى، بالقيم القديمة والجديدة."""
    from django.contrib.contenttypes.models import ContentType

    logs = AuditLog.objects.filter(target_content_type=ContentType.objects.get_for_model(Activity), target_object_id=item.pk,
                                   action__in=[AuditLog.Action.CREATE, AuditLog.Action.UPDATE]).select_related("actor__profile").order_by("created_at", "pk")
    rows = []
    for log in logs:
        changes = log.changes or {}
        diff = [{"field": name, "old": _mask(name, value.get("old"), seen), "new": _mask(name, value.get("new"), seen)}
                for name, value in sorted(changes.items()) if isinstance(value, dict) and "old" in value]
        diff = [row for row in diff if row["old"] != row["new"]]
        code = "created" if log.action == AuditLog.Action.CREATE else (
            "cancelled" if changes.get("state", {}).get("new") == "CANCELLED" else
            "attachments" if "attachments_added" in changes else "edited")
        rows.append({"at": log.created_at, "actor": _person(log.actor)["name"] if log.actor else None, "code": code,
                     "changes": diff if code == "edited" else [], "note": changes.get("cancel_reason") or ", ".join(changes.get("attachments_added", []))})
    return rows


class ParticipantsField(serializers.Field):
    """[{"user": id, "role": "ATTENDEE"}] من JSON أو من حقل نموذج (multipart)."""

    def to_internal_value(self, data):
        if isinstance(data, str):
            try:
                data = json.loads(data)
            except ValueError:
                raise serializers.ValidationError("قائمة غير صالحة.") from None
        if not isinstance(data, list):
            raise serializers.ValidationError("قائمة غير صالحة.")
        try:
            return [(int(row["user"]), str(row.get("role") or ActivityParticipant.Role.ATTENDEE)) for row in data]
        except (TypeError, ValueError, KeyError):
            raise serializers.ValidationError("مشاركون غير صالحين.") from None


class InputSerializer(serializers.Serializer):
    activity_type = serializers.IntegerField(min_value=1, required=False)
    title = serializers.CharField(max_length=300, required=False)
    description = serializers.CharField(required=False, allow_blank=True)
    start_date = serializers.DateField(required=False)
    end_date = serializers.DateField(required=False, allow_null=True)
    hours = serializers.DecimalField(max_digits=6, decimal_places=1, required=False, allow_null=True, min_value=Decimal("0.1"))
    location = serializers.CharField(max_length=255, required=False, allow_blank=True)
    organizer = serializers.CharField(max_length=255, required=False, allow_blank=True)
    organizing_unit = serializers.IntegerField(min_value=1, required=False)
    notes = serializers.CharField(required=False, allow_blank=True)
    participants = ParticipantsField(required=False)
    acknowledge = serializers.BooleanField(required=False, default=False)
    duplicate_note = serializers.CharField(max_length=500, required=False, allow_blank=True, default="")


def _values(data):
    values, errors = {}, {}
    for name in ("title", "description", "start_date", "end_date", "hours", "location", "organizer", "notes"):
        if name in data:
            values[name] = data[name]
    for name, model in (("activity_type", ActivityType), ("organizing_unit", OrganisationUnit)):
        if name in data:
            row = model.objects.filter(pk=data[name]).first()
            if row is None:
                errors[name] = ["غير موجود."]
            values[name] = row
    if errors:
        raise ValidationError(errors)
    return values


def _visible_one(user, pk):
    item = access.visible(user, VIEW).filter(pk=pk).select_related("activity_type", "organizing_unit").first()
    if item is None:
        raise NotFound()
    return item


class Pagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 200


class ActivitiesView(APIView):
    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def get(self, request):
        _call(access.require_somewhere, actor=request.user, code=VIEW, request=request._request)
        rows = insights.search(access.visible(request.user, VIEW), request.query_params, access.reach_q(request.user, VIEW))
        counts = dict(rows.order_by().values_list("state").annotate(n=Count("pk", distinct=True)))
        rows = (Activity.objects.filter(pk__in=rows.values("pk")).select_related("activity_type", "organizing_unit")
                .annotate(participants_count=Count("participants", distinct=True), attachments_count=Count("attachments", distinct=True))
                .order_by("-start_date", "-pk"))
        paginator = Pagination()
        page = paginator.paginate_queryset(rows, request, view=self)
        response = paginator.get_paginated_response([_summary(item) for item in page])
        response.data["stats"] = {"total": sum(counts.values()), **{state: counts.get(state, 0) for state in Activity.State.values}}
        return response

    def post(self, request):
        data = InputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        item = _call(services.create, actor=request.user, values=_values(values), participants=values.get("participants", []),
                     acknowledge=values["acknowledge"], note=values["duplicate_note"], uploads=request.FILES.getlist("files"),
                     request=request._request)
        return Response(_detail(item, request.user), status=status.HTTP_201_CREATED)


class CheckView(APIView):
    """فحص التشابه قبل الحفظ: لا يكتب شيئاً."""

    permission_classes = [IsAuthenticated]

    def post(self, request):
        _call(access.require_somewhere, actor=request.user, code=REGISTER, request=request._request)
        data = InputSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        exclude = request.query_params.get("exclude", "")
        found = services.find_similar(
            activity_type_id=values.get("activity_type"), start_date=values.get("start_date"), end_date=values.get("end_date"),
            title=values.get("title", ""), user_ids=[user_id for user_id, _role in values.get("participants", [])],
            exclude_id=int(exclude) if exclude.isdigit() else None)
        seen = set(access.visible(request.user, VIEW).filter(pk__in=[row["id"] for row in found]).values_list("pk", flat=True))
        # خارج النطاق: يُعرف وجود التشابه دون تفاصيل النشاط.
        return Response({"possible": [row if row["id"] in seen else {**row, "id": None, "title": ""} for row in found]})


class ActivityView(APIView):
    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def get(self, request, pk):
        return Response(_detail(_visible_one(request.user, pk), request.user))

    def patch(self, request, pk):
        item = _visible_one(request.user, pk)
        data = InputSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        item = _call(services.update, actor=request.user, activity=item, values=_values(values),
                     participants=values.get("participants"), acknowledge=values.get("acknowledge", False),
                     note=values.get("duplicate_note", ""), request=request._request)
        return Response(_detail(Activity.objects.get(pk=item.pk), request.user))


class CancelView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        item = _visible_one(request.user, pk)
        item = _call(services.cancel, actor=request.user, activity=item, reason=request.data.get("reason", ""), request=request._request)
        return Response(_detail(item, request.user))


class AttachmentsView(APIView):
    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser]

    def post(self, request, pk):
        item = _visible_one(request.user, pk)
        _call(services.add_attachments, actor=request.user, activity=item, uploads=request.FILES.getlist("files"),
              request=request._request)
        return Response(_detail(Activity.objects.get(pk=item.pk), request.user), status=status.HTTP_201_CREATED)


class AttachmentFileView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request, pk, attachment_id):
        row = ActivityAttachment.objects.filter(pk=attachment_id, activity_id=pk).select_related("activity").first()
        handle = services.open_attachment(actor=request.user, attachment=row, request=request._request) if row else None
        if handle is None:
            raise NotFound()
        response = FileResponse(handle, content_type=row.content_type, as_attachment=request.query_params.get("inline") != "1",
                                filename=row.original_name)
        response["Cache-Control"] = "private, no-store"
        response["X-Content-Type-Options"] = "nosniff"
        return response


class OptionsView(APIView):
    """قوائم النموذج والفلاتر: الأنواع، والوحدات، وأنواع المشاركة، والموظفون الذين يصل إليهم رمز التسجيل."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        _call(access.require_somewhere, actor=request.user, code=VIEW, request=request._request)
        can_register = access.superuser(request.user) or access.units(request.user, REGISTER).exists() or engine.authorize(request.user, REGISTER).allowed
        units = OrganisationUnit.objects.filter(is_active=True, structure_version__is_active=True).order_by("sort_order", "pk")
        body = {
            "types": [{**_named(row), "code": row.code, "is_active": row.is_active} for row in ActivityType.objects.all()],
            "units": [{**_named(unit), "parent": unit.parent_id} for unit in units],
            "roles": [{"value": value, "label": label} for value, label in ActivityParticipant.Role.choices],
            "can_register": bool(can_register),
            "can_report": bool(access.superuser(request.user) or access.units(request.user, VIEW_REPORTS).exists()
                               or engine.authorize(request.user, VIEW_REPORTS).allowed),
            "can_manage_types": bool(access.superuser(request.user) or engine.authorize(request.user, MANAGE_TYPES).allowed),
            "staff": [],
        }
        if can_register:
            people = staff() if access.superuser(request.user) else staff().filter(hr_access.people_q(request.user, REGISTER))
            units_of = insights.current_units(people.values("pk"))
            body["staff"] = [{**_person(user), "units": units_of.get(user.pk, [])}
                             for user in people.select_related("profile").order_by("pk")[:3000]]
        return Response(body)


class TypesView(APIView):
    """إدارة أنواع النشاط (نطاق عام): إضافة، تعديل الاسم والترتيب، تعطيل. لا حذف."""

    permission_classes = [IsAuthenticated]

    def post(self, request, pk=None):
        values = {name: request.data[name] for name in ("code", "name_ar", "name_en", "sort_order", "is_active") if name in request.data}
        if "sort_order" in values:
            try:
                values["sort_order"] = int(values["sort_order"])
            except (TypeError, ValueError):
                raise ValidationError({"sort_order": ["رقم غير صالح."]}) from None
        if "is_active" in values:
            values["is_active"] = values["is_active"] in (True, "true", "1", 1)
        row = _call(services.save_type, actor=request.user, values=values, type_id=pk, request=request._request)
        return Response({**_named(row), "code": row.code, "is_active": row.is_active, "sort_order": row.sort_order},
                        status=status.HTTP_200_OK if pk else status.HTTP_201_CREATED)


class ReportView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        _call(access.require_somewhere, actor=request.user, code=VIEW_REPORTS, request=request._request)
        return Response(insights.report(request.user, request.query_params))


class ExportView(APIView):
    """CSV يفتح في Excel بالعربية: kind=detail (صف لكل مشاركة) أو kind=summary (إحصائي). يُسجَّل في التدقيق."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        _call(access.require_somewhere, actor=request.user, code=VIEW_REPORTS, request=request._request)
        kind = "summary" if request.query_params.get("kind") == "summary" else "detail"
        buffer = io.StringIO()
        writer = csv.writer(buffer)
        count = 0
        if kind == "detail":
            writer.writerow(insights.DETAIL_HEADERS)
            rows = insights.export_detail(request.user, request.query_params)
        else:
            rows = insights.export_summary(request.user, request.query_params)
        for row in rows:
            writer.writerow(row)
            count += 1
        record_event(AuditLog.Action.READ, actor=request.user, request=request._request,
                     changes={"event": "activities_exported", "kind": kind, "rows": count,
                              "filters": dict(request.query_params.items())})
        response = HttpResponse("﻿" + buffer.getvalue(), content_type="text/csv; charset=utf-8")
        response["Content-Disposition"] = f'attachment; filename="activities-{kind}-{timezone.localdate():%Y%m%d}.csv"'
        response["Cache-Control"] = "private, no-store"
        return response


class PersonView(APIView):
    """سجل نشاطات موظف داخل نطاقك، مع إحصاء سنوي."""

    permission_classes = [IsAuthenticated]

    def get(self, request, user_id):
        _call(access.require_somewhere, actor=request.user, code=VIEW, request=request._request)
        user = get_user_model().objects.filter(pk=user_id).select_related("profile").first()
        if user is None:
            raise NotFound()
        # السجل لموظف ضمن نطاقك فقط: اليوم، أو كانت وحدته يوم نشاطٍ ما ضمن نطاقك. غير ذلك 404 دون كشف اسمه.
        mine = access.reachable(request.user, VIEW, ActivityParticipant.objects.filter(user_id=user_id))
        if not (access.everyone(request.user, VIEW) or hr_access.may(request.user, VIEW, user) or mine.exists()):
            raise NotFound()
        rows, yearly = insights.person(request.user, user_id, VIEW, mine.values("activity_id"))
        rows = (Activity.objects.filter(pk__in=rows.values("pk")).select_related("activity_type", "organizing_unit")
                .annotate(participants_count=Count("participants", distinct=True), attachments_count=Count("attachments", distinct=True))
                .order_by("-start_date", "-pk"))
        roles = dict(ActivityParticipant.objects.filter(activity__in=rows, user_id=user_id).values_list("activity_id", "role"))
        return Response({"person": _person(user), "yearly": yearly,
                         "results": [{**_summary(item), "role": roles.get(item.pk)} for item in rows[:500]]})
