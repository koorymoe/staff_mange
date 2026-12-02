from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Prefetch
from django.utils import timezone
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, extend_schema_view
from rest_framework import mixins, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import PermissionDenied, ValidationError
from rest_framework.permissions import BasePermission
from rest_framework.response import Response

from apps.profile.models import Profile
from apps.authorization import engine
from apps.institution.views import query_bool, query_id

from . import services
from .models import (
    Organisation,
    OrganisationStructureVersion,
    OrganisationUnit,
    OrganisationUnitType,
    Position,
    PositionAssignment,
    PositionKind,
)
from .serializers import (
    ActivateVersionSerializer,
    AssignmentCreateSerializer,
    AssignmentSerializer,
    CancelAssignmentSerializer,
    EndAssignmentSerializer,
    MoveUnitSerializer,
    OrganisationSerializer,
    PositionCreateSerializer,
    PositionKindSerializer,
    PositionSerializer,
    PositionUpdateSerializer,
    StructureVersionCreateSerializer,
    StructureVersionSerializer,
    UnitCreateSerializer,
    UnitSerializer,
    UnitTypeSerializer,
    UnitUpdateSerializer,
)

# The organisation API. Who decides what, unchanged from the services:
# - building the structure (versions, units, positions, their names and activity): an active superuser — the services
#   take no decision of their own here (the admin was their only door), so this API holds them to that account;
# - activating a structure version: an active superuser (services.activate_structure_version);
# - moving a unit: organisation.move_unit, the engine's (services.move_unit);
# - giving a position: organisation.assign_position, the engine's, never to oneself (services.assign_position);
# - ending or cancelling an assignment: an active superuser (services._locked_assignment).
# Reading the structure is open to an active superuser and to anyone holding an organisation code (they act on it).
UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
REFUSED = OpenApiResponse(description="Refused: not an active superuser, or by the authorization engine.")
NOT_FOUND = OpenApiResponse(description="No such row.")
INVALID = OpenApiResponse(description="The input does not satisfy the structure's rules.")
SUPERUSER_MESSAGE = "بناء الهيكل التنظيمي مقصور على مدير نظام فعّال."


def _is_active_superuser(user):
    return bool(user and user.is_authenticated and user.is_active and user.is_superuser)


class CanReadOrganisation(BasePermission):
    message = "عرض الهيكل التنظيمي لمدير النظام ولمن يحمل صلاحية على الهيكل."

    def has_permission(self, request, view):
        user = request.user
        if not (user and user.is_authenticated):
            return False
        return _is_active_superuser(user) or any(code.startswith("organisation.") for code in engine.held_codes(user))


def _require_superuser(request):
    if not _is_active_superuser(request.user):
        raise PermissionDenied(SUPERUSER_MESSAGE)


def _calling(service, **kwargs):
    try:
        return service(**kwargs)
    except DjangoValidationError as error:
        raise ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages}) from error
    except DjangoPermissionDenied as refused:
        raise PermissionDenied(str(refused)) from refused


def _row(model, pk, field):
    if pk is None:
        return None
    row = model.objects.filter(pk=pk).first()
    if row is None:
        raise ValidationError({field: "لا يوجد سجل بهذا المعرّف."})
    return row


class Reading:
    permission_classes = [CanReadOrganisation]
    pagination_class = None


@extend_schema_view(list=extend_schema(summary="Organisations", responses={200: OrganisationSerializer(many=True), 401: UNAUTHENTICATED, 403: REFUSED}))
class OrganisationViewSet(Reading, mixins.ListModelMixin, viewsets.GenericViewSet):
    queryset = Organisation.objects.order_by("name_en")
    serializer_class = OrganisationSerializer


@extend_schema_view(list=extend_schema(summary="Unit types", responses={200: UnitTypeSerializer(many=True), 401: UNAUTHENTICATED, 403: REFUSED}))
class UnitTypeViewSet(Reading, mixins.ListModelMixin, viewsets.GenericViewSet):
    queryset = OrganisationUnitType.objects.order_by("name_en")
    serializer_class = UnitTypeSerializer


@extend_schema_view(list=extend_schema(summary="Position kinds", responses={200: PositionKindSerializer(many=True), 401: UNAUTHENTICATED, 403: REFUSED}))
class PositionKindViewSet(Reading, mixins.ListModelMixin, viewsets.GenericViewSet):
    queryset = PositionKind.objects.order_by("name_en")
    serializer_class = PositionKindSerializer


@extend_schema_view(
    list=extend_schema(summary="Structure versions", parameters=[OpenApiParameter("organisation", int)],
                       responses={200: StructureVersionSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED}),
)
class StructureVersionViewSet(Reading, mixins.ListModelMixin, viewsets.GenericViewSet):
    serializer_class = StructureVersionSerializer

    def get_queryset(self):
        queryset = OrganisationStructureVersion.objects.order_by("-is_active", "-effective_from", "-pk")
        organisation = query_id(self.request, "organisation")
        return queryset.filter(organisation_id=organisation) if organisation is not None else queryset

    @extend_schema(summary="Create a draft structure version (an active superuser)", request=StructureVersionCreateSerializer,
                   responses={201: StructureVersionSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        _require_superuser(request)
        data = StructureVersionCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        version = OrganisationStructureVersion(
            organisation=_row(Organisation, values["organisation"], "organisation"), name_en=values["name_en"],
            name_ar=values["name_ar"] or None, effective_from=values["effective_from"],
        )
        version = _calling(services.save_structure_version, version=version, actor=request.user, request=request._request)
        return Response(StructureVersionSerializer(version).data, status=status.HTTP_201_CREATED)

    @extend_schema(summary="Activate a version, archiving the current one (an active superuser)", request=ActivateVersionSerializer,
                   responses={200: StructureVersionSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def activate(self, request, pk=None):
        version = self.get_object()
        data = ActivateVersionSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        _calling(services.activate_structure_version, version=version, effective_from=data.validated_data["effective_from"],
                 actor=request.user, request=request._request)
        return Response(StructureVersionSerializer(OrganisationStructureVersion.objects.get(pk=version.pk)).data)


@extend_schema_view(
    list=extend_schema(summary="Units", parameters=[OpenApiParameter("structure_version", int), OpenApiParameter("is_active", bool)],
                       responses={200: UnitSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED}),
)
class UnitViewSet(Reading, mixins.ListModelMixin, viewsets.GenericViewSet):
    serializer_class = UnitSerializer
    http_method_names = ["get", "post", "patch", "head", "options"]

    def get_queryset(self):
        queryset = OrganisationUnit.objects.order_by("name_en", "pk")
        version = query_id(self.request, "structure_version")
        if version is not None:
            queryset = queryset.filter(structure_version_id=version)
        is_active = query_bool(self.request, "is_active")
        if is_active is not None:
            queryset = queryset.filter(is_active=is_active)
        return queryset

    def _unit(self, unit):
        return Response(UnitSerializer(OrganisationUnit.objects.get(pk=unit.pk)).data)

    @extend_schema(summary="Create a unit (an active superuser)", request=UnitCreateSerializer,
                   responses={201: UnitSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        _require_superuser(request)
        data = UnitCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        unit = _calling(
            services.create_unit, actor=request.user, request=request._request,
            structure_version=_row(OrganisationStructureVersion, values["structure_version"], "structure_version"),
            unit_type=_row(OrganisationUnitType, values["unit_type"], "unit_type"),
            parent=_row(OrganisationUnit, values["parent"], "parent"),
            code=values["code"], name_en=values["name_en"], name_ar=values["name_ar"] or None,
        )
        return Response(UnitSerializer(unit).data, status=status.HTTP_201_CREATED)

    @extend_schema(summary="Rename or retype a unit (an active superuser)", request=UnitUpdateSerializer,
                   responses={200: UnitSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    def partial_update(self, request, pk=None):
        _require_superuser(request)
        unit = self.get_object()
        data = UnitUpdateSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        for name, value in data.validated_data.items():
            if name == "unit_type":
                value = _row(OrganisationUnitType, value, "unit_type")
            setattr(unit, name, value or None if name == "name_ar" else value)
        _calling(services.update_unit, unit=unit, actor=request.user, request=request._request)
        return self._unit(unit)

    def _set_active(self, request, active):
        _require_superuser(request)
        unit = self.get_object()
        if active:
            unit.is_active = True
            _calling(services.update_unit, unit=unit, actor=request.user, request=request._request)
        else:
            _calling(services.deactivate_unit, unit=unit, actor=request.user, request=request._request)
        return self._unit(unit)

    @extend_schema(summary="Deactivate a unit (an active superuser)", request=None,
                   responses={200: UnitSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def deactivate(self, request, pk=None):
        return self._set_active(request, False)

    @extend_schema(summary="Reactivate a unit (an active superuser)", request=None,
                   responses={200: UnitSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def reactivate(self, request, pk=None):
        return self._set_active(request, True)

    @extend_schema(summary="Move a unit under another parent (organisation.move_unit)", request=MoveUnitSerializer,
                   responses={200: UnitSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def move(self, request, pk=None):
        unit = self.get_object()
        data = MoveUnitSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        parent = _row(OrganisationUnit, data.validated_data["parent"], "parent")
        _calling(services.move_unit, unit=unit, new_parent=parent, actor=request.user, request=request._request)
        return self._unit(unit)


def _current_assignments():
    today = timezone.localdate()
    return Prefetch(
        "assignments",
        queryset=PositionAssignment.objects.filter(services._in_period(today)).select_related("profile"),
        to_attr="current_assignments",
    )


@extend_schema_view(
    list=extend_schema(summary="Positions, with their current holders", parameters=[OpenApiParameter("unit", int), OpenApiParameter("is_active", bool)],
                       responses={200: PositionSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED}),
)
class PositionViewSet(Reading, mixins.ListModelMixin, viewsets.GenericViewSet):
    serializer_class = PositionSerializer
    http_method_names = ["get", "post", "patch", "head", "options"]

    def get_queryset(self):
        queryset = Position.objects.order_by("sort_order", "name_en", "pk").prefetch_related(_current_assignments())
        unit = query_id(self.request, "unit")
        if unit is not None:
            queryset = queryset.filter(unit_id=unit)
        is_active = query_bool(self.request, "is_active")
        if is_active is not None:
            queryset = queryset.filter(is_active=is_active)
        return queryset

    def _position(self, position):
        return Response(PositionSerializer(self.get_queryset().get(pk=position.pk)).data)

    @extend_schema(summary="Create a position (an active superuser)", request=PositionCreateSerializer,
                   responses={201: PositionSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        _require_superuser(request)
        data = PositionCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = dict(data.validated_data)
        values["kind"] = _row(PositionKind, values["kind"], "kind")
        values["unit"] = _row(OrganisationUnit, values["unit"], "unit")
        values["parent"] = _row(Position, values["parent"], "parent")
        values["name_ar"] = values["name_ar"] or None
        position = _calling(services.create_position, actor=request.user, request=request._request, **values)
        return Response(PositionSerializer(self.get_queryset().get(pk=position.pk)).data, status=status.HTTP_201_CREATED)

    @extend_schema(summary="Change a position (an active superuser)", request=PositionUpdateSerializer,
                   responses={200: PositionSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    def partial_update(self, request, pk=None):
        _require_superuser(request)
        position = Position.objects.get(pk=self.get_object().pk)
        data = PositionUpdateSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        for name, value in data.validated_data.items():
            if name == "kind":
                value = _row(PositionKind, value, "kind")
            elif name == "parent":
                value = _row(Position, value, "parent")
            elif name == "name_ar":
                value = value or None
            setattr(position, name, value)
        _calling(services.update_position, position=position, actor=request.user, request=request._request)
        return self._position(position)

    def _set_active(self, request, active):
        _require_superuser(request)
        position = Position.objects.get(pk=self.get_object().pk)
        position.is_active = active
        _calling(services.update_position, position=position, actor=request.user, request=request._request)
        return self._position(position)

    @extend_schema(summary="Deactivate a position (an active superuser)", request=None,
                   responses={200: PositionSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def deactivate(self, request, pk=None):
        return self._set_active(request, False)

    @extend_schema(summary="Reactivate a position (an active superuser)", request=None,
                   responses={200: PositionSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def reactivate(self, request, pk=None):
        return self._set_active(request, True)


@extend_schema_view(
    list=extend_schema(
        summary="Position assignments",
        parameters=[OpenApiParameter("position", int), OpenApiParameter("user", int), OpenApiParameter("is_active", bool)],
        responses={200: AssignmentSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED},
    ),
)
class AssignmentViewSet(Reading, mixins.ListModelMixin, viewsets.GenericViewSet):
    serializer_class = AssignmentSerializer

    def get_queryset(self):
        queryset = PositionAssignment.objects.select_related("profile__user", "position", "organisation_unit").order_by(
            "-is_active", "-start_date", "-pk"
        )
        position = query_id(self.request, "position")
        if position is not None:
            queryset = queryset.filter(position_id=position)
        user = query_id(self.request, "user")
        if user is not None:
            queryset = queryset.filter(profile__user_id=user)
        is_active = query_bool(self.request, "is_active")
        if is_active is not None:
            queryset = queryset.filter(is_active=is_active)
        return queryset

    def _assignment(self, assignment):
        return Response(AssignmentSerializer(self.get_queryset().get(pk=assignment.pk)).data)

    @extend_schema(summary="Give someone a position (organisation.assign_position; never oneself)", request=AssignmentCreateSerializer,
                   responses={201: AssignmentSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        data = AssignmentCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        profile = Profile.objects.filter(user_id=values["user"]).first()
        if profile is None:
            raise ValidationError({"user": "لا يوجد حساب بهذا المعرّف."})
        assignment = _calling(
            services.assign_position, actor=request.user, request=request._request, profile=profile,
            position=_row(Position, values["position"], "position"), start_date=values["start_date"],
            end_date=values["end_date"], assignment_type=values["assignment_type"],
            organisation_unit=_row(OrganisationUnit, values["organisation_unit"], "organisation_unit"),
        )
        return Response(AssignmentSerializer(self.get_queryset().get(pk=assignment.pk)).data, status=status.HTTP_201_CREATED)

    @extend_schema(summary="End an assignment (an active superuser; today by default)", request=EndAssignmentSerializer,
                   responses={200: AssignmentSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def end(self, request, pk=None):
        assignment = self.get_object()
        data = EndAssignmentSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        _calling(services.end_assignment, actor=request.user, assignment=assignment, end_date=data.validated_data["end_date"],
                 request=request._request)
        return self._assignment(assignment)

    @extend_schema(summary="Cancel an assignment recorded in error (an active superuser), with its reason", request=CancelAssignmentSerializer,
                   responses={200: AssignmentSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def cancel(self, request, pk=None):
        assignment = self.get_object()
        data = CancelAssignmentSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        _calling(services.cancel_assignment, actor=request.user, assignment=assignment, reason=data.validated_data["reason"],
                 request=request._request)
        return self._assignment(assignment)
