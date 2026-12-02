from django.apps import AppConfig


class ProfileConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.profile"
    verbose_name = "الملفات الشخصية"

    def ready(self):
        from . import signals  # noqa: F401
