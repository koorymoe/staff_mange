from rest_framework.routers import DefaultRouter

from .views import DocumentTypeViewSet, DocumentViewSet

router = DefaultRouter()
router.register("types", DocumentTypeViewSet, basename="document-type")
router.register("", DocumentViewSet, basename="document")

urlpatterns = router.urls
