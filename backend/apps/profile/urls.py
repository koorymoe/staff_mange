from django.urls import path

from .views import ContactsView, ContactView, ProfileView

urlpatterns = [
    path("me/", ProfileView.as_view(), name="profile-me"),
    path("me/emergency-contacts/", ContactsView.as_view(), name="profile-my-contacts"),
    path("me/emergency-contacts/<int:contact_id>/", ContactView.as_view(), name="profile-my-contact"),
    path("staff/<int:user_id>/", ProfileView.as_view(), name="profile-staff"),
    path("staff/<int:user_id>/emergency-contacts/", ContactsView.as_view(), name="profile-contacts"),
    path("staff/<int:user_id>/emergency-contacts/<int:contact_id>/", ContactView.as_view(), name="profile-contact"),
]
