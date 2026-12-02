from django.core.management.base import BaseCommand

from apps.leaves import notify


class Command(BaseCommand):
    help = "Remind approvers of leave requests waiting longer than the configured days (off when unset). Safe to repeat."

    def handle(self, *args, **options):
        self.stdout.write(f"reminders: {notify.remind()}")
