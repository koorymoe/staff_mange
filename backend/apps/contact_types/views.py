from django.core.exceptions import ValidationError as DjangoValidationError
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, extend_schema_view
from rest_framework import mixins, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import ValidationError
from rest_framework.response import Response

from apps.accounts.models import PhoneNumber
from apps.profile.models import Profile
from core.query_params import query_bool, query_id

from . import services
from .models import ContactMethod, ContactMethodType
from .serializers import (
    ContactMethodCreateSerializer,
    ContactMethodSerializer,
    ContactMethodTypeSerializer,
    ContactMethodUpdateSerializer,
)

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
NOT_FOUND = OpenApiResponse(description="No such contact method, or not one this account may view.")
REFUSED = OpenApiResponse(description="The authorization engine refused the operation; recorded.")
INVALID = OpenApiResponse(description="The input, or the contact method's state, does not allow it.")
WRITE_RESPONSES = {200: ContactMethodSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND}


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


def _resolve(model, pk, field, message):
    if pk is None:
        return None
    row = model.objects.filter(pk=pk).first()
    if row is None:
        raise ValidationError({field: message})
    return row


@extend_schema_view(
    list=extend_schema(summary="Active contact method types", responses={200: ContactMethodTypeSerializer(many=True), 401: UNAUTHENTICATED}),
)
class ContactMethodTypeViewSet(mixins.ListModelMixin, viewsets.GenericViewSet):

    queryset = ContactMethodType.objects.filter(is_active=True)
    serializer_class = ContactMethodTypeSerializer
    pagination_class = None


@extend_schema_view(
    list=extend_schema(
        summary="Contact methods this account may view",
        parameters=[
            OpenApiParameter("profile", int, description="Only this person's."),
            OpenApiParameter("is_active", bool, description="Active or inactive only; omitted returns both."),
        ],
        responses={200: ContactMethodSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED},
    ),
    retrieve=extend_schema(summary="One contact method", responses={200: ContactMethodSerializer, 401: UNAUTHENTICATED, 404: NOT_FOUND}),
)
class ContactMethodViewSet(mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):
    serializer_class = ContactMethodSerializer
    pagination_class = None

    def get_queryset(self):
        queryset = services.visible_contact_methods(
            self.request.user, ContactMethod.objects.select_related("contact_method_type", "phone_number"),
        )
        if self.action == "list":
            profile_id = query_id(self.request, "profile")
            if profile_id is not None:
                queryset = queryset.filter(profile_id=profile_id)
            is_active = query_bool(self.request, "is_active")
            if is_active is not None:
                queryset = queryset.filter(is_active=is_active)
        return queryset.order_by("-created_at", "-pk")

    @extend_schema(summary="Add a contact method", request=ContactMethodCreateSerializer,
                   responses={201: ContactMethodSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        data = ContactMethodCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        if "profile" in values:
            profile = _resolve(Profile, values["profile"], "profile", "لا يوجد ملف شخصي بهذا المعرّف.")
        else:
            profile = getattr(request.user, "profile", None)
            if profile is None:
                raise ValidationError({"profile": "لا يوجد ملف شخصي لهذا الحساب."})
        contact_method = _calling(
            services.create_contact_method, actor=request.user, request=request._request, profile=profile,
            contact_method_type=_resolve(ContactMethodType, values["contact_method_type"], "contact_method_type", "لا يوجد نوع بهذا المعرّف."),
            value=values["value"], phone_number=_resolve(PhoneNumber, values["phone_number"], "phone_number", "لا يوجد رقم بهذا المعرّف."),
        )
        return Response(ContactMethodSerializer(contact_method).data, status=status.HTTP_201_CREATED)

    @extend_schema(summary="Change a contact method's type, value or phone", request=ContactMethodUpdateSerializer, responses=WRITE_RESPONSES)
    def partial_update(self, request, pk=None):
        contact_method = self.get_object()
        data = ContactMethodUpdateSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        fields = dict(data.validated_data)
        if "contact_method_type" in fields:
            fields["contact_method_type"] = _resolve(ContactMethodType, fields["contact_method_type"], "contact_method_type", "لا يوجد نوع بهذا المعرّف.")
        if "phone_number" in fields:
            fields["phone_number"] = _resolve(PhoneNumber, fields["phone_number"], "phone_number", "لا يوجد رقم بهذا المعرّف.")
        contact_method = _calling(services.update_contact_method, actor=request.user, contact_method=contact_method,
                                  request=request._request, **fields)
        return Response(ContactMethodSerializer(contact_method).data)

    @extend_schema(summary="Deactivate a contact method (it is kept, never removed)", request=None, responses=WRITE_RESPONSES)
    def destroy(self, request, pk=None):
        contact_method = _calling(services.deactivate_contact_method, actor=request.user, contact_method=self.get_object(),
                                  request=request._request)
        return Response(ContactMethodSerializer(contact_method).data)

    @extend_schema(summary="Reactivate a contact method", request=None, responses=WRITE_RESPONSES)
    @action(detail=True, methods=["post"])
    def reactivate(self, request, pk=None):
        contact_method = _calling(services.reactivate_contact_method, actor=request.user, contact_method=self.get_object(),
                                  request=request._request)
        return Response(ContactMethodSerializer(contact_method).data)
