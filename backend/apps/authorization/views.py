from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Count, Prefetch, Q
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, extend_schema_view, inline_serializer
from rest_framework import mixins, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import PermissionDenied, ValidationError
from rest_framework.permissions import BasePermission
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.profile.models import Profile
from core.query_params import query_bool, query_id
from apps.organisation.models import Organisation, OrganisationUnit, Position, PositionKind

from . import services
from .sections import grouped
from .models import Permission, PositionRole, Role, RoleAssignment, RolePermission
from .serializers import (
    AnchorSerializer,
    PermissionRefSerializer,
    PermissionSectionSerializer,
    PermissionSerializer,
    PositionRoleCreateSerializer,
    PositionRoleSerializer,
    RevokeSerializer,
    RoleAssignmentCreateSerializer,
    RoleAssignmentSerializer,
    RoleCreateSerializer,
    RoleSerializer,
    RoleTemplateSerializer,
)

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
REFUSED = OpenApiResponse(description="Not an active superuser, or refused by the authorization rules.")
NOT_FOUND = OpenApiResponse(description="No such row.")
INVALID = OpenApiResponse(description="The input does not satisfy the authorization rules.")


class IsActiveSuperuser(BasePermission):
    message = str(services.MANAGER_MESSAGE)

    def has_permission(self, request, view):
        user = request.user
        return bool(user and user.is_authenticated and user.is_active and user.is_superuser)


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


class ManagerAPI:
    permission_classes = [IsActiveSuperuser]


@extend_schema_view(list=extend_schema(summary="The permission codes in the database", responses={200: PermissionSerializer(many=True), 401: UNAUTHENTICATED, 403: REFUSED}))
class PermissionViewSet(ManagerAPI, mixins.ListModelMixin, viewsets.GenericViewSet):
    queryset = Permission.objects.order_by("code")
    serializer_class = PermissionSerializer
    pagination_class = None

    @extend_schema(summary="Active permissions grouped by section (the first part of the code)",
                   responses={200: PermissionSectionSerializer(many=True), 401: UNAUTHENTICATED, 403: REFUSED})
    @action(detail=False, methods=["get"])
    def sections(self, request):
        rows = grouped(Permission.objects.filter(is_active=True).order_by("code"))
        return Response([
            {"section": key, "label": label, "count": len(items), "permissions": PermissionSerializer(items, many=True).data}
            for key, label, items in rows
        ])


@extend_schema_view(
    list=extend_schema(summary="Roles, with the permissions each grants", responses={200: RoleSerializer(many=True), 401: UNAUTHENTICATED, 403: REFUSED}),
    retrieve=extend_schema(summary="One role", responses={200: RoleSerializer, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND}),
)
class RoleViewSet(ManagerAPI, mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):
    serializer_class = RoleSerializer
    pagination_class = None

    def get_queryset(self):
        return (
            Role.objects.order_by("code")
            .prefetch_related(Prefetch("role_permissions", queryset=RolePermission.objects.select_related("permission")))
            .annotate(active_assignments=Count("assignments", filter=Q(assignments__is_active=True)))
        )

    def _role(self, role):
        return Response(RoleSerializer(self.get_queryset().get(pk=role.pk)).data)

    @extend_schema(summary="Create a role", request=RoleCreateSerializer,
                   responses={201: RoleSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        data = RoleCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        role = _calling(services.create_role, actor=request.user, request=request._request, **data.validated_data)
        return Response(RoleSerializer(self.get_queryset().get(pk=role.pk)).data, status=status.HTTP_201_CREATED)

    def _permission(self, request):
        data = PermissionRefSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        return _row(Permission, data.validated_data["permission"], "permission")

    @extend_schema(summary="The role grants this permission", request=PermissionRefSerializer,
                   responses={200: RoleSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def grant(self, request, pk=None):
        role = self.get_object()
        _calling(services.grant_role_permission, actor=request.user, role=role, permission=self._permission(request),
                 request=request._request)
        return self._role(role)

    @extend_schema(summary="The role no longer grants this permission (kept as history)", request=PermissionRefSerializer,
                   responses={200: RoleSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def withdraw(self, request, pk=None):
        role = self.get_object()
        permission = self._permission(request)
        link = RolePermission.objects.filter(role=role, permission=permission, is_active=True).first()
        if link is None:
            raise ValidationError({"permission": "هذا الدور لا يمنح هذه الصلاحية."})
        _calling(services.withdraw_role_permission, actor=request.user, role_permission=link, request=request._request)
        return self._role(role)

    @extend_schema(summary="Mark the role as a ready-made template (or not) and set its section", request=RoleTemplateSerializer,
                   responses={200: RoleSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    @action(detail=True, methods=["post"])
    def template(self, request, pk=None):
        role = self.get_object()
        data = RoleTemplateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        _calling(services.set_role_template, actor=request.user, role=role, request=request._request, **data.validated_data)
        return self._role(role)

    @extend_schema(summary="Activate a role", request=None, responses={200: RoleSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    @action(detail=True, methods=["post"])
    def activate(self, request, pk=None):
        role = self.get_object()
        _calling(services.set_role_active, actor=request.user, role=role, is_active=True, request=request._request)
        return self._role(role)

    @extend_schema(summary="Deactivate a role: every grant through it stops", request=None,
                   responses={200: RoleSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    @action(detail=True, methods=["post"])
    def deactivate(self, request, pk=None):
        role = self.get_object()
        _calling(services.set_role_active, actor=request.user, role=role, is_active=False, request=request._request)
        return self._role(role)


@extend_schema_view(
    list=extend_schema(
        summary="Role assignments",
        parameters=[
            OpenApiParameter("role", int, description="Only this role's."),
            OpenApiParameter("user", int, description="Only this account's."),
            OpenApiParameter("is_active", bool, description="Current or ended only; omitted returns both."),
        ],
        responses={200: RoleAssignmentSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED},
    ),
)
class RoleAssignmentViewSet(ManagerAPI, mixins.ListModelMixin, viewsets.GenericViewSet):
    serializer_class = RoleAssignmentSerializer
    pagination_class = None

    def get_queryset(self):
        queryset = RoleAssignment.objects.select_related(
            "role", "profile__user", "scope__organisation", "scope__organisation_unit"
        ).order_by("-is_active", "-valid_from", "-pk")
        if self.action != "list":
            return queryset
        role = query_id(self.request, "role")
        if role is not None:
            queryset = queryset.filter(role_id=role)
        user = query_id(self.request, "user")
        if user is not None:
            queryset = queryset.filter(profile__user_id=user)
        is_active = query_bool(self.request, "is_active")
        if is_active is not None:
            queryset = queryset.filter(is_active=is_active)
        return queryset

    @extend_schema(summary="Give an account a role within a scope", request=RoleAssignmentCreateSerializer,
                   responses={201: RoleAssignmentSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        data = RoleAssignmentCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        role = _row(Role, values["role"], "role")
        profile = Profile.objects.filter(user_id=values["user"]).first()
        if profile is None:
            raise ValidationError({"user": "لا يوجد حساب بهذا المعرّف."})
        scope, _created = _calling(
            services.get_or_create_scope, actor=request.user, request=request._request, scope_type=values["scope_type"],
            organisation=_row(Organisation, values["organisation"], "organisation"),
            organisation_unit=_row(OrganisationUnit, values["organisation_unit"], "organisation_unit"),
        )
        assignment = _calling(
            services.assign_role, actor=request.user, request=request._request, profile=profile, role=role, scope=scope,
            valid_from=values["valid_from"], valid_until=values["valid_until"],
        )
        return Response(RoleAssignmentSerializer(self.get_queryset().get(pk=assignment.pk)).data, status=status.HTTP_201_CREATED)

    @extend_schema(summary="End an assignment now, with its reason (kept as history)", request=RevokeSerializer,
                   responses={200: RoleAssignmentSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def revoke(self, request, pk=None):
        assignment = self.get_object()
        data = RevokeSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        _calling(services.revoke_role, actor=request.user, assignment=assignment, reason=data.validated_data["reason"],
                 request=request._request)
        return Response(RoleAssignmentSerializer(self.get_queryset().get(pk=assignment.pk)).data)


class ScopeAnchorsView(ManagerAPI, APIView):

    @extend_schema(summary="Organisations and units a scope can be anchored to",
                   responses={
                       200: inline_serializer("ScopeAnchors", {"organisations": AnchorSerializer(many=True), "units": AnchorSerializer(many=True)}),
                       401: UNAUTHENTICATED, 403: REFUSED,
                   })
    def get(self, request):
        organisations = Organisation.objects.filter(is_active=True).order_by("name_en")
        units = OrganisationUnit.objects.filter(is_active=True, structure_version__effective_to__isnull=True).order_by("name_en")
        return Response({
            "organisations": AnchorSerializer(organisations.values("id", "code", "name_en", "name_ar"), many=True).data,
            "units": AnchorSerializer(units.values("id", "code", "name_en", "name_ar"), many=True).data,
        })


@extend_schema_view(
    list=extend_schema(
        summary="Roles conferred on whoever holds a position, or any position of a kind",
        responses={200: PositionRoleSerializer(many=True), 401: UNAUTHENTICATED, 403: REFUSED},
    ),
)
class PositionRoleViewSet(ManagerAPI, mixins.ListModelMixin, viewsets.GenericViewSet):
    """ربط المناصب بالأدوار: من يُكلَّف بالمنصب يأخذ الدور بنطاق نسبي إلى وحدة المنصب، ولا يكون عاماً أبداً.
    يُعطَّل ولا يُحذف، والتعطيل يُسقط ما يمنحه فوراً."""

    serializer_class = PositionRoleSerializer
    pagination_class = None

    def get_queryset(self):
        return PositionRole.objects.select_related("role", "position__unit", "position_kind").order_by("-is_active", "role__code", "pk")

    def _link(self, link):
        return Response(PositionRoleSerializer(self.get_queryset().get(pk=link.pk)).data)

    @extend_schema(summary="Confer a role on a position or a position kind", request=PositionRoleCreateSerializer,
                   responses={201: PositionRoleSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        data = PositionRoleCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        link = _calling(
            services.create_position_role, actor=request.user, request=request._request,
            role=_row(Role, values["role"], "role"), scope_type=values["scope_type"],
            position=_row(Position, values["position"], "position"),
            position_kind=_row(PositionKind, values["position_kind"], "position_kind"),
        )
        return Response(PositionRoleSerializer(self.get_queryset().get(pk=link.pk)).data, status=status.HTTP_201_CREATED)

    def _set_active(self, request, is_active):
        link = self.get_object()
        _calling(services.set_position_role_active, actor=request.user, position_role=link, is_active=is_active, request=request._request)
        return self._link(link)

    @extend_schema(summary="Stop conferring (kept as history)", request=None,
                   responses={200: PositionRoleSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def deactivate(self, request, pk=None):
        return self._set_active(request, False)

    @extend_schema(summary="Confer again", request=None,
                   responses={200: PositionRoleSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def activate(self, request, pk=None):
        return self._set_active(request, True)
