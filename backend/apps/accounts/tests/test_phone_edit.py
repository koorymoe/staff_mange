from django.core.exceptions import ValidationError

from apps.accounts.services.account import create_account
from apps.accounts.services.phone import add_phone_number, edit_phone_number

from .test_phone import PhoneTestCase


class EditPhoneNumberTests(PhoneTestCase):
    """تعديل أرقام رقم موجود (مثل تعديل الإيميل): يغيّر الرقم ويمنع تكراره على حساب آخر."""

    def test_editing_changes_the_digits_and_keeps_the_same_row(self):
        phone = add_phone_number(self.user, "07801234567")
        edited = edit_phone_number(phone, "07701234567")
        self.assertEqual(edited.pk, phone.pk)
        self.assertEqual(edited.normalized_number, "+9647701234567")
        self.assertEqual(edited.operator, self.asiacell)

    def test_editing_to_a_number_used_by_another_active_account_is_rejected(self):
        other = create_account(username="other")
        add_phone_number(other, "07801234567")
        phone = add_phone_number(self.user, "07701234567")
        with self.assertRaises(ValidationError) as context:
            edit_phone_number(phone, "07801234567")
        self.assertEqual(context.exception.code, "number_in_use")

    def test_editing_to_its_own_number_is_allowed(self):
        phone = add_phone_number(self.user, "07801234567")
        edited = edit_phone_number(phone, "07801234567")
        self.assertEqual(edited.normalized_number, "+9647801234567")
