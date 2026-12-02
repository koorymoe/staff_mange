from django.urls import path
from rest_framework.routers import DefaultRouter

from .views import PermissionViewSet, RoleAssignmentViewSet, RoleViewSet, ScopeAnchorsView

router = DefaultRouter()
router.register("permissions", PermissionViewSet, basename="authorization-permission")
router.register("roles", RoleViewSet, basename="authorization-role")
router.register("assignments", RoleAssignmentViewSet, basename="authorization-assignment")
urlpatterns = [path("scope-anchors/", ScopeAnchorsView.as_view(), name="authorization-scope-anchors"), *router.urls]
