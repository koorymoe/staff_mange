from django.apps import AppConfig


class InventoryConfig(AppConfig):
    default_auto_field = 'django.db.models.BigAutoField'
    name = 'apps.inventory'
    verbose_name = "المخزن"

    def ready(self):
        from apps.authorization.targets import register_resource

        from .models import Warehouse

        register_resource(Warehouse, unit="organisation_unit")

        from . import workflow_subject

        workflow_subject.register()
