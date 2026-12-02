from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import User
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog

URL = "/api/accounts/users/{}/delete/"


class DeleteAccountTests(TestCase):
    """الحذف النهائي: للمدير العام وحده، بعد التعطيل، وبتأكيد الاسم؛ ولا يُحذف المدير ولا النفس."""

    def setUp(self):
        self.admin = create_account(username="root.admin")
        self.admin.is_superuser = True
        self.admin.save(update_fields=["is_superuser"])
        self.staff = create_account(username="plain.user")
        self.target = create_account(username="leaving.user")

    def client_for(self, user):
        client = APIClient(HTTP_HOST="localhost")
        client.force_authenticate(user)
        return client

    def test_only_the_superuser_deletes_an_inactive_account_after_typing_its_name(self):
        admin = self.client_for(self.admin)
        self.assertEqual(self.client_for(self.staff).post(URL.format(self.target.pk), {}).status_code, 403)
        self.assertEqual(admin.post(URL.format(self.target.pk), {"username": "leaving.user"}).status_code, 400)  # فعّال
        User.objects.filter(pk=self.target.pk).update(is_active=False)
        check = admin.post(URL.format(self.target.pk), {"check": "true"})
        self.assertEqual(check.status_code, 200)
        self.assertEqual(check.json()["blockers"], {})
        self.assertEqual(admin.post(URL.format(self.target.pk), {"username": "wrong"}).status_code, 400)
        self.assertEqual(admin.post(URL.format(self.target.pk), {"username": "leaving.user"}).status_code, 204)
        self.assertFalse(User.objects.filter(pk=self.target.pk).exists())
        self.assertTrue(AuditLog.objects.filter(changes__event="account_deleted", changes__username="leaving.user").exists())

    def test_never_self_nor_another_admin(self):
        other = create_account(username="other.admin")
        User.objects.filter(pk=other.pk).update(is_superuser=True, is_active=False)
        admin = self.client_for(self.admin)
        self.assertEqual(admin.post(URL.format(self.admin.pk), {"username": "root.admin"}).status_code, 400)
        self.assertEqual(admin.post(URL.format(other.pk), {"username": "other.admin"}).status_code, 400)
