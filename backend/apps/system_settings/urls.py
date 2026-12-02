from django.urls import path

from .views import LookupDetailView, LookupKindsView, LookupListView

urlpatterns = [
    path("lookups/", LookupKindsView.as_view(), name="settings-lookup-kinds"),
    path("lookups/<slug:kind>/", LookupListView.as_view(), name="settings-lookups"),
    path("lookups/<slug:kind>/<int:pk>/", LookupDetailView.as_view(), name="settings-lookup"),
]
