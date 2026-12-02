from django.apps import AppConfig


class LeavesConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.leaves"
    label = "leaves"
    verbose_name = "الإجازات"

    def ready(self):
        from . import resources, workflow_subject

        resources.register()
        workflow_subject.register()
