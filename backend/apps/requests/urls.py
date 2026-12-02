from django.urls import path

from .views import (
    AllowedUnitsView,
    ManageAudienceView,
    ManageTypesView,
    ManageTypeView,
    ManageWorkflowsView,
    MyRequestsView,
    RequestTypesView,
    RequestView,
    ResubmitView,
    WithdrawView,
)

urlpatterns = [
    path("", MyRequestsView.as_view(), name="requests-mine"),
    path("units/", AllowedUnitsView.as_view(), name="requests-units"),
    path("types/", RequestTypesView.as_view(), name="requests-types"),
    path("manage/types/", ManageTypesView.as_view(), name="requests-manage-types"),
    path("manage/types/<int:pk>/", ManageTypeView.as_view(), name="requests-manage-type"),
    path("manage/audience/", ManageAudienceView.as_view(), name="requests-manage-audience"),
    path("manage/workflows/", ManageWorkflowsView.as_view(), name="requests-manage-workflows"),
    path("<int:pk>/", RequestView.as_view(), name="requests-detail"),
    path("<int:pk>/resubmit/", ResubmitView.as_view(), name="requests-resubmit"),
    path("<int:pk>/withdraw/", WithdrawView.as_view(), name="requests-withdraw"),
]
