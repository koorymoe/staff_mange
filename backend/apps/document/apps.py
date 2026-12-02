from django.apps import AppConfig


class DocumentConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.document"
    label = "document"

    def ready(self):
        from . import resources, workflow_subject

        resources.register()
        workflow_subject.register()
