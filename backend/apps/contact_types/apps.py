from django.apps import AppConfig


class ContactTypesConfig(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "apps.contact_types"
    label = "contact_types"

    def ready(self):
        from . import resources

        resources.register()
