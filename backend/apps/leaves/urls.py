from django.urls import path

from . import views

urlpatterns = [
    path("options/", views.OptionsView.as_view()),
    path("dashboard/", views.DashboardView.as_view()),
    path("dashboard/export/", views.DashboardExportView.as_view()),
    path("balance/", views.BalanceView.as_view()),
    path("preview/", views.PreviewView.as_view()),
    path("requests/", views.RequestsView.as_view()),
    path("requests/<int:pk>/", views.RequestView.as_view()),
    path("requests/<int:pk>/<str:action>/", views.RequestActionView.as_view()),
    path("attachments/<int:pk>/", views.AttachmentView.as_view()),
    path("types/", views.TypesView.as_view()),
    path("types/<int:pk>/", views.TypeView.as_view()),
    path("rules/", views.RulesView.as_view()),
    path("rules/<int:pk>/", views.RuleView.as_view()),
    path("rules/<int:pk>/<str:action>/", views.RuleActionView.as_view()),
    path("calendar/", views.HolidaysView.as_view()),
    path("calendar/holidays/<int:pk>/", views.HolidayView.as_view()),
    path("settings/", views.SettingsView.as_view()),
    path("employees/", views.EmployeesView.as_view()),
    path("employees/<int:user_id>/profile/", views.EmployeeProfileView.as_view()),
    path("balances/<str:action>/", views.BalanceActionView.as_view()),
    path("ledger/", views.LedgerView.as_view()),
    path("reports/", views.ReportView.as_view()),
    path("usage/policies/", views.UsagePoliciesView.as_view()),
    path("usage/policies/<int:pk>/", views.UsagePolicyView.as_view()),
    path("usage/people/", views.UsagePeopleView.as_view()),
    path("usage/alerts/", views.UsageAlertsView.as_view()),
    path("usage/alerts/<int:pk>/decide/", views.UsageDecideView.as_view()),
]
