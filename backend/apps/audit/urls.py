from django.urls import path
from rest_framework.routers import DefaultRouter

from .views import AuditEntryViewSet, AuditFiltersView

router = DefaultRouter()
router.register("entries", AuditEntryViewSet, basename="audit-entry")
urlpatterns = [path("filters/", AuditFiltersView.as_view(), name="audit-filters"), *router.urls]
