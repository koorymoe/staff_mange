from django.contrib import admin
from django.contrib.auth import authenticate
from django.core.cache import cache
from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.test import RequestFactory, TestCase
from rest_framework.test import APIClient

from apps.accounts.models import AccountDeletionError, User, UserType
from apps.profile.models import Profile
from apps.accounts.services.account import create_account, deactivate_account
from core.system_actor import system_actor

PASSWORD = "Asbat-Strong-Pass-2026"


class AccountCreationTests(TestCase):
    def test_create_account_creates_user_and_profile(self):
        user = create_account(username="ali.hassan", password=PASSWORD, email="Ali@Asbat.EDU", first_name="علي")

        self.assertTrue(User.objects.filter(pk=user.pk).exists())
        self.assertEqual(user.profile.first_name, "علي")
        self.assertEqual(user.email, "Ali@asbat.edu")
        self.assertTrue(user.is_active)
        self.assertFalse(user.is_staff)
        self.assertIsNotNone(user.created_at)
        self.assertIsNotNone(user.updated_at)

    def test_password_is_hashed(self):
        user = create_account(username="hashed", password=PASSWORD)

        self.assertNotEqual(user.password, PASSWORD)
        self.assertTrue(user.password.startswith("pbkdf2_sha256$"))
        self.assertTrue(user.check_password(PASSWORD))
        self.assertFalse(user.check_password("wrong"))

    def test_manager_create_user_hashes_password(self):
        user = User.objects.create_user(username="manager", password=PASSWORD)
        self.assertTrue(user.check_password(PASSWORD))
        self.assertNotEqual(user.password, PASSWORD)

    def test_create_superuser_sets_flags(self):
        user = User.objects.create_superuser(username="root", email="root@asbat.edu", password=PASSWORD)
        self.assertTrue(user.is_staff)
        self.assertTrue(user.is_superuser)

    def test_account_without_password_cannot_log_in(self):
        user = create_account(username="no.password")
        self.assertFalse(user.has_usable_password())

    def test_weak_password_is_rejected(self):
        with self.assertRaises(ValidationError):
            create_account(username="weak", password="123")
        self.assertFalse(User.objects.filter(username="weak").exists())

    def test_username_is_unique_case_insensitive(self):
        create_account(username="Sara", password=PASSWORD)
        with self.assertRaises(ValidationError):
            create_account(username="sara", password=PASSWORD)
        with self.assertRaises(IntegrityError), transaction.atomic():
            User.objects.create(username="SARA")

    def test_email_is_unique_when_present(self):
        create_account(username="first", password=PASSWORD, email="same@asbat.edu")
        with self.assertRaises(ValidationError):
            create_account(username="second", password=PASSWORD, email="SAME@asbat.edu")

    def test_blank_emails_do_not_conflict(self):
        create_account(username="blank.one", password=PASSWORD)
        create_account(username="blank.two", password=PASSWORD)
        self.assertEqual(User.objects.filter(email="").count(), 2)

    def test_user_has_no_personal_name_fields(self):
        field_names = {field.name for field in User._meta.get_fields()}
        self.assertNotIn("first_name", field_names)
        self.assertNotIn("last_name", field_names)


class AuthenticationTests(TestCase):
    def setUp(self):
        cache.clear()
        self.user = create_account(
            username="student",
            email="student@asbat.edu",
            password=PASSWORD,
            user_types=[UserType.objects.get(code="student")],
            student_number="S-100",
        )
        self.client = APIClient()

    def test_authenticate_with_valid_credentials(self):
        self.assertEqual(authenticate(username="student", password=PASSWORD), self.user)

    def test_authenticate_rejects_wrong_password(self):
        self.assertIsNone(authenticate(username="student", password="wrong-password"))

    def test_authenticate_rejects_inactive_account(self):
        deactivate_account(self.user, actor=system_actor("test setup"))
        self.assertIsNone(authenticate(username="student", password=PASSWORD))

    def test_jwt_token_issued_for_valid_credentials(self):
        response = self.client.post("/api/auth/token/", {"login_method": "identifier", "user_type": "student", "identifier": "S-100", "password": PASSWORD})
        self.assertEqual(response.status_code, 200)
        self.assertIn("access", response.data)
        self.assertIn("refresh", response.data)

    def test_jwt_token_refused_for_wrong_password(self):
        response = self.client.post("/api/auth/token/", {"login_method": "identifier", "user_type": "student", "identifier": "S-100", "password": "wrong"})
        self.assertEqual(response.status_code, 401)

    def test_jwt_token_refused_for_inactive_account(self):
        deactivate_account(self.user, actor=system_actor("test setup"))
        response = self.client.post("/api/auth/token/", {"login_method": "identifier", "user_type": "student", "identifier": "S-100", "password": PASSWORD})
        self.assertEqual(response.status_code, 401)

    def test_login_updates_last_login(self):
        self.client.post("/api/auth/token/", {"login_method": "identifier", "user_type": "student", "identifier": "S-100", "password": PASSWORD})
        self.user.refresh_from_db()
        self.assertIsNotNone(self.user.last_login)


class AccountDeletionTests(TestCase):
    def setUp(self):
        self.user = create_account(username="keeper", password=PASSWORD)

    def test_instance_delete_is_blocked(self):
        with self.assertRaises(AccountDeletionError):
            self.user.delete()
        self.assertTrue(User.objects.filter(pk=self.user.pk).exists())

    def test_queryset_delete_is_blocked(self):
        with self.assertRaises(AccountDeletionError):
            User.objects.filter(pk=self.user.pk).delete()
        with self.assertRaises(AccountDeletionError):
            User.objects.all().delete()
        self.assertTrue(User.objects.filter(pk=self.user.pk).exists())

    def test_profile_is_kept_with_account(self):
        with self.assertRaises(AccountDeletionError):
            self.user.delete()
        self.assertTrue(Profile.objects.filter(user=self.user).exists())

    def test_admin_has_no_delete(self):
        superuser = User.objects.create_superuser(username="admin", email="admin@asbat.edu", password=PASSWORD)
        request = RequestFactory().get("/admin/accounts/user/")
        request.user = superuser
        model_admin = admin.site._registry[User]

        self.assertFalse(model_admin.has_delete_permission(request))
        self.assertFalse(model_admin.has_delete_permission(request, self.user))
        actions = model_admin.get_actions(request)
        self.assertNotIn("delete_selected", actions)
        self.assertIn("deactivate_selected", actions)

    def test_admin_delete_page_is_forbidden(self):
        superuser = User.objects.create_superuser(username="admin", email="admin@asbat.edu", password=PASSWORD)
        self.client.force_login(superuser)
        response = self.client.post(f"/admin/accounts/user/{self.user.pk}/delete/", {"post": "yes"})
        self.assertEqual(response.status_code, 403)
        self.assertTrue(User.objects.filter(pk=self.user.pk).exists())


class AccountDeactivationTests(TestCase):
    def test_deactivate_account_keeps_record(self):
        user = create_account(username="leaver", password=PASSWORD)
        deactivate_account(user, actor=system_actor("test setup"))

        user.refresh_from_db()
        self.assertFalse(user.is_active)
        self.assertTrue(User.objects.filter(pk=user.pk).exists())

    def test_deactivate_is_idempotent(self):
        user = create_account(username="twice", password=PASSWORD)
        deactivate_account(user, actor=system_actor("test setup"))
        updated_at = User.objects.get(pk=user.pk).updated_at

        deactivate_account(user, actor=system_actor("test setup"))
        self.assertEqual(User.objects.get(pk=user.pk).updated_at, updated_at)

    def test_admin_deactivate_action(self):
        superuser = User.objects.create_superuser(username="admin", email="admin@asbat.edu", password=PASSWORD)
        target = create_account(username="target", password=PASSWORD)
        self.client.force_login(superuser)

        self.client.post(
            "/admin/accounts/user/",
            {"action": "deactivate_selected", "_selected_action": [target.pk]},
        )
        target.refresh_from_db()
        self.assertFalse(target.is_active)
