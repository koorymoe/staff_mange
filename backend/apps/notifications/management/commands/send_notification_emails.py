from django.core.management.base import BaseCommand

from apps.notifications.services import dispatch_due_emails


class Command(BaseCommand):
    help = "يرسل بريد التبليغات المستحقة (المجدولة التي حان وقتها، والمحاولات المتعثرة)."

    def handle(self, *args, **options):
        self.stdout.write(f"sent: {dispatch_due_emails()}")
