from django.core.management.base import BaseCommand

from apps.assignments.services import run_recurrences


class Command(BaseCommand):
    help = "ينشئ تكليفات الدورات المستحقة من المهام المتكررة (نسخة مستقلة لكل دورة). آمن للتكرار."

    def handle(self, *args, **options):
        self.stdout.write(f"created: {run_recurrences()}")
