from django.urls import path
from rest_framework.routers import DefaultRouter

from . import views_manage
from .views import RunViewSet, StartableDefinitionViewSet, TaskViewSet

router = DefaultRouter()
router.register("tasks", TaskViewSet, basename="workflow-task")
router.register("runs", RunViewSet, basename="workflow-run")
router.register("definitions/startable", StartableDefinitionViewSet, basename="workflow-startable-definition")

urlpatterns = [
    path("manage/definitions/", views_manage.DefinitionsView.as_view(), name="workflow-manage-definitions"),
    path("manage/definitions/<int:pk>/", views_manage.DefinitionView.as_view(), name="workflow-manage-definition"),
    path("manage/definitions/<int:pk>/publish/", views_manage.PublishView.as_view(), name="workflow-manage-publish"),
    path("manage/definitions/<int:pk>/new-version/", views_manage.NewVersionView.as_view(), name="workflow-manage-new-version"),
    path("manage/definitions/<int:pk>/steps/", views_manage.StepsView.as_view(), name="workflow-manage-steps"),
    path("manage/definitions/<int:pk>/steps/<int:step_pk>/", views_manage.StepView.as_view(), name="workflow-manage-step"),
    path("manage/definitions/<int:pk>/transitions/", views_manage.TransitionsView.as_view(), name="workflow-manage-transitions"),
    path("manage/definitions/<int:pk>/transitions/<int:transition_pk>/", views_manage.TransitionView.as_view(),
         name="workflow-manage-transition"),
    path("manage/choices/", views_manage.ChoicesView.as_view(), name="workflow-manage-choices"),
    *router.urls,
]
