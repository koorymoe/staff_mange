from django.apps import AppConfig


class HallsConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.halls"
    label = "halls"
    verbose_name = "حجز القاعات"

    def ready(self):
        from . import resources, workflow_subject

        resources.register()
        workflow_subject.register()
