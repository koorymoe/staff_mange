from rest_framework.routers import DefaultRouter

from .views import ContactMethodTypeViewSet, ContactMethodViewSet

router = DefaultRouter()
router.register("types", ContactMethodTypeViewSet, basename="contact-method-type")
router.register("", ContactMethodViewSet, basename="contact-method")

urlpatterns = router.urls
