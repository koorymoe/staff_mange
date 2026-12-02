from django.apps import AppConfig


class ProcurementConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.procurement"
    verbose_name = "المشتريات"

    def ready(self):
        from . import notify  # noqa: F401  (يربط إشارات المشتريات بإشعارات الجامعة)
