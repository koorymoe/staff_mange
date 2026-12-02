from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account

from .. import codes
from .base import ArchiveFixture


class RecipientsAccessTests(ArchiveFixture, TestCase):
    """The names list behind «refer a letter» is for those who refer letters, not every employee."""

    def setUp(self):
        self.make_world()
        self.api = APIClient()

    def test_an_employee_without_archive_roles_gets_no_names(self):
        self.api.force_authenticate(create_account(username="plain.employee"))
        self.assertEqual(self.api.get("/api/archive/referrals/recipients/").status_code, 403)

    def test_whoever_refers_letters_gets_the_list(self):
        self.grant(self.clerk, codes.REFER_LETTER)
        self.api.force_authenticate(self.clerk)
        response = self.api.get("/api/archive/referrals/recipients/")
        self.assertEqual(response.status_code, 200)
        self.assertTrue(any(row["kind"] == "user" for row in response.data))
