from django.apps import AppConfig


class CorrespondenceConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.correspondence"
    label = "correspondence"

    def ready(self):
        from . import workflow_subject

        workflow_subject.register()
