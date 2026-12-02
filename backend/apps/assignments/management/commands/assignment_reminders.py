from django.core.management.base import BaseCommand

from apps.assignments.notify import remind


class Command(BaseCommand):
    help = "تذكير التكليفات اليومي: قبل الموعد بيوم، ويوم التأخر، ثم التصعيد إلى رئيس الوحدة. آمن للتكرار."

    def handle(self, *args, **options):
        self.stdout.write(f"sent: {remind()}")
