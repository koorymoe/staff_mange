import csv
import datetime
import json
from io import StringIO

from django.contrib.contenttypes.models import ContentType
from django.db.models import Count, Q, TextField
from django.db.models.functions import Cast
from django.db.models.functions import TruncDate
from django.http import HttpResponse
from django.utils import timezone
from rest_framework.exceptions import PermissionDenied, ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.views import APIView

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .management_views import _actor_name, _target_label
from .models import User

EXPORT_LIMIT = 10000


def _require_superuser(actor):
    if not (actor and actor.is_authenticated and actor.is_active and actor.is_superuser):
        raise PermissionDenied("سجل الحركة الكلي مقصور على مدير النظام.")


def _date(raw, name):
    if not raw:
        return None
    try:
        return datetime.date.fromisoformat(raw)
    except ValueError:
        raise ValidationError({name: ["تاريخ غير صالح (YYYY-MM-DD)."]})


# --- تصفية السجل الكلي: الإجراء، الحساب (فاعلاً أو هدفاً)، الفترة، والبحث ---

def filtered(params):
    rows = AuditLog.objects.select_related("actor__profile", "target_content_type")
    action = params.get("action") or None
    if action:
        if action not in AuditLog.Action.values:
            raise ValidationError({"action": ["إجراء غير معروف."]})
        rows = rows.filter(action=action)
    user_id = params.get("user") or None
    if user_id:
        if not str(user_id).isdigit():
            raise ValidationError({"user": ["معرّف غير صالح."]})
        user = User.objects.filter(pk=user_id).select_related("profile").first()
        if user is None:
            raise ValidationError({"user": ["لا يوجد حساب بهذا المعرّف."]})
        on_account = Q(target_content_type=ContentType.objects.get_for_model(User), target_object_id=user.pk)
        profile = getattr(user, "profile", None)
        if profile is not None:
            on_account |= Q(target_content_type=ContentType.objects.get_for_model(type(profile)), target_object_id=profile.pk)
        rows = rows.filter(Q(actor=user) | on_account)
    since, until = _date(params.get("date_from"), "date_from"), _date(params.get("date_to"), "date_to")
    if since:
        rows = rows.filter(created_at__date__gte=since)
    if until:
        rows = rows.filter(created_at__date__lte=until)
    search = (params.get("search") or "").strip()
    if search:
        # --- البحث في الفاعل والجهاز ونوع الهدف ونص التفاصيل، وفي اسم الإجراء بالعربي أو برمزه ---
        actions = [code for code, label in AuditLog.Action.choices if search in label or search.upper() in code]
        rows = rows.annotate(details_text=Cast("changes", TextField())).filter(
            Q(actor__username__icontains=search) | Q(actor__profile__display_name__icontains=search)
            | Q(actor__email__icontains=search) | Q(ip_address__icontains=search) | Q(browser__icontains=search)
            | Q(device_name__icontains=search) | Q(target_content_type__model__icontains=search)
            | Q(details_text__icontains=search) | Q(action__in=actions))
    ids = params.get("ids")
    if ids:
        picked = [part for part in str(ids).split(",") if part.strip().isdigit()]
        if not picked:
            raise ValidationError({"ids": ["قائمة غير صالحة."]})
        rows = rows.filter(pk__in=picked)
    return rows.order_by("-created_at")


def row_of(entry):
    changes = entry.changes if isinstance(entry.changes, dict) else {}
    return {
        "id": entry.pk,
        "actor": _actor_name(entry.actor) or "النظام",
        "actor_username": entry.actor.get_username() if entry.actor_id else "",
        "action": entry.action,
        "action_label": entry.get_action_display(),
        "created_at": entry.created_at,
        "target_type": entry.target_content_type.model if entry.target_content_type else "",
        "target_label": _target_label(entry),
        "ip_address": entry.ip_address,
        "device": entry.device_type,
        "os": entry.device_name,
        "browser": entry.browser,
        "event": changes.get("event", ""),
        "details": changes,
    }


class ActivityPagination(PageNumberPagination):
    page_size = 25
    page_size_query_param = "page_size"
    max_page_size = 100


class GlobalActivityView(APIView):
    def get(self, request):
        _require_superuser(request.user)
        rows = filtered(request.query_params)
        since = timezone.now() - datetime.timedelta(days=29)
        summary = {
            "total": rows.count(),
            "by_action": [{"action": item["action"], "label": AuditLog.Action(item["action"]).label, "count": item["n"]}
                          for item in rows.values("action").annotate(n=Count("id")).order_by("-n")],
            "top_actors": [{"username": item["actor__username"] or "", "count": item["n"]}
                           for item in rows.exclude(actor__isnull=True).values("actor__username").annotate(n=Count("id")).order_by("-n")[:5]],
            "per_day": [{"day": item["day"].isoformat(), "count": item["n"]}
                        for item in rows.filter(created_at__gte=since).annotate(day=TruncDate("created_at"))
                        .values("day").annotate(n=Count("id")).order_by("day")],
            "accounts": rows.exclude(actor__isnull=True).values("actor").distinct().count(),
        }
        paginator = ActivityPagination()
        page = paginator.paginate_queryset(rows, request, view=self)
        response = paginator.get_paginated_response([{k: v for k, v in row_of(entry).items() if k != "details"} for entry in page])
        response.data["columns"] = [{"key": key, "label": label} for key, label in COLUMNS]
        response.data["summary"] = summary
        return response


# --- تصدير CSV: كل ما يطابق الفلاتر، أو صفوف محددة بـ ids؛ يُسجَّل التصدير نفسه ---

COLUMNS = (
    ("id", "المعرّف"), ("created_at", "الوقت"), ("actor", "الفاعل"), ("actor_username", "اسم المستخدم"),
    ("action_label", "الإجراء"), ("event", "الحدث"), ("target_type", "نوع الهدف"), ("target_label", "الهدف"),
    ("ip_address", "عنوان IP"), ("device", "الجهاز"), ("os", "النظام"), ("browser", "المتصفح"),
    ("details", "التفاصيل"),
)
DEFAULT_COLUMNS = tuple(key for key, _ in COLUMNS if key != "details")


class ActivityExportView(APIView):
    def get(self, request):
        _require_superuser(request.user)
        rows = filtered(request.query_params)
        total = rows.count()
        if total > EXPORT_LIMIT:
            raise ValidationError({"detail": [f"النتيجة {total} حركة؛ ضيّق الفلاتر إلى {EXPORT_LIMIT} أو أقل."]})
        wanted = [key for key in (request.query_params.get("columns") or "").split(",") if key]
        known = dict(COLUMNS)
        if any(key not in known for key in wanted):
            raise ValidationError({"columns": ["عمود غير معروف."]})
        columns = [(key, known[key]) for key in (wanted or DEFAULT_COLUMNS)]
        buffer = StringIO()
        writer = csv.writer(buffer)
        writer.writerow([label for _, label in columns])
        for entry in rows:
            row = row_of(entry)
            row["created_at"] = timezone.localtime(entry.created_at).strftime("%Y-%m-%d %H:%M:%S")
            row["details"] = json.dumps(row["details"], ensure_ascii=False, default=str) if row["details"] else ""
            writer.writerow(["" if row[key] is None else row[key] for key, _ in columns])
        record_event(AuditLog.Action.READ, actor=request.user, request=request,
                     changes={"event": "activity_exported", "rows": total,
                              "filters": {key: value for key, value in request.query_params.items() if key != "ids"},
                              "selected": bool(request.query_params.get("ids")), "columns": [key for key, _ in columns]})
        stamp = timezone.localtime().strftime("%Y%m%d-%H%M")
        response = HttpResponse("﻿" + buffer.getvalue(), content_type="text/csv; charset=utf-8")
        response["Content-Disposition"] = f'attachment; filename="activity-{stamp}.csv"'
        response["Cache-Control"] = "private, no-store"
        return response
