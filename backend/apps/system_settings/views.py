from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.http import Http404
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, inline_serializer
from rest_framework import serializers, status
from rest_framework.exceptions import PermissionDenied, ValidationError
from rest_framework.permissions import BasePermission
from rest_framework.response import Response
from rest_framework.views import APIView

from . import lookups

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
REFUSED = OpenApiResponse(description="Not an active superuser.")
NOT_FOUND = OpenApiResponse(description="No such kind or row.")
INVALID = OpenApiResponse(description="The row's own validation refused the values.")
ROW = inline_serializer("LookupRow", {"id": serializers.IntegerField(), "code": serializers.CharField(), "is_active": serializers.BooleanField()})
KIND = inline_serializer("LookupKind", {"key": serializers.CharField(), "fields": serializers.ListField(child=serializers.CharField())})
KIND_PARAMETER = OpenApiParameter("kind", str, OpenApiParameter.PATH, enum=list(lookups.LOOKUPS))
ID_PARAMETER = OpenApiParameter("pk", int, OpenApiParameter.PATH)


class IsActiveSuperuser(BasePermission):
    message = lookups.NOT_ALLOWED_MESSAGE

    def has_permission(self, request, view):
        user = request.user
        return bool(user and user.is_authenticated and user.is_active and user.is_superuser)


def _lookup(kind):
    if kind not in lookups.LOOKUPS:
        raise Http404
    return lookups.LOOKUPS[kind]


def _row(lookup, row):
    return {"id": row.pk, "code": row.code, **{name: getattr(row, name) for name in lookup.fields}}


def _values(lookup, data, *, creating):
    if not isinstance(data, dict):
        raise ValidationError({"detail": "يجب إرسال كائن JSON."})
    names = ("code", *lookup.fields) if creating else lookup.fields
    values = {}
    for name in names:
        if name not in data:
            continue
        value = data[name]
        field = lookup.model._meta.get_field(name)
        if field.get_internal_type() == "BooleanField":
            if not isinstance(value, bool):
                raise ValidationError({name: "يجب أن تكون القيمة true أو false."})
        elif value is not None and not isinstance(value, str):
            raise ValidationError({name: "يجب أن تكون القيمة نصاً."})
        values[name] = "" if value is None else value
    if creating and not values.get("code"):
        raise ValidationError({"code": "هذا الحقل مطلوب."})
    return values


def _calling(service, **kwargs):
    try:
        return service(**kwargs)
    except DjangoValidationError as error:
        raise ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages}) from error
    except DjangoPermissionDenied as refused:
        raise PermissionDenied(str(refused)) from refused


class LookupKindsView(APIView):
    permission_classes = [IsActiveSuperuser]

    @extend_schema(operation_id="settings_lookup_kinds", summary="The kinds of reference data, with their editable fields", responses={200: KIND, 401: UNAUTHENTICATED, 403: REFUSED})
    def get(self, request):
        return Response([{"key": key, "fields": list(lookup.fields)} for key, lookup in lookups.LOOKUPS.items()])


class LookupListView(APIView):
    permission_classes = [IsActiveSuperuser]

    @extend_schema(operation_id="settings_lookups_list", summary="A kind's rows", parameters=[KIND_PARAMETER], responses={200: ROW, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    def get(self, request, kind):
        lookup = _lookup(kind)
        return Response([_row(lookup, row) for row in lookup.model.objects.order_by(*lookup.ordering, "pk")])

    @extend_schema(operation_id="settings_lookups_create", summary="Add a row (its code is set once)", parameters=[KIND_PARAMETER], request=ROW,
                   responses={201: ROW, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    def post(self, request, kind):
        lookup = _lookup(kind)
        row = _calling(lookups.create, actor=request.user, kind=kind, values=_values(lookup, request.data, creating=True),
                       request=request._request)
        return Response(_row(lookup, row), status=status.HTTP_201_CREATED)


class LookupDetailView(APIView):
    permission_classes = [IsActiveSuperuser]

    def _get(self, kind, pk):
        lookup = _lookup(kind)
        row = lookup.model.objects.filter(pk=pk).first()
        if row is None:
            raise Http404
        return lookup, row

    @extend_schema(operation_id="settings_lookups_retrieve", summary="One row", parameters=[KIND_PARAMETER, ID_PARAMETER], responses={200: ROW, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    def get(self, request, kind, pk):
        lookup, row = self._get(kind, pk)
        return Response(_row(lookup, row))

    @extend_schema(operation_id="settings_lookups_update", summary="Change a row's names or flags (not its code); is_active false deactivates it",
                   parameters=[KIND_PARAMETER, ID_PARAMETER], request=ROW,
                   responses={200: ROW, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    def patch(self, request, kind, pk):
        lookup, row = self._get(kind, pk)
        row = _calling(lookups.update, actor=request.user, kind=kind, row=row,
                       values=_values(lookup, request.data, creating=False), request=request._request)
        return Response(_row(lookup, row))
