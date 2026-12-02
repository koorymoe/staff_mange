from django.apps import AppConfig


class CommendationsConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.commendations"
    label = "commendations"
    verbose_name = "كتب الشكر والتقدير"

    def ready(self):
        from . import resources, workflow_subject

        resources.register()
        workflow_subject.register()
