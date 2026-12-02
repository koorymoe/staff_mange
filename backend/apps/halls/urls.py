from django.urls import path

from . import views

urlpatterns = [
    path("", views.HallsView.as_view(), name="halls"),
    path("<int:pk>/", views.HallView.as_view(), name="hall"),
    path("<int:pk>/status/", views.HallStatusView.as_view(), name="hall-status"),
    path("<int:pk>/photos/", views.HallPhotosView.as_view(), name="hall-photos"),
    path("<int:pk>/photos/<int:photo_pk>/", views.HallPhotoView.as_view(), name="hall-photo"),
    path("workflows/", views.WorkflowsView.as_view(), name="halls-workflows"),
    path("units/", views.UnitsView.as_view(), name="halls-units"),
    path("positions/", views.PositionsView.as_view(), name="halls-positions"),
    path("calendar/", views.CalendarView.as_view(), name="halls-calendar"),
    path("reports/", views.ReportsView.as_view(), name="halls-reports"),
    path("reports/export/", views.ReportsExportView.as_view(), name="halls-reports-export"),
    path("bookings/", views.BookingsView.as_view(), name="hall-bookings"),
    path("bookings/<int:pk>/", views.BookingView.as_view(), name="hall-booking"),
    path("bookings/<int:pk>/cancel/", views.CancelView.as_view(), name="hall-booking-cancel"),
]
