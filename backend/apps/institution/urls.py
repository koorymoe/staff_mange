from rest_framework.routers import SimpleRouter

from .views import InstitutionLeadershipPositionViewSet, InstitutionTypeViewSet, InstitutionViewSet

router = SimpleRouter()
router.register("types", InstitutionTypeViewSet, basename="institution-type")
router.register("leadership-positions", InstitutionLeadershipPositionViewSet, basename="institution-leadership-position")
router.register("", InstitutionViewSet, basename="institution")

urlpatterns = router.urls
