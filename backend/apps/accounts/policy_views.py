from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Count
from drf_spectacular.utils import OpenApiResponse, extend_schema, extend_schema_view
from rest_framework import mixins, serializers, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import PermissionDenied, ValidationError
from rest_framework.permissions import BasePermission
from rest_framework.response import Response

from .models import Policy
from .services import policy_management

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
REFUSED = OpenApiResponse(description="Not an active superuser.")
NOT_FOUND = OpenApiResponse(description="No such policy version.")
INVALID = OpenApiResponse(description="The versioning rules do not allow it.")


class IsActiveSuperuser(BasePermission):
    message = policy_management.NOT_ALLOWED_MESSAGE

    def has_permission(self, request, view):
        user = request.user
        return bool(user and user.is_authenticated and user.is_active and user.is_superuser)


class ManagedPolicySerializer(serializers.ModelSerializer):
    acceptance_count = serializers.IntegerField(read_only=True)

    class Meta:
        model = Policy
        fields = ["id", "code", "title", "content", "version", "is_required", "is_active", "published_at", "created_at", "acceptance_count"]
        read_only_fields = fields


class PolicyCreateSerializer(serializers.Serializer):
    code = serializers.SlugField(max_length=64)
    title = serializers.CharField(max_length=200)
    content = serializers.CharField()
    is_required = serializers.BooleanField(required=False, default=True)


class PolicyEditSerializer(serializers.Serializer):
    title = serializers.CharField(max_length=200, required=False)
    content = serializers.CharField(required=False)
    is_required = serializers.BooleanField(required=False)


def _calling(service, **kwargs):
    try:
        return service(**kwargs)
    except DjangoValidationError as error:
        raise ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages}) from error
    except DjangoPermissionDenied as refused:
        raise PermissionDenied(str(refused)) from refused


@extend_schema_view(
    list=extend_schema(summary="Every policy version, with how many accepted it",
                       responses={200: ManagedPolicySerializer(many=True), 401: UNAUTHENTICATED, 403: REFUSED}),
    retrieve=extend_schema(summary="One policy version", responses={200: ManagedPolicySerializer, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND}),
)
class ManagedPolicyViewSet(mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):
    permission_classes = [IsActiveSuperuser]
    queryset = Policy.objects.all()
    serializer_class = ManagedPolicySerializer
    pagination_class = None
    http_method_names = ["get", "post", "patch", "head", "options"]

    def get_queryset(self):
        return Policy.objects.annotate(acceptance_count=Count("acceptances")).order_by("code", "-version")

    def _policy(self, row):
        return Response(ManagedPolicySerializer(self.get_queryset().get(pk=row.pk)).data)

    @extend_schema(summary="Create a policy (its first version, as a draft)", request=PolicyCreateSerializer,
                   responses={201: ManagedPolicySerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        data = PolicyCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        row = _calling(policy_management.create_policy, actor=request.user, request=request._request, **data.validated_data)
        return Response(ManagedPolicySerializer(self.get_queryset().get(pk=row.pk)).data, status=status.HTTP_201_CREATED)

    @extend_schema(summary="Edit a draft (a published version never changes)", request=PolicyEditSerializer,
                   responses={200: ManagedPolicySerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    def partial_update(self, request, pk=None):
        draft = self.get_object()
        data = PolicyEditSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        row = _calling(policy_management.edit_draft, actor=request.user, draft=draft, request=request._request, **data.validated_data)
        return self._policy(row)

    @extend_schema(summary="Publish this draft", request=None,
                   responses={200: ManagedPolicySerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def publish(self, request, pk=None):
        row = _calling(policy_management.publish, actor=request.user, draft=self.get_object(), request=request._request)
        return self._policy(row)

    @extend_schema(summary="Draft the next version of this policy", request=None,
                   responses={201: ManagedPolicySerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"], url_path="next-version", url_name="next-version")
    def next_version(self, request, pk=None):
        row = _calling(policy_management.create_next_version, actor=request.user, code=self.get_object().code, request=request._request)
        return Response(ManagedPolicySerializer(self.get_queryset().get(pk=row.pk)).data, status=status.HTTP_201_CREATED)

    def _set_active(self, request, active):
        row = _calling(policy_management.set_active, actor=request.user, code=self.get_object().code, active=active, request=request._request)
        return self._policy(row)

    @extend_schema(summary="Suspend the policy (every version)", request=None,
                   responses={200: ManagedPolicySerializer, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def suspend(self, request, pk=None):
        return self._set_active(request, False)

    @extend_schema(summary="Reactivate the policy (every version)", request=None,
                   responses={200: ManagedPolicySerializer, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def reactivate(self, request, pk=None):
        return self._set_active(request, True)
