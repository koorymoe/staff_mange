import json
import mimetypes

from django.contrib.auth import get_user_model
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Count, Q
from django.http import FileResponse, Http404
from django.shortcuts import get_object_or_404
from rest_framework import mixins, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.accounts.models import UserType
from apps.organisation.models import Position

from . import services
from .models import NotificationAttachment
from .serializers import (
    ComposeSerializer, InboxSerializer, PreviewSerializer, RecipientSerializer, SentSerializer, person,
)

User = get_user_model()


def _invalid(error):
    return ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages})


class Pagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


# --- صندوق الوارد ---

class InboxViewSet(mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):
    serializer_class = InboxSerializer
    pagination_class = Pagination

    def get_queryset(self):
        queryset = services.inbox(self.request.user)
        if self.action != "list":
            return queryset
        view = self.request.query_params.get("view", "all")
        if view == "unread":
            queryset = queryset.filter(read_at__isnull=True)
        elif view == "important":
            queryset = queryset.exclude(notification__priority="NORMAL")
        elif view == "acknowledge":
            queryset = queryset.filter(notification__requires_acknowledgement=True, acknowledged_at__isnull=True)
        search = self.request.query_params.get("search", "").strip()
        if search:
            queryset = queryset.filter(Q(notification__title__icontains=search) | Q(notification__body__icontains=search))
        source = self.request.query_params.get("source", "").strip()
        if source:  # إشعارات قسم واحد، مثل ?source=halls
            queryset = queryset.filter(notification__source=source)
        return queryset

    @action(detail=False)
    def summary(self, request):
        queryset = services.inbox(request.user)
        return Response({
            "unread": queryset.filter(read_at__isnull=True).count(),
            "pending_acknowledgement": queryset.filter(notification__requires_acknowledgement=True,
                                                       acknowledged_at__isnull=True).count(),
            "latest": InboxSerializer(queryset[:6], many=True).data,
        })

    @action(detail=True, methods=["post"])
    def read(self, request, pk=None):
        return Response(InboxSerializer(services.mark_read(self.get_object(), request)).data)

    @action(detail=True, methods=["post"])
    def acknowledge(self, request, pk=None):
        try:
            return Response(InboxSerializer(services.acknowledge(self.get_object(), request)).data)
        except DjangoValidationError as error:
            raise _invalid(error)

    @action(detail=False, methods=["post"], url_path="read-all")
    def read_all(self, request):
        return Response({"updated": services.mark_all_read(request.user)})


# --- المرسَلة ---

class SentViewSet(mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):
    serializer_class = SentSerializer
    pagination_class = Pagination

    def get_queryset(self):
        queryset = services.sent_queryset(self.request.user).prefetch_related(
            "audiences__unit", "audiences__position", "audiences__user_type", "audiences__user__profile")
        search = self.request.query_params.get("search", "").strip()
        if search and self.action == "list":
            queryset = queryset.filter(title__icontains=search)
        return queryset

    def create(self, request):
        payload, files = request.data, []
        if "payload" in request.data:
            try:
                payload = json.loads(request.data["payload"])
            except (TypeError, ValueError):
                raise ValidationError({"detail": "بيانات التبليغ غير صالحة."})
            files = request.FILES.getlist("attachments")
        data = ComposeSerializer(data=payload)
        data.is_valid(raise_exception=True)
        try:
            notification = services.send_notification(actor=request.user, request=request, attachments=files,
                                                       **data.validated_data)
        except DjangoValidationError as error:
            raise _invalid(error)
        return Response(SentSerializer(self.get_queryset().get(pk=notification.pk)).data, status=201)

    def retrieve(self, request, pk=None):
        notification = self.get_object()
        return Response({**SentSerializer(notification).data, "email": services.email_summary(notification)})

    @action(detail=True)
    def recipients(self, request, pk=None):
        notification = self.get_object()
        queryset = notification.deliveries.select_related("recipient__profile").order_by("read_at", "recipient__username")
        state = request.query_params.get("state")
        if state == "unread":
            queryset = queryset.filter(read_at__isnull=True)
        elif state == "unacknowledged":
            queryset = queryset.filter(acknowledged_at__isnull=True)
        page = self.paginate_queryset(queryset)
        return self.get_paginated_response(RecipientSerializer(page, many=True).data)

    @action(detail=True, methods=["post"])
    def withdraw(self, request, pk=None):
        try:
            services.withdraw(actor=request.user, notification=self.get_object(), request=request)
        except DjangoValidationError as error:
            raise _invalid(error)
        return Response(SentSerializer(self.get_queryset().get(pk=pk)).data)


# --- اختيار الجمهور ---

class AudienceOptionsView(APIView):

    def get(self, request):
        actor = request.user
        if not services.can_send(actor):
            return Response({"can_send": False})
        everyone = services.can_target_everyone(actor)
        units = services.targetable_units(actor).select_related("unit_type")
        unit_ids = list(units.values_list("pk", flat=True))
        members = dict(
            services.current_assignments().filter(organisation_unit_id__in=unit_ids)
            .values("organisation_unit_id").annotate(total=Count("profile", distinct=True))
            .values_list("organisation_unit_id", "total")
        )
        positions = Position.objects.filter(is_active=True)
        positions = positions if everyone else positions.filter(unit_id__in=unit_ids)
        return Response({
            "can_send": True,
            "can_target_everyone": everyone,
            "sender_titles": services.sender_titles(actor),
            "units": [
                {"id": unit.pk, "name": unit.name, "parent": unit.parent_id if unit.parent_id in unit_ids else None,
                 "type": unit.unit_type.name_ar or unit.unit_type.name_en, "members": members.get(unit.pk, 0)}
                for unit in units.order_by("name_en")
            ],
            "positions": [
                {"id": position.pk, "name": position.name_ar or position.name_en,
                 "unit": position.unit.name if position.unit_id else ""}
                for position in positions.select_related("unit").order_by("name_en")
            ],
            "user_types": [
                {"id": user_type.code, "name": user_type.name}
                for user_type in UserType.objects.filter(is_active=True).order_by("name")
            ] if everyone else [],
        })


class AudienceUsersView(APIView):

    def get(self, request):
        actor = request.user
        if not services.can_send(actor):
            return Response([])
        users = User.objects.filter(is_active=True).exclude(pk=actor.pk).select_related("profile")
        if not services.can_target_everyone(actor):
            unit_ids = services.targetable_units(actor).values_list("pk", flat=True)
            holders = services.current_assignments().filter(organisation_unit_id__in=unit_ids)
            users = users.filter(pk__in=holders.values("profile__user_id"))
        search = request.query_params.get("search", "").strip()
        if search:
            users = users.filter(
                Q(username__icontains=search) | Q(profile__display_name__icontains=search)
                | Q(profile__first_name__icontains=search) | Q(profile__last_name__icontains=search)
                | Q(employee_number__icontains=search) | Q(student_number__icontains=search)
            )
        return Response([
            {"id": user.pk, "name": person(user), "username": user.username}
            for user in users.order_by("username")[:20]
        ])


class AudiencePreviewView(APIView):

    def post(self, request):
        data = PreviewSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        try:
            count = services.preview(request.user, data.validated_data["audiences"], request)
        except DjangoValidationError as error:
            raise _invalid(error)
        return Response({"recipients": count})


# --- المرفقات ---

class AttachmentView(APIView):

    def get(self, request, pk):
        attachment = get_object_or_404(NotificationAttachment.objects.select_related("notification"), pk=pk)
        if not services.can_open_attachment(request.user, attachment):
            raise Http404
        try:
            handle = attachment.file.open("rb")
        except FileNotFoundError as missing:
            raise Http404 from missing
        response = FileResponse(handle, as_attachment=request.query_params.get("inline") != "1", filename=attachment.name,
                                content_type=mimetypes.guess_type(attachment.name)[0] or "application/octet-stream")
        response["Cache-Control"] = "private, no-store"
        response["X-Content-Type-Options"] = "nosniff"
        return response
