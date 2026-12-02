from django.urls import path

from .views import (
    CancelView,
    CheckView,
    CommendationsView,
    CommendationView,
    CorrectView,
    FileView,
    MineView,
    PeopleView,
    PersonView,
    ReportView,
    ExportView,
    AudiencePreviewView,
    OptionsView,
    SubmitView,
)

urlpatterns = [
    path("", CommendationsView.as_view(), name="commendations"),
    path("check/", CheckView.as_view(), name="commendations-check"),
    path("options/", OptionsView.as_view(), name="commendations-options"),
    path("audience/", AudiencePreviewView.as_view(), name="commendations-audience"),
    path("mine/", MineView.as_view(), name="commendations-mine"),
    path("people/", PeopleView.as_view(), name="commendations-people"),
    path("people/<int:user_id>/", PersonView.as_view(), name="commendations-person"),
    path("reports/", ReportView.as_view(), name="commendations-report"),
    path("reports/export/", ExportView.as_view(), name="commendations-export"),
    path("<int:pk>/", CommendationView.as_view(), name="commendation"),
    path("<int:pk>/submit/", SubmitView.as_view(), name="commendation-submit"),
    path("<int:pk>/cancel/", CancelView.as_view(), name="commendation-cancel"),
    path("<int:pk>/correct/", CorrectView.as_view(), name="commendation-correct"),
    path("<int:pk>/file/", FileView.as_view(), name="commendation-file"),
]
