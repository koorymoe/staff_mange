from django.core.management.base import BaseCommand

from apps.leaves import usage


class Command(BaseCommand):
    help = "Alert employees (and chosen managers) who did not use the configured leave amount in the last closed period. Safe to repeat."

    def handle(self, *args, **options):
        self.stdout.write(f"usage alerts: {usage.check()}")
