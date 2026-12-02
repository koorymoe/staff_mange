from django.core.management import call_command
from django.db import IntegrityError, transaction
from django.test import TestCase

from apps.accounts.models import User
from apps.profile.models import Profile
from apps.accounts.services.account import create_account


class ProfileTests(TestCase):
    def test_profile_is_one_to_one_with_user(self):
        user = create_account(username="one.profile", first_name="زينب")

        self.assertEqual(user.profile.user, user)
        with self.assertRaises(IntegrityError), transaction.atomic():
            Profile.objects.create(user=user)

    def test_every_creation_path_creates_a_profile(self):
        users = [
            create_account(username="via.service"),
            User.objects.create_user(username="via.manager"),
            User.objects.create_superuser(username="via.superuser", email="root@asbat.edu", password="Asbat-Root-2026"),
            User.objects.create(username="via.create"),
        ]
        for user in users:
            with self.subTest(username=user.username):
                self.assertTrue(Profile.objects.filter(user=user).exists())

    def test_createsuperuser_command_creates_profile(self):
        call_command(
            "createsuperuser", username="cli.admin", email="cli@asbat.edu", interactive=False, verbosity=0
        )
        self.assertTrue(Profile.objects.filter(user__username="cli.admin").exists())

    def test_saving_existing_user_does_not_duplicate_profile(self):
        user = create_account(username="saved", first_name="أحمد")
        user.email = "saved@asbat.edu"
        user.save()

        self.assertEqual(Profile.objects.filter(user=user).count(), 1)
        self.assertEqual(User.objects.get(pk=user.pk).profile.first_name, "أحمد")

    def test_create_account_fills_the_profile(self):
        user = create_account(username="filled", first_name="أحمد", last_name="الكاظمي", display_name="أ. أحمد")
        profile = Profile.objects.get(user=user)

        self.assertEqual((profile.first_name, profile.last_name, profile.display_name), ("أحمد", "الكاظمي", "أ. أحمد"))

    def test_full_name_joins_present_parts(self):
        user = create_account(username="names", first_name="محمد", middle_name="علي", last_name="الحسيني")
        self.assertEqual(user.profile.full_name, "محمد علي الحسيني")

        user.profile.middle_name = ""
        self.assertEqual(user.profile.full_name, "محمد الحسيني")

    def test_name_prefers_display_name_then_full_name_then_username(self):
        profile = create_account(username="fallback").profile
        self.assertEqual(profile.name, "fallback")

        profile.first_name = "نور"
        self.assertEqual(profile.name, "نور")

        profile.display_name = "د. نور"
        self.assertEqual(profile.name, "د. نور")
        self.assertEqual(str(profile), "د. نور")
