from django.urls import path
from rest_framework.routers import SimpleRouter

from .manage import AccessView, AliasesView, AliasView, ChoicesView, ManageItemView, ManageView, StudySitesView

from .views import InstitutionLeadershipPositionViewSet, InstitutionTypeViewSet, InstitutionViewSet

router = SimpleRouter()
router.register("types", InstitutionTypeViewSet, basename="institution-type")
router.register("leadership-positions", InstitutionLeadershipPositionViewSet, basename="institution-leadership-position")
router.register("", InstitutionViewSet, basename="institution")

urlpatterns = [
    path("choices/", ChoicesView.as_view(), name="institution-choices"),
    path("manage/access/", AccessView.as_view(), name="institution-manage-access"),
    path("manage/", ManageView.as_view(), name="institution-manage"),
    path("manage/<int:pk>/", ManageItemView.as_view(), name="institution-manage-item"),
    path("manage/<int:pk>/aliases/", AliasesView.as_view(), name="institution-manage-aliases"),
    path("manage/<int:pk>/aliases/<int:alias_id>/", AliasView.as_view(), name="institution-manage-alias"),
    path("study-sites/", StudySitesView.as_view(), name="institution-study-sites"),
    *router.urls,
]
