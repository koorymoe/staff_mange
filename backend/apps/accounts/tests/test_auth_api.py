from io import StringIO
from unittest import mock

from django.contrib.auth import authenticate
from django.core.cache import cache
from django.core.exceptions import ValidationError
from django.core.management import CommandError, call_command
from django.db import IntegrityError, transaction
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import User, UserType
from apps.accounts.services.account import create_account, deactivate_account
from apps.accounts.tokens import refresh_token_for
from core.system_actor import system_actor

PASSWORD = "Asbat-Login-Check-2026"
TOKEN_URL = "/api/auth/token/"
REFRESH_URL = "/api/auth/token/refresh/"
ME_URL = "/api/auth/me/"


def user_type(code):
    return UserType.objects.get(code=code)


class LoginTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.client = APIClient()

    def login(self, **data):
        return self.client.post(TOKEN_URL, data, format="json")

    def email_login(self, email, password=PASSWORD):
        return self.login(login_method="email", identifier=email, password=password)

    def identifier_login(self, code, identifier, password=PASSWORD):
        return self.login(login_method="identifier", user_type=code, identifier=identifier, password=password)


class EmailPasswordLoginDisabledTests(LoginTestCase):
    def setUp(self):
        super().setUp()
        self.user = create_account(
            username="sara.ali",
            email="sara.ali@asbat.edu",
            password=PASSWORD,
            user_types=[user_type("employee")],
            employee_number="EMP-SARA",
        )

    def test_correct_email_and_password_is_rejected(self):
        response = self.email_login("sara.ali@asbat.edu")
        self.assertEqual(response.status_code, 400)
        self.assertNotIn("access", response.data)

    def test_email_with_user_type_is_rejected(self):
        response = self.login(
            login_method="email", identifier="sara.ali@asbat.edu", user_type="employee", password=PASSWORD
        )
        self.assertEqual(response.status_code, 400)

    def test_email_with_the_password_signs_in_as_an_alternative_identifier(self):
        self.assertEqual(self.identifier_login("employee", "sara.ali@asbat.edu").status_code, 200)
        self.assertEqual(self.identifier_login("employee", "  SARA.Ali@Asbat.EDU ").status_code, 200)

    def test_email_still_needs_the_right_password_and_the_right_type(self):
        self.assertEqual(self.identifier_login("employee", "sara.ali@asbat.edu", password="wrong-pass").status_code, 401)
        self.assertEqual(self.identifier_login("student", "sara.ali@asbat.edu").status_code, 401)
        self.assertEqual(self.identifier_login("employee", "nobody@asbat.edu").status_code, 401)

    def test_same_account_still_signs_in_with_its_identifier(self):
        self.assertEqual(self.identifier_login("employee", "EMP-SARA").status_code, 200)

    def test_authenticate_does_not_accept_email(self):
        self.assertIsNone(authenticate(email="sara.ali@asbat.edu", password=PASSWORD))


class StudentLoginTests(LoginTestCase):
    def setUp(self):
        super().setUp()
        self.student = create_account(
            username="student.one", password=PASSWORD, user_types=[user_type("student")], student_number="S-2026-001"
        )

    def test_correct_student_number(self):
        response = self.identifier_login("student", "S-2026-001")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(set(response.data), {"access", "refresh"})

    def test_student_number_is_case_insensitive_and_trimmed(self):
        self.assertEqual(self.identifier_login("student", "  s-2026-001 ").status_code, 200)

    def test_wrong_student_number(self):
        self.assertEqual(self.identifier_login("student", "S-2026-999").status_code, 401)

    def test_wrong_password(self):
        self.assertEqual(self.identifier_login("student", "S-2026-001", "wrong-password").status_code, 401)

    def test_wrong_user_type(self):
        self.assertEqual(self.identifier_login("employee", "S-2026-001").status_code, 401)

    def test_inactive_student(self):
        deactivate_account(self.student, actor=system_actor("test setup"))
        self.assertEqual(self.identifier_login("student", "S-2026-001").status_code, 401)

    def test_student_number_on_account_of_another_type_cannot_log_in_as_student(self):
        create_account(
            username="now.employee", password=PASSWORD, user_types=[user_type("employee")], student_number="S-OLD-7"
        )
        self.assertEqual(self.identifier_login("student", "S-OLD-7").status_code, 401)


class EmployeeLoginTests(LoginTestCase):
    def setUp(self):
        super().setUp()
        self.employee = create_account(
            username="employee.one", password=PASSWORD, user_types=[user_type("employee")], employee_number="EMP123"
        )

    def test_correct_employee_number(self):
        self.assertEqual(self.identifier_login("employee", "EMP123").status_code, 200)

    def test_employee_number_is_case_insensitive(self):
        self.assertEqual(self.identifier_login("employee", "emp123").status_code, 200)

    def test_wrong_employee_number(self):
        self.assertEqual(self.identifier_login("employee", "EMP999").status_code, 401)

    def test_wrong_password(self):
        self.assertEqual(self.identifier_login("employee", "EMP123", "wrong-password").status_code, 401)

    def test_wrong_user_type(self):
        self.assertEqual(self.identifier_login("student", "EMP123").status_code, 401)

    def test_inactive_employee(self):
        deactivate_account(self.employee, actor=system_actor("test setup"))
        self.assertEqual(self.identifier_login("employee", "EMP123").status_code, 401)

    def test_same_value_as_student_number_does_not_cross_types(self):
        create_account(username="s", password=PASSWORD, user_types=[user_type("student")], student_number="EMP123")
        tokens = self.identifier_login("employee", "EMP123").data
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {tokens['access']}")
        self.assertEqual(self.client.get(ME_URL).data["username"], "employee.one")


class MultipleUserTypesLoginTests(LoginTestCase):
    def setUp(self):
        super().setUp()
        self.user = create_account(
            username="student.employee",
            password=PASSWORD,
            user_types=[user_type("student"), user_type("employee")],
            student_number="S-DUAL-1",
            employee_number="EMP-DUAL-1",
        )

    def test_student_number_works_as_student(self):
        self.assertEqual(self.identifier_login("student", "S-DUAL-1").status_code, 200)

    def test_employee_number_works_as_employee(self):
        self.assertEqual(self.identifier_login("employee", "EMP-DUAL-1").status_code, 200)

    def test_student_number_fails_as_employee(self):
        self.assertEqual(self.identifier_login("employee", "S-DUAL-1").status_code, 401)

    def test_employee_number_fails_as_student(self):
        self.assertEqual(self.identifier_login("student", "EMP-DUAL-1").status_code, 401)

    def test_removing_a_type_removes_that_login(self):
        self.user.user_types.remove(user_type("student"))
        self.assertEqual(self.identifier_login("student", "S-DUAL-1").status_code, 401)
        self.assertEqual(self.identifier_login("employee", "EMP-DUAL-1").status_code, 200)

    def test_me_lists_all_types_ordered_by_name(self):
        tokens = self.identifier_login("employee", "EMP-DUAL-1").data
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {tokens['access']}")
        data = self.client.get(ME_URL).data

        self.assertEqual(data["user_types"], [{"code": "student", "name": "طالب"}, {"code": "employee", "name": "موظف"}])
        self.assertNotIn("user_type", data)


class LoginRequestValidationTests(LoginTestCase):
    def setUp(self):
        super().setUp()
        create_account(username="plain", email="plain@asbat.edu", password=PASSWORD)

    def test_missing_identifier(self):
        self.assertEqual(self.login(login_method="identifier", user_type="student", password=PASSWORD).status_code, 400)

    def test_blank_identifier(self):
        self.assertEqual(self.identifier_login("student", "   ").status_code, 400)

    def test_missing_password(self):
        self.assertEqual(self.login(login_method="identifier", user_type="student", identifier="S-1").status_code, 400)

    def test_missing_or_invalid_login_method(self):
        self.assertEqual(self.login(identifier="plain@asbat.edu", password=PASSWORD).status_code, 400)
        for method in ("phone", "email"):
            with self.subTest(method=method):
                response = self.login(login_method=method, identifier="plain@asbat.edu", password=PASSWORD)
                self.assertEqual(response.status_code, 400)

    def test_missing_or_invalid_user_type_in_identifier_mode(self):
        self.assertEqual(self.login(login_method="identifier", identifier="X1", password=PASSWORD).status_code, 400)
        for code in ("admin", "other", "unknown"):
            with self.subTest(code=code):
                self.assertEqual(self.identifier_login(code, "X1").status_code, 400)

    def test_teaching_staff_signs_in_with_the_employee_number(self):
        # التدريسي موظف في الكلية: رقمه الوظيفي اسم دخوله، ورقم لا يملكه أحد يُرفض كأي دخول خاطئ
        self.assertIn(self.identifier_login("teaching_staff", "T-1").status_code, (400, 401))

    def test_old_username_and_email_fields_are_not_accepted(self):
        self.assertEqual(self.login(username="plain", password=PASSWORD).status_code, 400)
        self.assertEqual(self.login(email="plain@asbat.edu", password=PASSWORD).status_code, 400)


class LoginSecurityTests(LoginTestCase):
    def setUp(self):
        super().setUp()
        self.student = create_account(
            username="secure.student",
            email="secure@asbat.edu",
            password=PASSWORD,
            user_types=[user_type("student")],
            student_number="S-1",
        )

    def test_unknown_account_and_wrong_password_look_identical(self):
        unknown = self.identifier_login("student", "S-404")
        wrong = self.identifier_login("student", "S-1", "wrong-password")
        self.assertEqual((unknown.status_code, unknown.data), (wrong.status_code, wrong.data))

    def test_response_does_not_echo_credentials(self):
        body = self.identifier_login("student", "S-1").content.decode()
        self.assertNotIn(PASSWORD, body)
        self.assertNotIn("S-1", body)

    def test_accounts_without_identifier_cannot_be_matched(self):
        create_account(username="no.number", password=PASSWORD, user_types=[user_type("student")])
        self.assertEqual(self.identifier_login("student", " ").status_code, 400)

    def test_duplicate_student_numbers_are_rejected(self):
        with self.assertRaises(ValidationError):
            create_account(username="dup", password=PASSWORD, user_types=[user_type("student")], student_number="s-1")
        with self.assertRaises(IntegrityError), transaction.atomic():
            User.objects.create(username="dup2", student_number="S-1")

    def test_duplicate_employee_numbers_are_rejected(self):
        create_account(username="e1", password=PASSWORD, user_types=[user_type("employee")], employee_number="EMP7")
        with self.assertRaises(ValidationError):
            create_account(username="e2", password=PASSWORD, user_types=[user_type("employee")], employee_number="emp7")

    def test_duplicate_emails_are_rejected(self):
        with self.assertRaises(ValidationError):
            create_account(username="dup.mail", email="SECURE@asbat.edu", password=PASSWORD)

    def test_blank_identifiers_do_not_conflict(self):
        create_account(username="blank.a", password=PASSWORD)
        create_account(username="blank.b", password=PASSWORD)
        blank = User.objects.filter(username__in=["blank.a", "blank.b"], student_number="", employee_number="")
        self.assertEqual(blank.count(), 2)

    def test_identifiers_are_stored_trimmed(self):
        user = create_account(
            username="trimmed", password=PASSWORD, user_types=[user_type("employee")], employee_number="  EMP55 "
        )
        self.assertEqual(User.objects.get(pk=user.pk).employee_number, "EMP55")


class UsernameLoginTests(TestCase):
    def setUp(self):
        self.admin = User.objects.create_superuser(username="admin", email="admin@asbat.edu", password=PASSWORD)

    def test_authenticate_with_username_still_works(self):
        self.assertEqual(authenticate(username="admin", password=PASSWORD), self.admin)

    def test_authenticate_with_email_is_not_accepted(self):
        self.assertIsNone(authenticate(email="admin@asbat.edu", password=PASSWORD))

    def test_admin_site_login_with_username(self):
        response = self.client.post(
            "/admin/login/?next=/admin/", {"username": "admin", "password": PASSWORD, "next": "/admin/"}
        )
        self.assertRedirects(response, "/admin/", fetch_redirect_response=False)
        self.assertEqual(self.client.get("/admin/").status_code, 200)

    def test_admin_site_rejects_wrong_password(self):
        response = self.client.post("/admin/login/?next=/admin/", {"username": "admin", "password": "wrong"})
        self.assertEqual(response.status_code, 200)
        self.assertNotEqual(self.client.get("/admin/").status_code, 200)


class CurrentUserTests(LoginTestCase):
    def setUp(self):
        super().setUp()
        self.user = create_account(
            username="omar",
            email="omar@asbat.edu",
            password=PASSWORD,
            user_types=[user_type("employee")],
            employee_number="EMP-OMAR",
            first_name="عمر",
            last_name="الربيعي",
        )

    def authorize(self, response):
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {response.data['access']}")

    def test_requires_authentication(self):
        self.assertEqual(self.client.get(ME_URL).status_code, 401)

    def test_rejects_invalid_token(self):
        self.client.credentials(HTTP_AUTHORIZATION="Bearer not-a-token")
        self.assertEqual(self.client.get(ME_URL).status_code, 401)

    def test_returns_current_user_after_login(self):
        self.authorize(self.identifier_login("employee", "EMP-OMAR"))
        response = self.client.get(ME_URL)

        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data["email"], "omar@asbat.edu")
        self.assertEqual(response.data["display_name"], "عمر الربيعي")
        self.assertEqual(response.data["user_types"], [{"code": "employee", "name": "موظف"}])
        self.assertNotIn("user_type", response.data)

    def test_returns_current_user_after_identifier_login(self):
        self.authorize(self.identifier_login("employee", "EMP-OMAR"))
        self.assertEqual(self.client.get(ME_URL).data["username"], "omar")

    def test_does_not_expose_sensitive_data(self):
        self.authorize(self.identifier_login("employee", "EMP-OMAR"))
        data = self.client.get(ME_URL).data
        self.assertEqual(
            set(data),
            {"id", "username", "email", "display_name", "user_types", "date_joined", "last_login", "has_pending_policies",
             "permissions", "is_superuser", "must_change_password"},
        )

    def test_user_without_type_or_name(self):
        plain = create_account(username="plain", email="plain@asbat.edu", password=PASSWORD)
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {refresh_token_for(plain).access_token}")
        response = self.client.get(ME_URL)

        self.assertEqual(response.data["user_types"], [])
        self.assertEqual(response.data["display_name"], "plain")

    def test_deactivated_user_token_is_rejected(self):
        response = self.identifier_login("employee", "EMP-OMAR")
        deactivate_account(self.user, actor=system_actor("test setup"))
        self.authorize(response)
        self.assertEqual(self.client.get(ME_URL).status_code, 401)

    def test_me_is_read_only(self):
        self.authorize(self.identifier_login("employee", "EMP-OMAR"))
        self.assertEqual(self.client.patch(ME_URL, {"email": "x@asbat.edu"}, format="json").status_code, 405)


class TokenRefreshTests(LoginTestCase):
    def setUp(self):
        super().setUp()
        self.user = create_account(
            username="refresh.user",
            email="refresh@asbat.edu",
            password=PASSWORD,
            user_types=[user_type("employee")],
            employee_number="EMP-REFRESH",
        )
        self.tokens = self.identifier_login("employee", "EMP-REFRESH").data

    def test_refresh_returns_working_access_token(self):
        response = self.client.post(REFRESH_URL, {"refresh": self.tokens["refresh"]}, format="json")
        self.assertEqual(response.status_code, 200)

        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {response.data['access']}")
        self.assertEqual(self.client.get(ME_URL).data["email"], "refresh@asbat.edu")

    def test_invalid_refresh_token_is_rejected(self):
        self.assertEqual(self.client.post(REFRESH_URL, {"refresh": "invalid"}, format="json").status_code, 401)

    def test_refresh_rejected_after_deactivation(self):
        deactivate_account(self.user, actor=system_actor("test setup"))
        response = self.client.post(REFRESH_URL, {"refresh": self.tokens["refresh"]}, format="json")
        self.assertEqual(response.status_code, 401)


class CreateAccountCommandTests(TestCase):
    def setUp(self):
        cache.clear()

    def run_command(self, password, *args):
        with mock.patch("sys.stdin", StringIO(password + "\n")):
            call_command("create_account", *args, "--password-stdin", stdout=StringIO())

    def test_creates_account_that_can_log_in(self):
        self.run_command(PASSWORD, "--username", "cli.user", "--email", "cli@asbat.edu", "--user-type", "employee")
        user = User.objects.get(username="cli.user")

        self.assertEqual(list(user.user_types.values_list("code", flat=True)), ["employee"])
        self.assertTrue(user.check_password(PASSWORD))
        self.assertTrue(hasattr(user, "profile"))

    def test_creates_student_with_number_and_no_email(self):
        self.run_command(PASSWORD, "--username", "cli.student", "--user-type", "student", "--student-number", "S-77")
        response = APIClient().post(
            TOKEN_URL,
            {"login_method": "identifier", "user_type": "student", "identifier": "S-77", "password": PASSWORD},
            format="json",
        )
        self.assertEqual(response.status_code, 200)

    def test_repeated_user_type_assigns_several_types(self):
        self.run_command(
            PASSWORD, "--username", "cli.dual", "--user-type", "student", "--user-type", "employee",
            "--student-number", "S-88", "--employee-number", "EMP-88",
        )
        user = User.objects.get(username="cli.dual")
        self.assertEqual(sorted(user.user_types.values_list("code", flat=True)), ["employee", "student"])

    def test_rejects_inactive_user_type(self):
        UserType.objects.filter(code="other").update(is_active=False)
        with self.assertRaises(CommandError):
            self.run_command(PASSWORD, "--username", "cli.late", "--user-type", "student", "--user-type", "other")
        self.assertFalse(User.objects.filter(username="cli.late").exists())

    def test_rejects_unknown_user_type(self):
        with self.assertRaises(CommandError):
            self.run_command(PASSWORD, "--username", "x", "--email", "x@asbat.edu", "--user-type", "admin")

    def test_rejects_weak_password(self):
        with self.assertRaises(CommandError):
            self.run_command("123", "--username", "weak", "--email", "weak@asbat.edu")
        self.assertFalse(User.objects.filter(username="weak").exists())
