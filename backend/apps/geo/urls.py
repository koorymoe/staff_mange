from django.urls import path
from rest_framework.routers import SimpleRouter

from .management_views import CanManageView, DivisionsView, DivisionView, GeoStatsView, ImportView, MoveView, TreeView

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

urlpatterns = [
    path("stats/<str:source>/", GeoStatsView.as_view(), name="geo-stats"),
    path("manage/access/", CanManageView.as_view(), name="geo-manage-access"),
    path("manage/tree/", TreeView.as_view(), name="geo-manage-tree"),
    path("manage/divisions/", DivisionsView.as_view(), name="geo-manage-divisions"),
    path("manage/divisions/<int:pk>/", DivisionView.as_view(), name="geo-manage-division"),
    path("manage/divisions/<int:pk>/move/", MoveView.as_view(), name="geo-manage-move"),
    path("manage/import/<str:stage>/", ImportView.as_view(), name="geo-manage-import"),
    *router.urls,
]
