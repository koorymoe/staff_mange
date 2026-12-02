from django.urls import path
from rest_framework.routers import DefaultRouter

from .management_views import ManagedUserTypeViewSet, ManagedUserViewSet, UserStatisticsView
from .lookup_views import (
    ActivePhoneCountryViewSet, ExtensionDirectoryView, ExtensionViewSet, PhoneCountryViewSet, PhoneOperatorViewSet, PhonePrefixViewSet,
    UserPhoneViewSet, UserTypeLookupViewSet,
)
from .import_views import ImportAccountsView, ImportTemplateView
from .activity_views import ActivityExportView, GlobalActivityView
from .policy_views import ManagedPolicyViewSet
from .table_stats import PolicyAcceptanceListView, TableStatisticsView

router = DefaultRouter()
router.register("user-types", ManagedUserTypeViewSet, basename="managed-user-type")
router.register("users", ManagedUserViewSet, basename="managed-user")
router.register("policies", ManagedPolicyViewSet, basename="managed-policy")
router.register("tables/user-types", UserTypeLookupViewSet, basename="table-user-type")
router.register("tables/phone-countries", PhoneCountryViewSet, basename="table-phone-country")
router.register("tables/phone-operators", PhoneOperatorViewSet, basename="table-phone-operator")
router.register("tables/phone-prefixes", PhonePrefixViewSet, basename="table-phone-prefix")
router.register("tables/extensions", ExtensionViewSet, basename="table-extension")
router.register("phone-countries", ActivePhoneCountryViewSet, basename="active-phone-country")
router.register(r"users/(?P<user_id>\d+)/phones", UserPhoneViewSet, basename="user-phone")
urlpatterns = [
    path("extensions/directory/", ExtensionDirectoryView.as_view(), name="extension-directory"),
    path("import/", ImportAccountsView.as_view(), name="import-accounts"),
    path("import/template/", ImportTemplateView.as_view(), name="import-template"),
    path("statistics/", UserStatisticsView.as_view(), name="user-statistics"),
    path("activity/", GlobalActivityView.as_view(), name="global-activity"),
    path("activity/export/", ActivityExportView.as_view(), name="global-activity-export"),
    path("tables/statistics/", TableStatisticsView.as_view(), name="table-statistics"),
    path("tables/policy-acceptances/", PolicyAcceptanceListView.as_view(), name="table-policy-acceptances"),
    *router.urls,
]
