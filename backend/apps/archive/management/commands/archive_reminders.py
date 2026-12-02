from django.core.management.base import BaseCommand

from apps.archive.services import deadlines


class Command(BaseCommand):
    help = "تذكير إحالات الأرشيف قبل موعدها ويومه وعند التأخير، والتصعيد التلقائي إن كان مفعّلاً. آمن للتكرار."

    def handle(self, *args, **options):
        sent = deadlines.remind()
        self.stdout.write(f"archive reminders: {sent}")
