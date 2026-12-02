from rest_framework.routers import DefaultRouter

from .views import (
    AssignmentViewSet,
    OrganisationViewSet,
    PositionKindViewSet,
    PositionViewSet,
    StructureVersionViewSet,
    UnitTypeViewSet,
    MembershipTypeViewSet,
    MembershipViewSet,
    UnitViewSet,
)

router = DefaultRouter()
router.register("organisations", OrganisationViewSet, basename="organisation")
router.register("versions", StructureVersionViewSet, basename="organisation-version")
router.register("unit-types", UnitTypeViewSet, basename="organisation-unit-type")
router.register("position-kinds", PositionKindViewSet, basename="organisation-position-kind")
router.register("units", UnitViewSet, basename="organisation-unit")
router.register("positions", PositionViewSet, basename="organisation-position")
router.register("assignments", AssignmentViewSet, basename="organisation-assignment")
router.register("membership-types", MembershipTypeViewSet, basename="organisation-membership-type")
router.register("memberships", MembershipViewSet, basename="organisation-membership")
urlpatterns = router.urls
