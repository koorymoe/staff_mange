from django.core.exceptions import ValidationError as DjangoValidationError
from drf_spectacular.utils import OpenApiResponse, extend_schema, extend_schema_view
from rest_framework import mixins, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import ValidationError
from rest_framework.response import Response

from apps.organisation.models import Position

from . import services
from .models import Correspondence, CorrespondenceType
from .serializers import (
    CorrespondenceNoteSerializer,
    CorrespondenceSerializer,
    CorrespondenceTypeSerializer,
    SendCorrespondenceSerializer,
)

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
NOT_FOUND = OpenApiResponse(description="No such letter in this account's inbox.")
REFUSED = OpenApiResponse(description="The engine refused, or the account does not hold the position; recorded.")
INVALID = OpenApiResponse(description="The input, the route or the letter's state does not allow it.")
ACTION_RESPONSES = {200: CorrespondenceSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND}


def _invalid(error):
    if hasattr(error, "error_dict"):
        return ValidationError(error.message_dict)
    body = {"detail": error.messages}
    codes = [item.code for item in error.error_list if getattr(item, "code", None)]
    if codes:
        body["code"] = codes[0]
    return ValidationError(body)


def _calling(service, **kwargs):
    try:
        return service(**kwargs)
    except DjangoValidationError as error:
        raise _invalid(error) from error


def _resolve(model, pk, field):
    if pk is None:
        return None
    row = model.objects.filter(pk=pk).first()
    if row is None:
        raise ValidationError({field: "لا يوجد سجل بهذا المعرّف."})
    return row


@extend_schema_view(
    list=extend_schema(summary="The letters at the positions this account holds and may read", responses={200: CorrespondenceSerializer(many=True), 401: UNAUTHENTICATED}),
    retrieve=extend_schema(summary="One letter of the inbox, with its route", responses={200: CorrespondenceSerializer, 401: UNAUTHENTICATED, 404: NOT_FOUND}),
)
class CorrespondenceViewSet(mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):
    serializer_class = CorrespondenceSerializer
    pagination_class = None
    http_method_names = ["get", "post", "head", "options"]

    def get_queryset(self):
        return services.inbox(
            self.request.user,
            Correspondence.objects.select_related("sender_position", "requested_target_position", "current_recipient_position")
            .prefetch_related("route_steps"),
        ).order_by("-created_at", "-pk")

    @extend_schema(summary="Send a letter", request=SendCorrespondenceSerializer,
                   responses={201: CorrespondenceSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        data = SendCorrespondenceSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        letter = _calling(
            services.send_correspondence, actor=request.user, request=request._request,
            sender_position=_resolve(Position, values["sender_position"], "sender_position"),
            target_position=_resolve(Position, values["target_position"], "target_position"),
            subject=values["subject"], body=values["body"],
            correspondence_type=_resolve(CorrespondenceType, values["correspondence_type"], "correspondence_type"),
        )
        return Response(CorrespondenceSerializer(letter).data, status=status.HTTP_201_CREATED)

    def _note(self, request):
        data = CorrespondenceNoteSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        return data.validated_data["note"]

    def _act(self, request, service):
        letter = _calling(service, actor=request.user, correspondence=self.get_object(), note=self._note(request),
                          request=request._request)
        return Response(CorrespondenceSerializer(letter).data)

    @extend_schema(summary="Forward to the next computed stop", request=CorrespondenceNoteSerializer, responses=ACTION_RESPONSES)
    @action(detail=True, methods=["post"])
    def forward(self, request, pk=None):
        return self._act(request, services.forward_correspondence)

    @extend_schema(summary="Return one step back, with a reason", request=CorrespondenceNoteSerializer, responses=ACTION_RESPONSES)
    @action(detail=True, methods=["post"], url_path="return", url_name="return")
    def return_(self, request, pk=None):
        return self._act(request, services.return_correspondence)

    @extend_schema(summary="Close a delivered or returned letter", request=CorrespondenceNoteSerializer, responses=ACTION_RESPONSES)
    @action(detail=True, methods=["post"])
    def close(self, request, pk=None):
        return self._act(request, services.close_correspondence)


@extend_schema_view(list=extend_schema(summary="Active correspondence types", responses={200: CorrespondenceTypeSerializer(many=True), 401: UNAUTHENTICATED}))
class CorrespondenceTypeViewSet(mixins.ListModelMixin, viewsets.GenericViewSet):

    serializer_class = CorrespondenceTypeSerializer
    queryset = CorrespondenceType.objects.filter(is_active=True)
    pagination_class = None
