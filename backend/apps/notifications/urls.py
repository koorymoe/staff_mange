from django.urls import path
from rest_framework.routers import DefaultRouter

from .views import AttachmentView, AudienceOptionsView, AudiencePreviewView, AudienceUsersView, InboxViewSet, SentViewSet

router = DefaultRouter()
router.register("inbox", InboxViewSet, basename="notification-inbox")
router.register("sent", SentViewSet, basename="notification-sent")

urlpatterns = [
    path("audience/", AudienceOptionsView.as_view(), name="notification-audience"),
    path("audience/users/", AudienceUsersView.as_view(), name="notification-audience-users"),
    path("audience/preview/", AudiencePreviewView.as_view(), name="notification-audience-preview"),
    path("attachments/<int:pk>/", AttachmentView.as_view(), name="notification-attachment"),
    *router.urls,
]
