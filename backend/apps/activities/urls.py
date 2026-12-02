from django.urls import path

from .views import (
    ActivitiesView,
    ActivityView,
    AttachmentFileView,
    AttachmentsView,
    CancelView,
    CheckView,
    ExportView,
    OptionsView,
    PersonView,
    ReportView,
    TypesView,
)

urlpatterns = [
    path("", ActivitiesView.as_view(), name="activities"),
    path("check/", CheckView.as_view(), name="activities-check"),
    path("options/", OptionsView.as_view(), name="activities-options"),
    path("types/", TypesView.as_view(), name="activities-types"),
    path("types/<int:pk>/", TypesView.as_view(), name="activities-type"),
    path("reports/", ReportView.as_view(), name="activities-reports"),
    path("reports/export/", ExportView.as_view(), name="activities-export"),
    path("people/<int:user_id>/", PersonView.as_view(), name="activities-person"),
    path("<int:pk>/", ActivityView.as_view(), name="activity"),
    path("<int:pk>/cancel/", CancelView.as_view(), name="activity-cancel"),
    path("<int:pk>/attachments/", AttachmentsView.as_view(), name="activity-attachments"),
    path("<int:pk>/attachments/<int:attachment_id>/file/", AttachmentFileView.as_view(), name="activity-attachment-file"),
]
