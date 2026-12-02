from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.http import FileResponse
from rest_framework import status
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.parsers import FormParser, JSONParser, MultiPartParser
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.authorization import engine

from . import services
from .codes import MANAGE_TICKET, VIEW_TICKET
from .models import SupportAttachment, SupportTicket


def _calling(service, **kwargs):
    try:
        return service(**kwargs)
    except DjangoValidationError as error:
        raise ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages}) from error
    except DjangoPermissionDenied as refused:
        raise PermissionDenied(str(refused) or "لا تملك صلاحية هذا الإجراء.") from refused


def _choices(model_choices):
    return [{"value": value, "label": label} for value, label in model_choices.choices]


def _sees_all(user):
    held = set(engine.held_codes(user))
    return bool(held & {VIEW_TICKET, MANAGE_TICKET})


def _row(ticket):
    return {"id": ticket.pk, "title": ticket.title, "requester": ticket.requester.name,
            "kind": ticket.kind, "kind_label": ticket.get_kind_display(),
            "section": ticket.section, "section_label": ticket.get_section_display(),
            "priority": ticket.priority, "priority_label": ticket.get_priority_display(),
            "status": ticket.status, "status_label": ticket.get_status_display(),
            "replies": ticket.replies.count(), "created_at": ticket.created_at, "updated_at": ticket.updated_at}


def _visible(user, pk):
    ticket = SupportTicket.objects.select_related("requester").filter(pk=pk).first()
    if ticket is None or not services.can_view(user, ticket):
        raise NotFound()
    return ticket


class OptionsView(APIView):
    """GET: قوائم الاختيار، وهل يرى المستخدم بلاغات الجميع ويديرها."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        held = set(engine.held_codes(request.user))
        return Response({"kinds": _choices(SupportTicket.Kind), "sections": [row for row in _choices(SupportTicket.Section)
                                                                                   if row["value"] in services.allowed_sections(request.user)],
                         "priorities": _choices(SupportTicket.Priority), "statuses": _choices(SupportTicket.Status),
                         "can_view_all": bool(held & {VIEW_TICKET, MANAGE_TICKET}), "can_manage": MANAGE_TICKET in held})


class TicketsView(APIView):
    """GET ?scope=mine|all&status=&kind=: البلاغات، الأسبق أولاً. POST (multipart): بلاغ جديد مع صور اختيارية (images)."""

    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def get(self, request):
        rows = SupportTicket.objects.select_related("requester")
        if request.query_params.get("scope") == "all":
            if not _sees_all(request.user):
                raise PermissionDenied("لا تملك صلاحية رؤية بلاغات الآخرين.")
            seen = set()
            for code in (VIEW_TICKET, MANAGE_TICKET):
                seen |= set(engine.scope_queryset(request.user, code, rows).values_list("pk", flat=True))
            rows = rows.filter(pk__in=seen)
        else:
            rows = rows.filter(requester__user_id=request.user.pk)
        for field in ("status", "kind", "section", "priority"):
            value = request.query_params.get(field)
            if value:
                rows = rows.filter(**{field: value})
        return Response([_row(ticket) for ticket in rows.order_by("created_at", "pk")[:500]])

    def post(self, request):
        data = request.data
        ticket = _calling(services.submit, actor=request.user, kind=data.get("kind", ""), section=data.get("section", ""),
                          priority=data.get("priority") or SupportTicket.Priority.NORMAL, title=data.get("title", ""),
                          body=data.get("body", ""), page=data.get("page", ""), images=request.FILES.getlist("images"),
                          request=request._request)
        return Response(_row(ticket), status=status.HTTP_201_CREATED)


class TicketView(APIView):
    """GET: البلاغ بتفاصيله وردوده وصوره."""

    permission_classes = [IsAuthenticated]

    def get(self, request, pk):
        ticket = _visible(request.user, pk)
        data = _row(ticket)
        data.update({
            "body": ticket.body, "page": ticket.page, "is_mine": ticket.requester.user_id == request.user.pk,
            "can_manage": services.can_manage(request.user, ticket),
            "images": [f"/api/support/{ticket.pk}/images/{row.pk}/" for row in ticket.attachments.all()],
            "thread": [{"id": row.pk, "author": getattr(getattr(row.author, "profile", None), "name", None) or row.author.username,
                        "is_requester": row.author_id == ticket.requester.user_id, "body": row.body,
                        "status_to": row.status_to, "status_to_label": row.get_status_to_display() if row.status_to else "",
                        "created_at": row.created_at} for row in ticket.replies.select_related("author")],
        })
        return Response(data)


class RepliesView(APIView):
    """POST {body, status_to?}: رد على البلاغ؛ تغيير الحالة لفريق الدعم فقط."""

    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        ticket = _visible(request.user, pk)
        _calling(services.reply, actor=request.user, ticket=ticket, body=request.data.get("body", ""),
                 status_to=request.data.get("status_to", ""), request=request._request)
        return TicketView().get(request, pk)


class ImageView(APIView):
    """GET: صورة مرفقة لمن يرى البلاغ."""

    permission_classes = [IsAuthenticated]

    def get(self, request, pk, image_pk):
        ticket = _visible(request.user, pk)
        row = SupportAttachment.objects.filter(pk=image_pk, ticket=ticket).first()
        if row is None:
            raise NotFound()
        response = FileResponse(row.image.open("rb"), content_type=row.content_type)
        response["Cache-Control"] = "private, max-age=3600"
        response["X-Content-Type-Options"] = "nosniff"
        return response
