from django.urls import path
from rest_framework.routers import DefaultRouter

from .views import PermissionViewSet, PositionRoleViewSet, RoleAssignmentViewSet, RoleViewSet, ScopeAnchorsView

router = DefaultRouter()
router.register("permissions", PermissionViewSet, basename="authorization-permission")
router.register("roles", RoleViewSet, basename="authorization-role")
router.register("assignments", RoleAssignmentViewSet, basename="authorization-assignment")
router.register("position-roles", PositionRoleViewSet, basename="authorization-position-role")
from .access_views import PermissionHoldersView, PersonAccessView  # noqa: E402
from .condition_views import ConditionActiveView, ConditionLinkDetachView, ConditionLinksView, ConditionsView, DirectPermissionsView  # noqa: E402

urlpatterns = [
    path("scope-anchors/", ScopeAnchorsView.as_view(), name="authorization-scope-anchors"),
    path("people/<int:user_id>/access/", PersonAccessView.as_view(), name="authorization-person-access"),
    path("holders/", PermissionHoldersView.as_view(), name="authorization-holders"),
    path("people/<int:user_id>/direct-permissions/", DirectPermissionsView.as_view(), name="authorization-direct-permissions"),
    path("conditions/", ConditionsView.as_view(), name="authorization-conditions"),
    path("conditions/<int:pk>/<str:state>/", ConditionActiveView.as_view(), name="authorization-condition-active"),
    path("condition-links/", ConditionLinksView.as_view(), name="authorization-condition-links"),
    path("condition-links/<int:pk>/detach/", ConditionLinkDetachView.as_view(), name="authorization-condition-detach"),
    *router.urls,
]
