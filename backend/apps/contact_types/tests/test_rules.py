from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction

from apps.accounts.services.phone import deactivate_phone
from apps.audit.models import AuditLog

from .. import services
from ..models import ContactMethod, ContactMethodType
from .helpers import ContactTestCase, phone_of


class TypeTests(ContactTestCase):
    def test_a_new_channel_is_a_row_never_a_code_change_and_nothing_is_seeded(self):
        self.assertEqual(ContactMethodType.objects.count(), 2)
        future = ContactMethodType.objects.create(code="signal-2030", name_en="Some Future Platform")
        self.assertTrue(future.is_active)
        with self.assertRaises(IntegrityError), transaction.atomic():
            ContactMethodType.objects.create(code="telegram", name_en="Again")

    def test_an_inactive_type_takes_no_new_contact_method_and_existing_ones_keep_it(self):
        existing = self.add(value="@handle")
        self.telegram.is_active = False
        self.telegram.save()
        with self.assertRaisesMessage(ValidationError, "inactive"):
            self.add(value="@another")
        edited = services.update_contact_method(actor=self.owner, contact_method=existing, value="@renamed")
        self.assertEqual((edited.contact_method_type, edited.value), (self.telegram, "@renamed"))


class ValueOrPhoneTests(ContactTestCase):
    def test_exactly_one_of_a_value_or_a_phone(self):
        phone = phone_of(self.owner)
        for fields in ({}, {"value": "   "}, {"value": "@x", "phone_number": phone}):
            with self.subTest(fields=list(fields)), self.assertRaises(ValidationError):
                self.add(**fields)
        self.assertFalse(ContactMethod.objects.exists())
        by_value = self.add(value=" @handle ")
        by_phone = self.add(kind=self.whatsapp, phone_number=phone)
        self.assertEqual((by_value.value, by_value.resolved_value), ("@handle", "@handle"))
        self.assertEqual((by_phone.value, by_phone.resolved_value), ("", phone.normalized_number))

    def test_the_database_holds_the_rule_too(self):
        phone = phone_of(self.owner)
        for fields in ({"value": ""}, {"value": "@x", "phone_number": phone}):
            with self.subTest(fields=list(fields)), self.assertRaises(IntegrityError), transaction.atomic():
                ContactMethod.objects.create(profile=self.owner.profile, contact_method_type=self.telegram, **fields)

    def test_only_ones_own_active_phone(self):
        theirs = phone_of(self.other, "07701234567")
        with self.assertRaisesMessage(ValidationError, "does not belong"):
            self.add(kind=self.whatsapp, phone_number=theirs)
        mine = phone_of(self.owner)
        deactivate_phone(mine)
        with self.assertRaisesMessage(ValidationError, "inactive"):
            self.add(kind=self.whatsapp, phone_number=mine)

    def test_the_digits_live_in_accounts_only(self):
        names = {field.name for field in ContactMethod._meta.get_fields()}
        self.assertTrue({"email", "phone", "number"}.isdisjoint(names))
        phone_of(self.owner)
        self.assertFalse(ContactMethod.objects.exists())


class EmailTests(ContactTestCase):
    def setUp(self):
        super().setUp()
        self.email = ContactMethodType.objects.create(code="email", name_en="Email")

    def test_the_reserved_email_type_takes_an_address_only(self):
        self.assertEqual(self.add(kind=self.email, value="person@example.com").resolved_value, "person@example.com")
        with self.assertRaises(ValidationError):
            self.add(kind=self.email, value="not-an-email")
        caps = ContactMethodType.objects.create(code="EMAIL", name_en="Email (caps)")
        with self.assertRaises(ValidationError):
            self.add(kind=caps, value="also-not-an-email")
        self.assertEqual(self.add(value="@handle").value, "@handle")


class DuplicateTests(ContactTestCase):
    def test_one_person_never_has_the_same_channel_twice(self):
        self.add(value="dup@example.com")
        with self.assertRaisesMessage(ValidationError, "already has"):
            self.add(value="dup@example.com")
        self.assertEqual(self.add(kind=self.whatsapp, value="dup@example.com").value, "dup@example.com")
        from .helpers import grant

        grant(self.other, ["contact_types.add_contactmethod"])
        self.assertEqual(self.add(actor=self.other, value="dup@example.com").value, "dup@example.com")

    def test_the_same_phone_once_per_type(self):
        phone = phone_of(self.owner)
        self.add(kind=self.whatsapp, phone_number=phone)
        with self.assertRaisesMessage(ValidationError, "already has"):
            self.add(kind=self.whatsapp, phone_number=phone)
        self.assertEqual(self.add(kind=self.telegram, phone_number=phone).resolved_value, phone.normalized_number)


class LifecycleTests(ContactTestCase):
    def test_deactivated_never_deleted_then_reactivated_with_the_audit_trail(self):
        method = self.add(value="@handle")
        services.deactivate_contact_method(actor=self.owner, contact_method=method)
        with self.assertRaisesMessage(ValidationError, "already inactive"):
            services.deactivate_contact_method(actor=self.owner, contact_method=method)
        self.assertFalse(ContactMethod.objects.get(pk=method.pk).is_active)
        services.reactivate_contact_method(actor=self.owner, contact_method=method)
        self.assertEqual(
            list(AuditLog.objects.filter(target_object_id=method.pk, target_content_type__app_label="contact_types")
                 .order_by("pk").values_list("action", flat=True)),
            ["CREATE", "SOFT_DELETE", "RESTORE"],
        )

    def test_an_edit_audits_what_changed_and_never_the_owner(self):
        method = self.add(value="@old")
        services.update_contact_method(actor=self.owner, contact_method=method, value="@new")
        entry = AuditLog.objects.filter(action="UPDATE", target_object_id=method.pk).get()
        self.assertEqual(entry.changes, {"value": {"old": "@old", "new": "@new"}})
        services.update_contact_method(actor=self.owner, contact_method=method, value="@new")
        self.assertEqual(AuditLog.objects.filter(action="UPDATE", target_object_id=method.pk).count(), 1)
        with self.assertRaises(ValueError):
            services.update_contact_method(actor=self.owner, contact_method=method, profile=self.other.profile)

    def test_a_reactivation_needs_its_phone_still_usable(self):
        phone = phone_of(self.owner)
        method = self.add(kind=self.whatsapp, phone_number=phone)
        services.deactivate_contact_method(actor=self.owner, contact_method=method)
        deactivate_phone(phone)
        with self.assertRaisesMessage(ValidationError, "inactive"):
            services.reactivate_contact_method(actor=self.owner, contact_method=method)
