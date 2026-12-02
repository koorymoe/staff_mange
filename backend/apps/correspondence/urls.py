from rest_framework.routers import DefaultRouter

from .views import CorrespondenceTypeViewSet, CorrespondenceViewSet

router = DefaultRouter()
router.register("letters", CorrespondenceViewSet, basename="correspondence")
router.register("types", CorrespondenceTypeViewSet, basename="correspondence-type")

urlpatterns = router.urls
