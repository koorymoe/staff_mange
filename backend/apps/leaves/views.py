"""واجهات API للإجازات. كل قرار صلاحية في الخدمات أو هنا على الخادم؛ الواجهة الأمامية تُخفي فقط."""

import datetime
from decimal import Decimal, InvalidOperation

from django.contrib.auth import get_user_model
from django.core.exceptions import ObjectDoesNotExist, PermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db import transaction
from django.db.models import Count, Q, Sum
from django.http import FileResponse
from rest_framework import status
from rest_framework.exceptions import NotFound, ValidationError
from rest_framework.parsers import FormParser, JSONParser, MultiPartParser
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.accounts.models import UserType
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.organisation.models import OrganisationUnit

from . import access, balance, calendar, codes, privacy, reach, rules, services
from .models import (
    NOT_IMPLEMENTED_KEYS, RULE_HELP, Holiday, LeaveAttachment, LeaveProfile, LeaveRequest, LeaveRule, LeaveSettings, LeaveType, LedgerEntry, RuleKey,
    RuleSource, WorkWeek,
)

User = get_user_model()


# --- أدوات ---

def _messages(error):
    return error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages}


class LeavesAPI(APIView):
    permission_classes = [IsAuthenticated]

    def handle_exception(self, exc):
        if isinstance(exc, DjangoValidationError):
            exc = ValidationError(_messages(exc))
        elif isinstance(exc, ObjectDoesNotExist):
            exc = NotFound("غير موجود.")
        return super().handle_exception(exc)


def _date(value, field, required=True):
    if value in (None, ""):
        if required:
            raise ValidationError({field: ["التاريخ مطلوب."]})
        return None
    try:
        return datetime.date.fromisoformat(str(value))
    except ValueError as error:
        raise ValidationError({field: ["تاريخ غير صالح (YYYY-MM-DD)."]}) from error


def _decimal(value, field, required=False):
    if value in (None, ""):
        if required:
            raise ValidationError({field: ["القيمة مطلوبة."]})
        return None
    try:
        return Decimal(str(value))
    except (InvalidOperation, ValueError) as error:
        raise ValidationError({field: ["رقم غير صالح."]}) from error


def _int(value, field):
    try:
        return int(value)
    except (TypeError, ValueError) as error:
        raise ValidationError({field: ["معرّف غير صالح."]}) from error


def _person(user):
    if user is None:
        return None
    profile = getattr(user, "profile", None)
    return {"id": user.pk, "name": (getattr(profile, "name", "") or user.get_username()), "employee_number": getattr(user, "employee_number", "") or None}


def _type(kind, eligibility=None):
    return {
        "id": kind.pk, "code": kind.code, "name_ar": kind.name_ar, "name_en": kind.name_en, "description": kind.description,
        "is_active": kind.is_active, "unit": kind.unit, "allows_half_day": kind.allows_half_day, "has_balance": kind.has_balance,
        "deducts": kind.deducts, "balance_from": kind.balance_from_id, "excludes_weekends": kind.excludes_weekends,
        "excludes_holidays": kind.excludes_holidays, "requires_document": kind.requires_document, "document_note": kind.document_note,
        "allows_past": kind.allows_past, "sensitive": kind.sensitive, "workflow_code": kind.workflow_code,
        "user_types": [row.pk for row in kind.user_types.all()], "sort_order": kind.sort_order,
        "eligibility": eligibility,
    }


def _rule(rule):
    return {
        "id": rule.pk, "leave_type": rule.leave_type_id, "key": rule.key, "key_label": rule.get_key_display(), "value": str(rule.value),
        "user_type": rule.user_type_id, "source": rule.source, "source_label": rule.get_source_display(), "binding": rule.binding,
        "reference_number": rule.reference_number, "reference_date": rule.reference_date, "issuer": rule.issuer,
        "description": rule.description, "effective_from": rule.effective_from, "effective_to": rule.effective_to,
        "status": rule.status, "supersedes": rule.supersedes_id, "created_by": _person(rule.created_by),
        "approved_by": _person(rule.approved_by), "approved_at": rule.approved_at, "status_reason": rule.status_reason,
    }


def _request(row, actor, *, detail=False, routing=False):
    instance = services.instance_of(row)
    shown = services.current_status(row, instance)
    sensitive_ok = access.sees_sensitive(actor, row)
    kind = row.leave_type
    # النوع الحساس لغير المخوّل: لا رقم ولا رمز ولا اسم (الرقم يكشف الاسم عبر قائمة الأنواع العامة).
    data = {
        "id": row.pk, "leave_type": {"id": kind.pk if sensitive_ok else None, "code": kind.code if sensitive_ok else None,
                                     "name_ar": privacy.type_label(kind, sensitive_ok), "unit": kind.unit,
                                     **({"sensitive": kind.sensitive} if sensitive_ok else {})},
        "requester": _person(row.requester.user), "organisation_unit": {"id": row.organisation_unit_id, "name": row.organisation_unit.name_ar or row.organisation_unit.name_en},
        "start_date": row.start_date, "end_date": row.end_date, "part": row.part, "hours": row.hours, "amount": str(row.amount),
        "status": shown, "created_at": row.created_at, "decided_at": row.decided_at, "round": row.round,
        "mine": access.is_owner(actor, row), "workflow_instance": getattr(instance, "pk", None),
    }
    if (detail or routing) and shown == LeaveRequest.Status.PENDING:
        # للعرض فقط: لا تغيّر حالة المهمة ولا الطلب.
        data["routing"] = reach.routing_state(instance)
    if detail:
        data["reason"] = row.reason if sensitive_ok else None
        data["sensitive_hidden"] = not sensitive_ok
        data["attachments"] = [{"id": item.pk, "name": item.original_name, "size": item.size, "content_type": item.content_type,
                                "created_at": item.created_at} for item in row.attachments.all()] if sensitive_ok else []
        data["rules_snapshot"] = row.rules_snapshot if sensitive_ok else {}
        data["history"] = _history(actor, instance, sensitive_ok)
        data["can_resubmit"] = data["mine"] and shown == LeaveRequest.Status.RETURNED
        data["can_withdraw"] = data["mine"] and shown in LeaveRequest.OPEN and instance is not None and _can_withdraw(instance, actor)
        data["open_task"] = _open_task(actor, instance)
    return data


HIDDEN_COMMENT = "تعليق محجوب (نوع إجازة حساس)."


def _history(actor, instance, sensitive_ok=True):
    """تعليقات الموافقين على طلب حساس تُحجب في العرض لغير المخوّل؛ الأصل في WorkflowEvent لا يُمسّ."""
    if instance is None:
        return []
    from apps.workflow.models import WorkflowEvent

    events = WorkflowEvent.objects.filter(instance=instance).select_related("actor__profile", "to_step", "from_step").order_by("created_at", "pk")
    return [{"type": event.event_type, "action": event.action, "step": getattr(event.to_step, "name_ar", None) or getattr(event.to_step, "name_en", None),
             "actor": _person(event.actor), "comment": event.comment if sensitive_ok or not event.comment else HIDDEN_COMMENT,
             "at": event.created_at} for event in events]


def _can_withdraw(instance, actor):
    from apps.workflow.services.runtime import can_withdraw

    try:
        return bool(can_withdraw(instance, actor))
    except Exception:  # noqa: BLE001 — للعرض فقط؛ الخادم يقرر عند السحب
        return False


def _open_task(actor, instance):
    """مهمة سير العمل المفتوحة التي ينفّذها هذا المستخدم (للانتقال إلى صفحة الإجراء)."""
    if instance is None:
        return None
    from apps.workflow.services.queries import actionable_tasks

    task = actionable_tasks(actor).filter(instance=instance).first()
    return getattr(task, "pk", None)


# --- الموظف ---

def _leave_workflows():
    from apps.workflow.models import DefinitionStatus, WorkflowDefinition

    from .workflow_subject import LEAVE

    rows = WorkflowDefinition.objects.filter(subject_type=LEAVE.key, status=DefinitionStatus.ACTIVE).order_by("code")
    return [{"code": row.code, "name": str(row)} for row in rows]


class OptionsView(LeavesAPI):
    def get(self, request):
        actor = request.user
        profile = services.leave_profile(actor)
        # خيارات نموذج الطلب: النوع الحساس لمن هو مؤهل للتقديم عليه فقط. أصحاب صلاحيات القواعد يرونه في فهرس الأنواع (types/).
        types = []
        for kind in LeaveType.objects.filter(is_active=True).prefetch_related("user_types"):
            reason = services.eligibility(actor, kind) or ""
            if kind.sensitive and reason:
                continue
            types.append(_type(kind, reason))
        manage = {code.split(".", 1)[1]: access.holds(actor, code) for code in codes.LEAVE_CODES}
        return Response({
            "types": types,
            "units": [{"id": unit.pk, "name": unit.name_ar or unit.name_en} for unit in services.allowed_units(actor)],
            "profile": None if profile is None else {"user_type": profile.user_type_id, "service_start": profile.service_start},
            "user_types": [{"id": row.pk, "name": row.name, "code": row.code} for row in UserType.objects.filter(is_active=True).order_by("name")],
            # مسارات الموافقة المنشورة للإجازات: يختار منها المسؤول لكل نوع (لا جهة مثبتة في الكود)
            "workflows": _leave_workflows(),
            "rule_keys": [{"key": key, "label": label, "help": RULE_HELP.get(key, "")} for key, label in RuleKey.choices
                          if key not in NOT_IMPLEMENTED_KEYS],
            "rule_sources": [{"key": key, "label": label} for key, label in RuleSource.choices],
            "can": manage,
            # لـ superuser الفعّال فقط: رموز الإجازات الناقصة في الفهرس (لا تجاوز بلا رمز؛ تُضاف بـ add_permission_codes).
            "catalog_missing": access.missing_codes() if access.active_superuser(actor) else [],
        })


def _own_sensitive_relevant(user, kind, state):
    """رصيد المستخدم نفسه من نوع حساس يظهر له فقط إن كان مؤهلاً له أو له رصيد مُعدّ منه."""
    return not kind.sensitive or state["configured"] or not services.eligibility(user, kind)


def _shows_balance(actor, user, kind, year):
    if not kind.sensitive:
        return True
    if actor.pk == user.pk:
        return _own_sensitive_relevant(user, kind, balance.summary(user, kind, year))
    return access.can_see_sensitive(actor, user)


class BalanceView(LeavesAPI):
    def get(self, request):
        year = _int(request.query_params.get("year") or balance.today_year(), "year")
        rows = []
        for kind in LeaveType.objects.filter(is_active=True, has_balance=True):
            state = balance.summary(request.user, kind, year)
            if not _own_sensitive_relevant(request.user, kind, state):
                continue
            rows.append({"leave_type": {"id": kind.pk, "name_ar": kind.name_ar, "unit": kind.unit},
                         **{key: (str(value) if isinstance(value, Decimal) else value) for key, value in state.items()}})
        return Response({"year": year, "balances": rows})


def _usable_type(actor, value):
    kind = LeaveType.objects.filter(pk=_int(value, "leave_type")).first()
    if kind is not None and kind.sensitive and services.eligibility(actor, kind):
        return None
    return kind


class PreviewView(LeavesAPI):
    """يحسب المدة ويتحقق دون حفظ (للنموذج)."""

    def get(self, request):
        params = request.query_params
        kind = _usable_type(request.user, params.get("leave_type"))
        if kind is None:
            raise NotFound("نوع غير موجود.")
        start, end = _date(params.get("start_date"), "start_date"), _date(params.get("end_date") or params.get("start_date"), "end_date")
        part = params.get("part") or LeaveRequest.Part.FULL
        hours = _decimal(params.get("hours"), "hours")
        profile = services._profile(request.user)
        try:
            amount, snapshot = services.validate(request.user, profile, kind, start, end, part, hours, files_count=99)
        except DjangoValidationError as error:
            return Response({"ok": False, "errors": _messages(error)})
        state = balance.summary(request.user, kind.balance_type, start.year) if kind.deducts else None
        # المعاينة تقول ما سيقوله التقديم نفسه عن الرصيد (غير مُعدّ، سنة مغلقة، لا يكفي)، لا «مقبول» ثم رفض.
        if state is not None:
            if balance.is_closed(request.user, kind.balance_type, start.year):
                return Response({"ok": False, "errors": {"start_date": ["سنة الرصيد %d مغلقة لهذا النوع." % start.year]}})
            if not state["configured"]:
                return Response({"ok": False, "errors": {"leave_type": ["لم يُعتمد لك رصيد من هذا النوع لسنة %d بعد." % start.year]}})
            if state["available"] < amount:
                return Response({"ok": False, "errors": {"leave_type": ["الرصيد المتاح (%s) لا يكفي (%s)." % (state["available"], amount)]}})
        return Response({"ok": True, "amount": str(amount), "unit": kind.unit,
                         "balance": None if state is None else {key: str(value) if isinstance(value, Decimal) else value for key, value in state.items()},
                         "rules": snapshot})


class RequestsView(LeavesAPI):
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def get(self, request):
        box = request.query_params.get("box") or "mine"
        rows = access.visible(request.user).select_related("leave_type", "requester__user__profile", "organisation_unit")
        if box == "mine":
            rows = rows.filter(requester__user=request.user)
        else:
            rows = _filter(rows.exclude(requester__user=request.user), request.query_params, request.user)
        return Response([_request(row, request.user, routing=box != "mine") for row in rows.order_by("-created_at")[:200]])

    def post(self, request):
        data = request.data
        kind = _usable_type(request.user, data.get("leave_type"))
        unit = OrganisationUnit.objects.filter(pk=_int(data.get("organisation_unit"), "organisation_unit")).first()
        if kind is None:
            raise ValidationError({"leave_type": ["نوع غير موجود."]})
        row, _instance = services.submit(
            actor=request.user, leave_type=kind, organisation_unit=unit, start_date=_date(data.get("start_date"), "start_date"),
            end_date=_date(data.get("end_date") or data.get("start_date"), "end_date"), part=data.get("part") or LeaveRequest.Part.FULL,
            hours=_decimal(data.get("hours"), "hours"), reason=data.get("reason", ""), files=request.FILES.getlist("files"), request=request)
        return Response(_request(row, request.user, detail=True), status=status.HTTP_201_CREATED)


def _filter(rows, params, actor):
    if params.get("status") in LeaveRequest.Status.values:
        rows = rows.filter(status=params["status"])
    if (params.get("leave_type") or "").isdigit():
        rows = rows.filter(leave_type_id=int(params["leave_type"]))
        kind = LeaveType.objects.filter(pk=int(params["leave_type"])).first()
        if kind is not None and kind.sensitive:
            # بلا هذا تكشف التصفية بنوع حساس أصحابه؛ لغير المخوّل تطابق نتيجتها نتيجة رقم غير موجود (قائمة فارغة).
            rows = rows.filter(requester__user__in=User.objects.filter(access.sensitive_people_q(actor)).values("pk"))
    if (params.get("unit") or "").isdigit():
        rows = rows.filter(organisation_unit_id=int(params["unit"]))
    if params.get("from"):
        rows = rows.filter(end_date__gte=_date(params["from"], "from"))
    if params.get("to"):
        rows = rows.filter(start_date__lte=_date(params["to"], "to"))
    text = (params.get("q") or "").strip()[:80]
    if text:
        rows = rows.filter(Q(requester__display_name__icontains=text) | Q(requester__user__username__icontains=text)
                           | Q(requester__user__employee_number__icontains=text))
    return rows


class RequestView(LeavesAPI):
    def get(self, request, pk):
        return Response(_request(access.get_visible(request.user, pk), request.user, detail=True))


class RequestActionView(LeavesAPI):
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def post(self, request, pk, action):
        row = access.get_visible(request.user, pk)
        data = request.data
        if action == "resubmit":
            row = services.resubmit(actor=request.user, row=row, start_date=_date(data.get("start_date"), "start_date", False),
                                    end_date=_date(data.get("end_date"), "end_date", False), part=data.get("part") or None,
                                    hours=_decimal(data.get("hours"), "hours"), reason=data.get("reason"),
                                    files=request.FILES.getlist("files"), request=request)
        elif action == "withdraw":
            services.withdraw(actor=request.user, row=row, reason=data.get("reason", ""), request=request)
            row.refresh_from_db()
        else:
            raise NotFound()
        return Response(_request(row, request.user, detail=True))


class AttachmentView(LeavesAPI):
    def get(self, request, pk):
        item = LeaveAttachment.objects.select_related("request__leave_type", "request__requester__user").filter(pk=pk).first()
        if item is None or not access.visible(request.user).filter(pk=item.request_id).exists():
            raise NotFound("غير موجود.")
        if not access.sees_sensitive(request.user, item.request):
            raise PermissionDenied("مرفق حساس؛ لا تملك الاطلاع عليه.")
        record_event(AuditLog.Action.READ, actor=request.user, target=item, request=request,
                     changes={"event": "leave_attachment_opened", "request": item.request_id, "sensitive": item.request.leave_type.sensitive})
        response = FileResponse(item.file.open("rb"), as_attachment=True, filename=item.original_name, content_type=item.content_type)
        response["Cache-Control"] = "private, no-store"
        response["X-Content-Type-Options"] = "nosniff"
        return response


# --- الإدارة: الأنواع ---

TYPE_FIELDS = ("code", "name_ar", "name_en", "description", "is_active", "unit", "allows_half_day", "has_balance", "deducts",
               "excludes_weekends", "excludes_holidays", "requires_document", "document_note", "allows_past",
               "workflow_code", "sort_order")


def _save_type(request, kind=None):
    access.require_code(request.user, codes.MANAGE_TYPES, request)
    data = request.data
    kind = kind or LeaveType()
    before = {field: getattr(kind, field) for field in TYPE_FIELDS} if kind.pk else {}
    for field in TYPE_FIELDS:
        if field in data:
            setattr(kind, field, data[field])
    if "balance_from" in data:
        kind.balance_from = LeaveType.objects.filter(pk=data["balance_from"]).first() if data["balance_from"] else None
    try:
        kind.full_clean(exclude=["user_types"])
    except DjangoValidationError as error:
        raise ValidationError(_messages(error)) from error
    with transaction.atomic():
        kind.save()
        if "user_types" in data:
            kind.user_types.set(UserType.objects.filter(pk__in=data.get("user_types") or []))
        after = {field: getattr(kind, field) for field in TYPE_FIELDS}
        changes = {key: {"old": str(before.get(key)), "new": str(value)} for key, value in after.items() if before.get(key) != value}
        record_event(AuditLog.Action.UPDATE if before else AuditLog.Action.CREATE, actor=request.user, target=kind, request=request,
                     changes={"event": "leave_type", **changes, "user_types": [row.pk for row in kind.user_types.all()]})
    return kind


class TypesView(LeavesAPI):
    def get(self, request):
        # قراءة فقط لمن يصوغ القواعد أو يعتمدها (يحتاج رؤية الأنواع)؛ الإنشاء والتعديل لمدير الأنواع وحده.
        rows = LeaveType.objects.prefetch_related("user_types")
        if not access.sees_type_catalog(request.user):
            access.require_code(request.user, codes.MANAGE_TYPES, request)
            rows = rows.filter(sensitive=False)
        return Response([_type(kind) for kind in rows])

    def post(self, request):
        return Response(_type(_save_type(request)), status=status.HTTP_201_CREATED)


class TypeView(LeavesAPI):
    def patch(self, request, pk):
        access.require_code(request.user, codes.MANAGE_TYPES, request)
        rows = LeaveType.objects.all() if access.sees_type_catalog(request.user) else LeaveType.objects.filter(sensitive=False)
        return Response(_type(_save_type(request, rows.get(pk=pk))))


# --- الإدارة: القواعد ---

def _rule_input(data):
    out = {}
    for field in ("key", "value", "source", "reference_number", "issuer", "description"):
        if field in data:
            out[field] = data[field]
    if "user_type" in data:
        out["user_type"] = UserType.objects.filter(pk=data["user_type"]).first() if data["user_type"] else None
    if "supersedes" in data:
        out["supersedes"] = LeaveRule.objects.filter(pk=data["supersedes"]).first() if data["supersedes"] else None
    for field in ("effective_from", "effective_to", "reference_date"):
        if field in data:
            out[field] = _date(data[field], field, required=field == "effective_from")
    return out


class RulesView(LeavesAPI):
    def get(self, request):
        if not (access.holds(request.user, codes.MANAGE_RULES) or access.holds(request.user, codes.APPROVE_RULES)):
            access.require_code(request.user, codes.MANAGE_RULES, request)
        rows = LeaveRule.objects.select_related("created_by__profile", "approved_by__profile")
        if (request.query_params.get("leave_type") or "").isdigit():
            rows = rows.filter(leave_type_id=int(request.query_params["leave_type"]))
        return Response([_rule(rule) for rule in rows])

    def post(self, request):
        access.require_code(request.user, codes.MANAGE_RULES, request)
        kind = LeaveType.objects.get(pk=_int(request.data.get("leave_type"), "leave_type"))
        rule = rules.create_rule(actor=request.user, leave_type=kind, request=request, **_rule_input(request.data))
        return Response(_rule(rule), status=status.HTTP_201_CREATED)


class RuleView(LeavesAPI):
    def get(self, request, pk):
        access.require_code(request.user, codes.MANAGE_RULES, request)
        rule = LeaveRule.objects.get(pk=pk)
        return Response({**_rule(rule), "events": [{"action": event.action, "actor": _person(event.actor), "changes": event.changes,
                                                     "reason": event.reason, "at": event.created_at} for event in rule.events.select_related("actor__profile")]})

    def patch(self, request, pk):
        access.require_code(request.user, codes.MANAGE_RULES, request)
        return Response(_rule(rules.update_draft(actor=request.user, rule=LeaveRule.objects.get(pk=pk), request=request,
                                                 **_rule_input(request.data))))


class RuleActionView(LeavesAPI):
    def post(self, request, pk, action):
        access.require_code(request.user, codes.APPROVE_RULES, request)
        rule = LeaveRule.objects.get(pk=pk)
        if action == "approve":
            rule = rules.approve(actor=request.user, rule=rule, reason=request.data.get("reason", ""), request=request)
        elif action == "retire":
            rule = rules.retire(actor=request.user, rule=rule, reason=request.data.get("reason", ""),
                                reference=request.data.get("reference", ""), request=request)
        else:
            raise NotFound()
        return Response(_rule(rule))


# --- الإدارة: التقويم والإعدادات ---

class HolidaysView(LeavesAPI):
    def get(self, request):
        year = request.query_params.get("year")
        rows = Holiday.objects.all()
        if year and year.isdigit():
            rows = rows.filter(date__year=int(year))
        weeks = WorkWeek.objects.all()
        return Response({"holidays": [{"id": row.pk, "date": row.date, "name": row.name, "source_note": row.source_note,
                                       "is_active": row.is_active} for row in rows],
                         "workweeks": [{"id": row.pk, "weekend_days": row.weekend_days, "effective_from": row.effective_from,
                                        "source_note": row.source_note} for row in weeks]})

    def post(self, request):
        access.require_code(request.user, codes.MANAGE_TYPES, request)
        data = request.data
        if data.get("kind") == "workweek":
            days = sorted({int(day) for day in data.get("weekend_days") or [] if str(day).isdigit() and 0 <= int(day) <= 6})
            week = WorkWeek.objects.create(weekend_days=days, effective_from=_date(data.get("effective_from"), "effective_from"),
                                           source_note=(data.get("source_note") or "").strip(), created_by=request.user)
            record_event(AuditLog.Action.CREATE, actor=request.user, target=week, request=request,
                         changes={"event": "leave_workweek", "weekend_days": days, "from": str(week.effective_from)})
            return Response({"id": week.pk}, status=status.HTTP_201_CREATED)
        name = (data.get("name") or "").strip()
        if not name:
            raise ValidationError({"name": ["اسم المناسبة مطلوب."]})
        day = _date(data.get("date"), "date")
        if Holiday.objects.filter(date=day, is_active=True).exists():
            raise ValidationError({"date": ["توجد عطلة فعّالة في هذا التاريخ."]})
        row = Holiday.objects.create(date=day, name=name, source_note=(data.get("source_note") or "").strip())
        record_event(AuditLog.Action.CREATE, actor=request.user, target=row, request=request,
                     changes={"event": "leave_holiday", "date": str(day), "name": name})
        return Response({"id": row.pk}, status=status.HTTP_201_CREATED)


class HolidayView(LeavesAPI):
    def patch(self, request, pk):
        access.require_code(request.user, codes.MANAGE_TYPES, request)
        row = Holiday.objects.get(pk=pk)
        before = {"name": row.name, "is_active": row.is_active}
        if "name" in request.data:
            row.name = (request.data["name"] or "").strip() or row.name
        if "is_active" in request.data:
            row.is_active = bool(request.data["is_active"])
        row.save()
        record_event(AuditLog.Action.UPDATE, actor=request.user, target=row, request=request,
                     changes={"event": "leave_holiday", "before": before, "after": {"name": row.name, "is_active": row.is_active}})
        return Response({"id": row.pk})


class SettingsView(LeavesAPI):
    def get(self, request):
        return Response({"remind_after_days": LeaveSettings.current().remind_after_days})

    def put(self, request):
        access.require_code(request.user, codes.MANAGE_TYPES, request)
        row = LeaveSettings.current()
        value = request.data.get("remind_after_days")
        row.remind_after_days = None if value in (None, "") else max(1, _int(value, "remind_after_days"))
        row.save()
        record_event(AuditLog.Action.UPDATE, actor=request.user, target=row, request=request, changes={"remind_after_days": row.remind_after_days})
        return Response({"remind_after_days": row.remind_after_days})


# --- الإدارة: الموظفون والأرصدة ---

def _staff(actor):
    return User.objects.filter(access.people_q(actor, codes.MANAGE_BALANCES), is_active=True).select_related("profile")


class EmployeesView(LeavesAPI):
    def get(self, request):
        if not access.holds(request.user, codes.MANAGE_BALANCES):
            access.require_code(request.user, codes.MANAGE_BALANCES, request)
        text = (request.query_params.get("q") or "").strip()[:80]
        rows = _staff(request.user)
        if text:
            rows = rows.filter(Q(profile__display_name__icontains=text) | Q(username__icontains=text) | Q(employee_number__icontains=text))
        year = _int(request.query_params.get("year") or balance.today_year(), "year")
        kinds = list(LeaveType.objects.filter(has_balance=True))
        profiles = {row.user_id: row for row in LeaveProfile.objects.filter(user__in=rows)}
        out = []
        for user in rows.order_by("profile__display_name", "pk")[:100]:
            profile = profiles.get(user.pk)
            out.append({**_person(user), "profile": None if profile is None else {"user_type": profile.user_type_id,
                                                                                 "service_start": profile.service_start, "source_note": profile.source_note},
                        "balances": [{"leave_type": kind.pk, **{key: str(value) if isinstance(value, Decimal) else value
                                                                for key, value in balance.summary(user, kind, year).items()}}
                                     for kind in kinds if _shows_balance(request.user, user, kind, year)]})
        return Response({"year": year, "employees": out})


class EmployeeProfileView(LeavesAPI):
    def put(self, request, user_id):
        user = User.objects.get(pk=user_id)
        access.require_on_user(request.user, codes.MANAGE_BALANCES, user, request)
        data = request.data
        user_type = UserType.objects.filter(pk=data.get("user_type")).first() if data.get("user_type") else None
        start = _date(data.get("service_start"), "service_start", required=False)
        note = (data.get("source_note") or "").strip()
        if (user_type or start) and not note:
            raise ValidationError({"source_note": ["سند البيانات (رقم أمر التعيين أو الكتاب) مطلوب."]})
        with transaction.atomic():
            profile, _created = LeaveProfile.objects.select_for_update().get_or_create(user=user)
            before = {"user_type": profile.user_type_id, "service_start": str(profile.service_start), "source_note": profile.source_note}
            profile.user_type, profile.service_start, profile.source_note, profile.updated_by = user_type, start, note, request.user
            profile.save()
            record_event(AuditLog.Action.UPDATE, actor=request.user, target=profile, request=request, changes={
                "event": "leave_profile", "user": user.pk, "before": before,
                "after": {"user_type": profile.user_type_id, "service_start": str(profile.service_start), "source_note": note}})
        return Response({"user_type": profile.user_type_id, "service_start": profile.service_start, "source_note": profile.source_note})


class BalanceActionView(LeavesAPI):
    def post(self, request, action):
        data = request.data
        kind = LeaveType.objects.get(pk=_int(data.get("leave_type"), "leave_type"))
        year = _int(data.get("year"), "year")
        if action in ("opening", "adjust"):
            user = User.objects.get(pk=_int(data.get("user"), "user"))
            access.require_on_user(request.user, codes.MANAGE_BALANCES, user, request)
            if kind.sensitive and not access.can_see_sensitive(request.user, user):
                raise LeaveType.DoesNotExist()
            amount = _decimal(data.get("amount"), "amount", required=True)
            if action == "opening":
                entry = balance.set_opening(actor=request.user, user=user, balance_type=kind, year=year, amount=amount,
                                            reference=data.get("reference"), note=data.get("note", ""), request=request)
            else:
                entry = balance.adjust(actor=request.user, user=user, balance_type=kind, year=year, amount=amount,
                                       reference=data.get("reference"), note=data.get("note", ""), request=request)
            return Response({"id": entry.pk, **{key: str(value) if isinstance(value, Decimal) else value
                                                 for key, value in balance.summary(user, kind, year).items()}}, status=status.HTTP_201_CREATED)
        if action in ("grant", "close-year"):
            ids = [_int(value, "users") for value in (data.get("users") or [])]
            users = list(_staff(request.user).filter(pk__in=ids)) if ids else []
            if kind.sensitive:
                users = [user for user in users if access.can_see_sensitive(request.user, user)]
            if not users:
                raise ValidationError({"users": ["اختر موظفين من نطاقك."]})
            if action == "grant":
                done, refused = balance.grant_annual(actor=request.user, balance_type=kind, year=year, users=users, request=request)
            else:
                done, refused = balance.close_year(actor=request.user, balance_type=kind, year=year, users=users, request=request)
            return Response({"done": done, "refused": refused})
        raise NotFound()


class LedgerView(LeavesAPI):
    def get(self, request):
        params = request.query_params
        user = User.objects.get(pk=_int(params.get("user"), "user"))
        if user.pk != request.user.pk:
            access.require_on_user(request.user, codes.MANAGE_BALANCES, user, request)
        kind = LeaveType.objects.get(pk=_int(params.get("leave_type"), "leave_type"))
        if kind.sensitive and not access.can_see_sensitive(request.user, user):
            raise LeaveType.DoesNotExist()
        year = _int(params.get("year") or balance.today_year(), "year")
        rows = balance.history(user, kind, year).select_related("created_by__profile")
        return Response([{"id": row.pk, "kind": row.kind, "kind_label": row.get_kind_display(), "amount": str(row.amount),
                          "request": row.request_id, "rule": row.rule_id, "reference": row.reference, "note": row.note,
                          "by": _person(row.created_by), "at": row.created_at} for row in rows])


class ReportView(LeavesAPI):
    def get(self, request):
        if not access.holds(request.user, codes.VIEW_REPORTS):
            access.require_code(request.user, codes.VIEW_REPORTS, request)
        year = _int(request.query_params.get("year") or balance.today_year(), "year")
        people = User.objects.filter(access.people_q(request.user, codes.VIEW_REPORTS)).values("pk")
        rows = LeaveRequest.objects.filter(requester__user__in=people, start_date__year=year)
        # الأنواع الحساسة لا تظهر إطلاقاً لغير المخوّل: لا صف، ولا في الإجمالي، ولا في تجميع الوحدات.
        rows = rows.filter(Q(leave_type__sensitive=False)
                           | Q(requester__user__in=User.objects.filter(access.sensitive_people_q(request.user)).values("pk")))
        counts = {"requests": Count("pk"), "approved": Count("pk", filter=Q(status="APPROVED")), "pending": Count("pk", filter=Q(status="PENDING")),
                  "rejected": Count("pk", filter=Q(status="REJECTED")), "days": Sum("amount", filter=Q(status="APPROVED"))}
        by_type = sorted(rows.values("leave_type__name_ar", "leave_type__unit").annotate(**counts), key=lambda row: -row["requests"])
        by_unit = rows.filter(status="APPROVED").values("organisation_unit__name_ar").annotate(
            requests=Count("pk"), days=Sum("amount")).order_by("-days")[:15]
        return Response({"year": year, "total": rows.count(),
                         "by_type": [{**row, "days": str(row["days"] or 0)} for row in by_type],
                         "by_unit": [{**row, "days": str(row["days"] or 0)} for row in by_unit]})


class DashboardView(LeavesAPI):
    def get(self, request):
        from . import dashboard

        return Response(dashboard.build(request.user, request.query_params))


class DashboardExportView(LeavesAPI):
    """ملف Excel لما تعرضه اللوحة للمستخدم نفسه (النطاق والخصوصية نفسهما). يُسجَّل التصدير في التدقيق."""

    def get(self, request):
        from django.http import HttpResponse

        from . import dashboard

        content, name = dashboard.export(request.user, request.query_params)
        record_event(AuditLog.Action.READ, actor=request.user, target=None, request=request,
                     changes={"event": "leave_dashboard_exported", "period": request.query_params.get("period"),
                              "unit": request.query_params.get("unit")})
        response = HttpResponse(content, content_type="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
        response["Content-Disposition"] = f'attachment; filename="{name}"'
        response["Cache-Control"] = "private, no-store"
        return response


__all__ = ["calendar", "LedgerEntry"]


# --- متابعة الرصيد غير المستخدم ---

def _policy(row):
    return {"id": row.pk, "leave_type": row.leave_type_id, "name": row.name, "period_count": row.period_count,
            "period_unit": row.period_unit, "min_usage": str(row.min_usage), "min_basis": row.min_basis, "starts_on": row.starts_on,
            "notify_employee": row.notify_employee, "is_active": row.is_active,
            "notify_users": [_person(user) for user in row.notify_users.select_related("profile")]}


def _save_policy(request, row=None):
    from .models import UsagePolicy

    access.require_code(request.user, codes.MANAGE_TYPES, request)
    data = request.data
    count = _int(data.get("period_count"), "period_count")
    unit = data.get("period_unit")
    minimum = _decimal(data.get("min_usage"), "min_usage", required=True)
    errors = {}
    if count < 1:
        errors["period_count"] = ["طول الفترة 1 على الأقل."]
    if unit not in UsagePolicy.Unit.values:
        errors["period_unit"] = ["اختر الوحدة."]
    basis = data.get("min_basis") or UsagePolicy.Basis.FIXED
    if basis not in UsagePolicy.Basis.values:
        errors["min_basis"] = ["اختر طريقة تحديد الحد."]
    if minimum <= 0:
        errors["min_usage"] = ["الحد أكبر من صفر."]
    elif basis == UsagePolicy.Basis.ENTITLEMENT and minimum > 100:
        errors["min_usage"] = ["النسبة من 1 إلى 100."]
    if basis == UsagePolicy.Basis.ENTITLEMENT and unit != UsagePolicy.Unit.YEAR:
        errors["period_unit"] = ["النسبة من الاستحقاق السنوي تحتاج فترة بالسنوات."]
    if errors:
        raise ValidationError(errors)
    values = {"leave_type": LeaveType.objects.get(pk=_int(data.get("leave_type"), "leave_type")), "period_count": count,
              "period_unit": unit, "min_usage": minimum, "min_basis": basis, "starts_on": _date(data.get("starts_on"), "starts_on"),
              "name": (data.get("name") or "").strip()[:150], "notify_employee": bool(data.get("notify_employee", True)),
              "is_active": bool(data.get("is_active", True))}
    watchers = list(User.objects.filter(pk__in=[_int(v, "notify_users") for v in (data.get("notify_users") or [])], is_active=True))
    with transaction.atomic():
        if row is None:
            row = UsagePolicy.objects.create(created_by=request.user, **values)
            action = AuditLog.Action.CREATE
        else:
            for key, value in values.items():
                setattr(row, key, value)
            row.save()
            action = AuditLog.Action.UPDATE
        row.notify_users.set(watchers)
        record_event(action, actor=request.user, target=row, request=request, changes={
            "event": "leave_usage_policy", **{k: str(v) for k, v in values.items()}, "notify_users": [u.pk for u in watchers]})
    return row


class UsagePoliciesView(LeavesAPI):
    def get(self, request):
        from .models import UsagePolicy

        access.require_code(request.user, codes.MANAGE_TYPES, request)
        return Response([_policy(row) for row in UsagePolicy.objects.select_related("leave_type")])

    def post(self, request):
        return Response(_policy(_save_policy(request)), status=status.HTTP_201_CREATED)


class UsagePolicyView(LeavesAPI):
    def put(self, request, pk):
        from .models import UsagePolicy

        return Response(_policy(_save_policy(request, UsagePolicy.objects.get(pk=pk))))

    def delete(self, request, pk):
        """حذف قاعدة لم تُنتج تنبيهات. ما له تنبيهات سابقة يُوقَف بدل الحذف حتى يبقى سجل القرارات."""
        from .models import UsagePolicy

        access.require_code(request.user, codes.MANAGE_TYPES, request)
        row = UsagePolicy.objects.filter(pk=pk).first()
        if row is None:
            raise NotFound()
        if row.alerts.exists():
            raise ValidationError({"detail": "لهذه القاعدة تنبيهات وقرارات سابقة، فلا تُحذف حتى يبقى سجلها. أوقفها (ألغِ «فعّالة») بدل الحذف."})
        with transaction.atomic():
            record_event(AuditLog.Action.DELETE, actor=request.user, target=row, request=request, changes={
                "event": "leave_usage_policy_deleted", "leave_type": row.leave_type_id, "name": row.name,
                "rule": f"{row.min_usage} {row.min_basis} / {row.period_count} {row.period_unit} from {row.starts_on}"})
            row.delete()
        return Response(status=status.HTTP_204_NO_CONTENT)


class UsagePeopleView(LeavesAPI):
    """اختيار من يُشعَر (أي حساب فعّال، بالاسم أو اسم الدخول)."""

    def get(self, request):
        access.require_code(request.user, codes.MANAGE_TYPES, request)
        text = (request.query_params.get("q") or "").strip()[:80]
        if len(text) < 2:
            return Response([])
        rows = User.objects.filter(Q(profile__display_name__icontains=text) | Q(username__icontains=text), is_active=True)
        return Response([_person(user) for user in rows.select_related("profile").order_by("username")[:20]])


def _alert(row):
    return {"id": row.pk, "policy": row.policy_id, "leave_type": row.policy.leave_type.name_ar, "person": _person(row.user),
            "period_start": row.period_start, "period_end": row.period_end, "used": str(row.used), "expected": str(row.expected),
            "decision": row.decision, "decision_label": row.get_decision_display(),
            "compensated_amount": str(row.compensated_amount) if row.compensated_amount is not None else None,
            "money": str(row.money) if row.money is not None else None, "reference": row.reference, "note": row.note,
            "decided_by": _person(row.decided_by) if row.decided_by_id else None, "decided_at": row.decided_at}


class UsageAlertsView(LeavesAPI):
    def get(self, request):
        from .models import UsageAlert

        if not access.holds(request.user, codes.MANAGE_BALANCES):
            access.require_code(request.user, codes.MANAGE_BALANCES, request)
        rows = UsageAlert.objects.select_related("policy__leave_type", "user__profile", "decided_by__profile")
        if not access.superuser_for(request.user, codes.MANAGE_BALANCES):
            rows = rows.filter(user__in=_staff(request.user))
        wanted = request.query_params.get("decision")
        if wanted:
            rows = rows.filter(decision=wanted)
        return Response([_alert(row) for row in rows[:300]])


class UsageDecideView(LeavesAPI):
    def post(self, request, pk):
        from . import usage
        from .models import UsageAlert

        row = UsageAlert.objects.select_related("user").get(pk=pk)
        access.require_on_user(request.user, codes.MANAGE_BALANCES, row.user, request)
        data = request.data
        done = usage.decide(actor=request.user, alert=row, decision=data.get("decision"),
                            amount=_decimal(data.get("amount"), "amount"), money=_decimal(data.get("money"), "money"),
                            reference=data.get("reference", ""), note=data.get("note", ""), request=request)
        return Response(_alert(UsageAlert.objects.select_related("policy__leave_type", "user__profile", "decided_by__profile").get(pk=done.pk)))
