import sys
from getpass import getpass

from django.core.exceptions import ValidationError
from django.core.management.base import BaseCommand, CommandError

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account


class Command(BaseCommand):
    help = "Create an account (with profile). The password is prompted for, or read from stdin."

    def add_arguments(self, parser):
        parser.add_argument("--username", required=True)
        parser.add_argument("--email", default="")
        parser.add_argument(
            "--user-type",
            action="append",
            default=[],
            help="UserType code, e.g. student, employee. Repeat it for several types.",
        )
        parser.add_argument("--display-name", default="")
        parser.add_argument("--student-number", default="")
        parser.add_argument("--employee-number", default="")
        parser.add_argument("--password-stdin", action="store_true", help="Read the password from stdin.")

    def handle(self, *args, **options):
        user_types = []
        for code in options["user_type"]:
            user_type = UserType.objects.filter(code=code).first()
            if user_type is None:
                codes = ", ".join(UserType.objects.values_list("code", flat=True))
                raise CommandError(f"Unknown user type: {code}. Available: {codes}")
            user_types.append(user_type)

        password = self.read_password(options["password_stdin"])

        try:
            user = create_account(
                username=options["username"],
                email=options["email"],
                password=password,
                user_types=user_types,
                display_name=options["display_name"],
                student_number=options["student_number"],
                employee_number=options["employee_number"],
            )
        except ValidationError as error:
            raise CommandError("; ".join(error.messages)) from error

        self.stdout.write(self.style.SUCCESS(f"Account created: {user.username} <{user.email}>"))

    def read_password(self, from_stdin):
        if from_stdin:
            password = sys.stdin.readline().rstrip("\r\n")
        else:
            password = getpass("Password: ")
            if password != getpass("Password (again): "):
                raise CommandError("Passwords do not match.")
        if not password:
            raise CommandError("Password cannot be empty.")
        return password
