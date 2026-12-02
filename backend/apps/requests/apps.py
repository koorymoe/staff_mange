from django.apps import AppConfig


class RequestsConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.requests"
    label = "requests"
    verbose_name = "الطلبات الإدارية"

    def ready(self):
        from . import resources, workflow_subject

        resources.register()
        workflow_subject.register()
