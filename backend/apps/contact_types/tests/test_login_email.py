from django.core.exceptions import ValidationError

from apps.accounts.models import User

from .. import services
from ..models import ContactMethod, ContactMethodType
from .helpers import ContactTestCase


class LoginEmailSyncTests(ContactTestCase):
    """الإيميل وسيلة اتصال ووسيلة تسجيل دخول: إيميل الحساب يبقى مطابقاً لأحدث إيميل مُفعّل في وسائل اتصاله."""

    def setUp(self):
        super().setUp()
        self.email = ContactMethodType.objects.create(code="email", name_en="Email", name_ar="البريد الإلكتروني")

    def _email(self, user):
        return User.objects.get(pk=user.pk).email

    def test_adding_an_email_contact_sets_the_login_email(self):
        self.add(kind=self.email, value="owner@college.edu")
        self.assertEqual(self._email(self.owner), "owner@college.edu")

    def test_editing_the_email_contact_updates_the_login_email(self):
        method = self.add(kind=self.email, value="old@college.edu")
        services.update_contact_method(actor=self.owner, contact_method=method, value="new@college.edu")
        self.assertEqual(self._email(self.owner), "new@college.edu")

    def test_deactivating_the_email_clears_the_login_email(self):
        method = self.add(kind=self.email, value="owner@college.edu")
        services.deactivate_contact_method(actor=self.owner, contact_method=method)
        self.assertEqual(self._email(self.owner), "")

    def test_reactivating_restores_the_login_email(self):
        method = self.add(kind=self.email, value="owner@college.edu")
        services.deactivate_contact_method(actor=self.owner, contact_method=method)
        services.reactivate_contact_method(actor=self.owner, contact_method=method)
        self.assertEqual(self._email(self.owner), "owner@college.edu")

    def test_a_non_email_contact_does_not_touch_the_login_email(self):
        self.add(kind=self.telegram, value="@handle")
        self.assertEqual(self._email(self.owner), "")

    def test_an_email_used_by_another_account_is_rejected(self):
        self.other.email = "taken@college.edu"
        self.other.save(update_fields=["email"])
        with self.assertRaisesMessage(ValidationError, "another account"):
            self.add(kind=self.email, value="TAKEN@college.edu")
        self.assertEqual(self._email(self.owner), "")

    def test_latest_active_email_wins_when_there_are_several(self):
        self.add(kind=self.email, value="first@college.edu")
        self.add(kind=self.email, value="second@college.edu")
        self.assertEqual(self._email(self.owner), "second@college.edu")
