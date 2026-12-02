from django.urls import path

from . import views

urlpatterns = [
    path("", views.TicketsView.as_view(), name="support-tickets"),
    path("options/", views.OptionsView.as_view(), name="support-options"),
    path("<int:pk>/", views.TicketView.as_view(), name="support-ticket"),
    path("<int:pk>/replies/", views.RepliesView.as_view(), name="support-replies"),
    path("<int:pk>/images/<int:image_pk>/", views.ImageView.as_view(), name="support-image"),
]
