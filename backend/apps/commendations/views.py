"""API كتب الشكر والتقدير. كل قرار في الخادم: الرؤية بالنطاق، والكتابة عبر services."""

import json

from django.contrib.auth import get_user_model
from django.core.exceptions import ObjectDoesNotExist
from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Count, Q
from django.http import FileResponse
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
from apps.organisation.models import OrganisationUnit

from . import access, insights, services
from .codes import ACKNOWLEDGE, CANCEL, REGISTER, VIEW, VIEW_ATTACHMENT, VIEW_REPORTS
from .models import Commendation, CommendationIssuer, CommendationKind


def _redact(rows, user):
    """نتائج التكرار لكتب خارج نطاق المستخدم: يُعرف أن هناك تطابقاً، دون عنوانها أو رقمها أو معرّفها."""
    seen = set(access.visible(user, VIEW).filter(pk__in=[row["id"] for row in rows]).values_list("pk", flat=True))
    return [row if row["id"] in seen else {"id": None, "code": row["code"], "title": "", "reference_number": "",
                                           "letter_date": row["letter_date"], "state": row["state"]} for row in rows]


def _call(service, user=None, **kwargs):
    try:
        return service(**kwargs)
    except services.DuplicateFound as found:
        rows = _redact(found.rows, user) if user is not None else []
        raise ValidationError({"code": found.kind, "matches": rows}) from found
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
    return {"id": row.pk, "name_en": getattr(row, "name_en", ""), "name_ar": getattr(row, "name_ar", None)}


def _person(user):
    profile = getattr(user, "profile", None)
    return {"id": user.pk, "name": profile.name if profile else user.username, "employee_number": user.employee_number}


def _summary(item):
    return {
        "id": item.pk, "title": item.title, "state": item.state, "kind": _named(item.kind),
        "reference_number": item.reference_number, "serial_number": item.serial_number,
        "letter_date": item.letter_date, "received_on": item.received_on,
        "issuer": _named(item.issuer_unit) if item.issuer_unit_id else _named(item.issuer_party),
        "issuer_type": "unit" if item.issuer_unit_id else "party",
        "registering_unit": _named(item.registering_unit), "recipients_count": getattr(item, "recipients_count", None),
        "has_file": bool(item.file), "supersedes": item.supersedes_id, "created_at": item.created_at,
        "duplicate_acknowledged": item.duplicate_acknowledged,
    }


def _flags(item, user):
    reach = access.visible(user, REGISTER).filter(pk=item.pk).exists()
    return {
        "can_edit": reach and services.editable(item, user),
        "can_submit": reach and (item.state == Commendation.State.DRAFT or services.editable(item, user)),
        "can_cancel": item.state in ("DRAFT", "APPROVED", "REJECTED") and access.visible(user, CANCEL).filter(pk=item.pk).exists(),
        "can_correct": reach and item.state == Commendation.State.APPROVED,
        "can_acknowledge": access.superuser(user) or engine.authorize(user, ACKNOWLEDGE, item).allowed,
        "can_open_file": bool(item.file) and access.visible(user, VIEW_ATTACHMENT).filter(pk=item.pk).exists(),
    }


def _detail(item, user, *, full=True):
    data = _summary(item)
    data["reason"] = item.reason
    rows = item.recipients.select_related("user__profile", "unit_at_issue")
    if not full:
        # المستفيد بلا صلاحية عرض يرى اسمه هو فقط في الكتاب، لا أسماء غيره ولا كتبهم.
        rows = rows.filter(user_id=user.pk)
    data["recipients"] = [{**_person(row.user), "unit_at_issue": _named(row.unit_at_issue)} for row in rows]
    if not full:
        return data
    data.update({
        "issuer_unit": item.issuer_unit_id, "issuer_party": item.issuer_party_id, "archive_reference": item.archive_reference,
        "duplicate_note": item.duplicate_note, "cancel_reason": item.cancel_reason, "cancelled_at": item.cancelled_at,
        "replacements": list(item.replacements.values("id", "state")),
    })
    run = services.run_of(item)
    data["run"] = None if run is None else {
        "id": run.pk, "status": run.status,
        "live_steps": [{"name_en": task.step.name_en, "name_ar": task.step.name_ar, "status": task.status,
                        "position": task.assigned_position_name, "unit": task.assigned_unit_name, "step_type": task.step.step_type}
                       for task in run.tasks.filter(status__in=["OPEN", "BLOCKED"]).select_related("step")],
        "history": [{"event": event.event_type, "action": event.action, "comment": event.comment, "at": event.created_at,
                     "actor": _person(event.actor)["name"] if event.actor else None}
                    for event in run.events.select_related("actor__profile").order_by("created_at", "pk")],
    }
    data["live"] = insights.live_tasks([item]).get(item.pk)
    data["timeline"] = insights.timeline(item)
    data.update(_flags(item, user))
    return data


def _visible_one(user, pk):
    """من يرى الكتاب بالصلاحية أو يعالجه؛ أو مستفيده بعد اعتماده. غير ذلك 404 دون كشف وجوده."""
    item = access.visible(user, VIEW).filter(pk=pk).first() or services.mine(user).filter(pk=pk).first()
    if item is None:
        raise NotFound()
    return item


class IdsField(serializers.Field):
    """قائمة معرّفات من JSON أو من حقل نموذج متعدد (multipart)."""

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


class InputSerializer(serializers.Serializer):
    kind = serializers.IntegerField(min_value=1, required=False)
    title = serializers.CharField(max_length=300, required=False)
    reason = serializers.CharField(required=False)
    issuer_unit = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    issuer_party = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    reference_number = serializers.CharField(max_length=100, required=False, allow_blank=True)
    letter_date = serializers.DateField(required=False)
    received_on = serializers.DateField(required=False, allow_null=True)
    registering_unit = serializers.IntegerField(min_value=1, required=False)
    archive_reference = serializers.CharField(max_length=100, required=False, allow_blank=True)
    recipients = IdsField(required=False)
    recipient_scope = serializers.ChoiceField(choices=["specific", "unit", "all"], required=False, default="specific")
    recipient_unit = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    include_subunits = serializers.BooleanField(required=False, default=False)
    file = serializers.FileField(required=False)
    acknowledge = serializers.BooleanField(required=False, default=False)
    duplicate_note = serializers.CharField(max_length=500, required=False, allow_blank=True, default="")


RELATED = {"kind": CommendationKind, "issuer_unit": OrganisationUnit, "issuer_party": CommendationIssuer,
           "registering_unit": OrganisationUnit}


def _recipient_ids(user, values, *, partial=False):
    """موظفون محددون كما أُرسلوا، أو «كل موظفي وحدة» / «كل الموظفين» موسَّعين إلى أفراد ضمن نطاق المسجِّل."""
    scope = values.get("recipient_scope") or "specific"
    if scope == "specific":
        return values.get("recipients") if partial else values.get("recipients", [])
    try:
        return insights.audience(user, scope=scope, unit_id=values.get("recipient_unit"),
                                 include_subunits=values.get("include_subunits", False))
    except DjangoValidationError as error:
        raise ValidationError(error.message_dict) from error


def _values(data):
    values, errors = {}, {}
    for name in ("title", "reason", "reference_number", "letter_date", "received_on", "archive_reference"):
        if name in data:
            values[name] = data[name]
    for name, model in RELATED.items():
        if name in data:
            if data[name] is None:
                values[name] = None
                continue
            row = model.objects.filter(pk=data[name]).first()
            if row is None:
                errors[name] = ["غير موجود."]
            values[name] = row
    if "issuer_unit" in data and data.get("issuer_unit"):
        values.setdefault("issuer_party", None)
    if "issuer_party" in data and data.get("issuer_party"):
        values.setdefault("issuer_unit", None)
    if errors:
        raise ValidationError(errors)
    return values


class Pagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


class CommendationsView(APIView):
    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def get(self, request):
        rows = access.visible(request.user, VIEW).select_related("kind", "issuer_unit", "issuer_party", "registering_unit")
        rows = insights.search(rows, request.query_params)
        counts = dict(rows.order_by().values_list("state").annotate(n=Count("pk", distinct=True)))
        rows = rows.annotate(recipients_count=Count("recipients", distinct=True)).order_by("-letter_date", "-pk")
        overdue = rows.filter(insights.overdue_q()).count()
        if request.query_params.get("overdue") == "true":
            rows = rows.filter(insights.overdue_q())
        paginator = Pagination()
        page = paginator.paginate_queryset(rows, request, view=self)
        live = insights.live_tasks(page)
        response = paginator.get_paginated_response([{**_summary(item), "live": live.get(item.pk)} for item in page])
        response.data["stats"] = {"total": sum(counts.values()), "overdue": overdue,
                                  **{state: counts.get(state, 0) for state in Commendation.State.values}}
        return response

    def post(self, request):
        data = InputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        item = _call(services.create, user=request.user, actor=request.user, values=_values(values), user_ids=_recipient_ids(request.user, values),
                     upload=values.get("file"), acknowledge=values["acknowledge"], note=values["duplicate_note"],
                     request=request._request)
        return Response(_detail(item, request.user), status=status.HTTP_201_CREATED)


class CheckView(APIView):
    """فحص التكرار قبل الحفظ: لا يكتب شيئاً."""

    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def post(self, request):
        data = InputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        exclude = request.query_params.get("exclude", "")
        found = _call(services.check, actor=request.user, values=_values(values), user_ids=_recipient_ids(request.user, values),
                      upload=values.get("file"), exclude_id=int(exclude) if exclude.isdigit() else None)
        return Response({name: _redact(rows, request.user) for name, rows in found.items()})


class CommendationView(APIView):
    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def get(self, request, pk):
        item = _visible_one(request.user, pk)
        full = access.visible(request.user, VIEW).filter(pk=pk).exists()
        return Response(_detail(item, request.user, full=full))

    def patch(self, request, pk):
        item = access.visible(request.user, VIEW).filter(pk=pk).first()
        if item is None:
            raise NotFound()
        data = InputSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        item = _call(services.update, user=request.user, actor=request.user, commendation=item, values=_values(values),
                     user_ids=_recipient_ids(request.user, values, partial=True), upload=values.get("file"),
                     acknowledge=values.get("acknowledge", False),
                     note=values.get("duplicate_note", ""), request=request._request)
        return Response(_detail(item, request.user))


def _action(service, extra=()):
    class ActionView(APIView):
        permission_classes = [IsAuthenticated]

        def post(self, request, pk):
            item = access.visible(request.user, VIEW).filter(pk=pk).first()
            if item is None:
                raise NotFound()
            kwargs = {name: str(request.data.get(name, ""))[:500] for name in extra}
            result = _call(service, user=request.user, actor=request.user, commendation=item, request=request._request, **kwargs)
            return Response(_detail(result, request.user), status=status.HTTP_201_CREATED if service is services.correct else 200)

    return ActionView


SubmitView = _action(services.submit)
CancelView = _action(services.cancel, extra=("reason",))
CorrectView = _action(services.correct)


class FileView(APIView):
    """الوثيقة: مستفيدها بعد الاعتماد، أو من يملك «الاطلاع على الوثائق» بنطاقه، أو من يعالج الكتاب الآن (ليدققه)."""

    permission_classes = [IsAuthenticated]

    def get(self, request, pk):
        item = services.mine(request.user).filter(pk=pk).first() or access.visible(request.user, VIEW_ATTACHMENT).filter(pk=pk).first()
        if item is None:
            if access.visible(request.user, VIEW).filter(pk=pk).exists():
                _call(access.require_code, actor=request.user, code=VIEW_ATTACHMENT, target=Commendation.objects.get(pk=pk),
                      request=request._request)
            raise NotFound()
        try:
            handle, item = services.open_file(actor=request.user, commendation=item, request=request._request)
        except ObjectDoesNotExist:
            raise NotFound() from None
        name = "".join(ch for ch in (item.original_name or "commendation") if ch not in '\r\n"\\/') or "commendation"
        response = FileResponse(handle, as_attachment=request.query_params.get("inline") != "1", filename=name,
                                content_type=item.content_type or "application/octet-stream")
        response["Cache-Control"] = "private, no-store"
        response["X-Content-Type-Options"] = "nosniff"
        return response


class MineView(APIView):
    """«إنجازاتي»: الكتب المعتمدة التي أنا مستفيد منها فقط."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        rows = services.mine(request.user).select_related("kind", "issuer_unit", "issuer_party", "registering_unit")
        rows = rows.annotate(recipients_count=Count("recipients", distinct=True)).order_by("-letter_date", "-pk")
        items = [_detail(item, request.user, full=False) for item in rows]
        by_kind = {}
        for item in items:
            key = item["kind"]["id"]
            by_kind.setdefault(key, {**item["kind"], "count": 0})["count"] += 1
        months = sum(row.kind.seniority_months or 0 for row in rows)
        return Response({"results": items, "stats": {"total": len(items), "by_kind": list(by_kind.values()), "recorded_months": months}})


class OptionsView(APIView):
    """قوائم النموذج: الأنواع، والوحدات، والجهات الخارجية، والموظفون الذين يصل إليهم رمز التسجيل."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        _call(access.require_somewhere, actor=request.user, code=REGISTER, request=request._request)
        people = staff().filter(hr_access.people_q(request.user, REGISTER)) if not access.superuser(request.user) else staff()
        units = OrganisationUnit.objects.filter(is_active=True, structure_version__is_active=True).order_by("sort_order", "pk")
        units_of = insights.current_units(people.values("pk"))
        return Response({
            "kinds": [{**_named(kind), "code": kind.code, "seniority_months": kind.seniority_months}
                      for kind in CommendationKind.objects.filter(is_active=True)],
            "units": [{**_named(unit), "parent": unit.parent_id} for unit in units],
            "parties": [_named(party) for party in CommendationIssuer.objects.filter(is_active=True)],
            "staff": [{**_person(user), "units": units_of.get(user.pk, [])} for user in people.select_related("profile").order_by("pk")[:2000]],
        })


class PeopleView(APIView):
    """سجل التكريمات: الموظفون في نطاق العرض، مع عدد كتبهم المعتمدة."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        _call(access.require_somewhere, actor=request.user, code=VIEW, request=request._request)
        rows = insights.people(request.user, request.query_params.get("q", "").strip()).order_by("-approved", "profile__display_name", "pk")
        paginator = Pagination()
        page = paginator.paginate_queryset(rows, request, view=self)
        return paginator.get_paginated_response([{**_person(user), "approved": user.approved} for user in page])


class PersonView(APIView):
    """كتب موظف واحد داخل نطاقك: المعتمدة أولاً، مع ملخص حسب النوع والجهة."""

    permission_classes = [IsAuthenticated]

    def get(self, request, user_id):
        _call(access.require_somewhere, actor=request.user, code=VIEW, request=request._request)
        person, letters = insights.person_letters(request.user, user_id)
        if person is None:
            raise NotFound()
        rows = list(letters.annotate(recipients_count=Count("recipients", distinct=True)).order_by("-letter_date", "-pk"))
        approved = [item for item in rows if item.state == Commendation.State.APPROVED]
        by_kind = {}
        for item in approved:
            by_kind.setdefault(item.kind_id, {**_named(item.kind), "count": 0})["count"] += 1
        return Response({
            "person": _person(person),
            "stats": {"approved": len(approved), "all": len(rows), "by_kind": list(by_kind.values()),
                      "recorded_months": sum(item.kind.seniority_months or 0 for item in approved)},
            "results": [{**_summary(item), "reason": item.reason} for item in rows],
        })


class ReportView(APIView):
    """إحصاءات حسب السنة والنوع والجهة والوحدة والموظف، داخل نطاقك فقط."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        _call(access.require_somewhere, actor=request.user, code=VIEW_REPORTS, request=request._request)
        return Response(insights.report(request.user, request.query_params))


class ExportView(APIView):
    """تصدير CSV (يفتح في Excel بالعربية): صف لكل مستفيد. يُسجَّل التصدير في التدقيق."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        import csv
        import io

        from django.http import HttpResponse
        from django.utils import timezone

        from apps.audit.models import AuditLog
        from apps.audit.services import record_event

        _call(access.require_somewhere, actor=request.user, code=VIEW_REPORTS, request=request._request)
        buffer = io.StringIO()
        writer = csv.writer(buffer)
        writer.writerow(insights.EXPORT_HEADERS)
        count = 0
        for row in insights.export_rows(request.user, request.query_params):
            writer.writerow(row)
            count += 1
        record_event(AuditLog.Action.READ, actor=request.user, request=request._request,
                     changes={"event": "commendations_exported", "rows": count, "filters": dict(request.query_params.items())})
        response = HttpResponse("\ufeff" + buffer.getvalue(), content_type="text/csv; charset=utf-8")
        response["Content-Disposition"] = f'attachment; filename="commendations-{timezone.localdate():%Y%m%d}.csv"'
        response["Cache-Control"] = "private, no-store"
        return response


class AudiencePreviewView(APIView):
    """معاينة المستفيدين قبل الحفظ لـ«كل موظفي وحدة» أو «كل الموظفين»: نفس التوسيع الذي يجري عند الحفظ، دون كتابة."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        _call(access.require_somewhere, actor=request.user, code=REGISTER, request=request._request)
        unit = request.query_params.get("unit", "")
        try:
            ids = insights.audience(request.user, scope=request.query_params.get("scope", "all"),
                                    unit_id=int(unit) if unit.isdigit() else None,
                                    include_subunits=request.query_params.get("subunits") == "true")
        except DjangoValidationError as error:
            raise ValidationError(error.message_dict) from error
        people = staff().filter(pk__in=ids).select_related("profile").order_by("profile__display_name", "pk")
        return Response({"count": len(ids), "people": [_person(user) for user in people[:500]]})
