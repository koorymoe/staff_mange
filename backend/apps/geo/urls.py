from rest_framework.routers import SimpleRouter

from .views import (
    AdministrativeDivisionTypeViewSet,
    AdministrativeDivisionViewSet,
    ContinentViewSet,
    CountryViewSet,
    LocalityViewSet,
)

router = SimpleRouter()
router.register("continents", ContinentViewSet, basename="geo-continent")
router.register("countries", CountryViewSet, basename="geo-country")
router.register("division-types", AdministrativeDivisionTypeViewSet, basename="geo-division-type")
router.register("administrative-divisions", AdministrativeDivisionViewSet, basename="geo-administrative-division")
router.register("localities", LocalityViewSet, basename="geo-locality")

urlpatterns = router.urls
