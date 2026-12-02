from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.test import TestCase
from django.utils import timezone

from apps.accounts.models import PhoneCountry, PhoneNumber, PhoneOperator, PhonePrefix
from apps.accounts.services.account import create_account
from apps.accounts.services.phone import (
    add_phone_number,
    deactivate_phone,
    detect_operator,
    normalize_phone_number,
    parse_phone_number,
    set_primary_phone,
)
from apps.accounts.services.verification import mark_phone_verified


class PhoneTestCase(TestCase):

    def setUp(self):
        self.iraq = PhoneCountry.objects.get(code="IQ")
        self.zain = PhoneOperator.objects.get(country=self.iraq, code="zain-iraq")
        self.asiacell = PhoneOperator.objects.get(country=self.iraq, code="asiacell")
        self.korek = PhoneOperator.objects.get(country=self.iraq, code="korek")
        PhonePrefix.objects.create(country=self.iraq, operator=self.zain, prefix="78")
        PhonePrefix.objects.create(country=self.iraq, operator=self.asiacell, prefix="77")
        self.user = create_account(username="caller")

    def assert_rejected(self, raw, code, country=None):
        with self.assertRaises(ValidationError) as context:
            parse_phone_number(raw, country)
        self.assertEqual(context.exception.code, code)


class PhoneCountryDataTests(PhoneTestCase):
    def test_iraq_is_seeded_as_default_country(self):
        self.assertEqual(self.iraq.calling_code, "964")
        self.assertEqual(self.iraq.trunk_prefix, "0")
        self.assertEqual((self.iraq.min_length, self.iraq.max_length), (10, 10))
        self.assertTrue(self.iraq.is_default)

    def test_operators_are_seeded_without_prefixes(self):
        self.assertEqual(
            set(PhoneOperator.objects.filter(country=self.iraq).values_list("name", flat=True)),
            {"Zain Iraq", "Asiacell", "Korek"},
        )
        self.assertFalse(PhonePrefix.objects.filter(operator=self.korek).exists())

    def test_only_one_default_country(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            PhoneCountry.objects.create(
                code="JO", name="الأردن", calling_code="962", min_length=9, max_length=9, is_default=True
            )

    def test_country_lengths_must_be_consistent(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            PhoneCountry.objects.create(code="XX", name="خطأ", calling_code="999", min_length=9, max_length=8)


class NormalizationTests(PhoneTestCase):
    def test_local_number_is_normalized_to_international(self):
        self.assertEqual(normalize_phone_number("07801234567"), "+9647801234567")

    def test_equivalent_formats_normalize_to_same_number(self):
        for raw in (
            "+9647801234567",
            "009647801234567",
            "+964 780 123 4567",
            "0780-123-4567",
            "(0780) 123.4567",
            "7801234567",
            "٠٧٨٠١٢٣٤٥٦٧",
        ):
            with self.subTest(raw=raw):
                self.assertEqual(normalize_phone_number(raw), "+9647801234567")

    def test_parsed_parts(self):
        parsed = parse_phone_number("07801234567")
        self.assertEqual(parsed.country, self.iraq)
        self.assertEqual(parsed.national_number, "7801234567")
        self.assertEqual(parsed.e164, "+9647801234567")


class ValidationTests(PhoneTestCase):
    def test_invalid_characters_are_rejected(self):
        self.assert_rejected("0780ABC4567", "invalid_characters")
        self.assert_rejected("", "invalid_characters")
        self.assert_rejected("+", "invalid_characters")

    def test_wrong_length_is_rejected(self):
        self.assert_rejected("0780123456", "invalid_length")
        self.assert_rejected("078012345678", "invalid_length")
        self.assert_rejected("+96478012345", "invalid_length")

    def test_unsupported_country_code_is_rejected(self):
        self.assert_rejected("+447911123456", "unsupported_country")

    def test_inactive_country_is_rejected(self):
        self.iraq.is_active = False
        self.iraq.save()
        self.assert_rejected("+9647801234567", "unsupported_country")

    def test_number_must_match_given_country(self):
        jordan = PhoneCountry.objects.create(code="JO", name="الأردن", calling_code="962", min_length=9, max_length=9)
        self.assert_rejected("+9647801234567", "country_mismatch", country=jordan)

    def test_local_number_uses_given_country(self):
        jordan = PhoneCountry.objects.create(
            code="JO", name="الأردن", calling_code="962", trunk_prefix="0", min_length=9, max_length=9
        )
        self.assertEqual(normalize_phone_number("0791234567", jordan), "+962791234567")

    def test_local_number_without_default_country_is_rejected(self):
        self.iraq.is_default = False
        self.iraq.save()
        self.assert_rejected("07801234567", "country_required")

    def test_unknown_prefix_allowed_unless_country_requires_known_prefix(self):
        self.assertIsNone(parse_phone_number("07501234567").operator)

        self.iraq.require_known_prefix = True
        self.iraq.save()
        self.assert_rejected("07501234567", "unknown_prefix")
        self.assertEqual(parse_phone_number("07801234567").operator, self.zain)


class OperatorDetectionTests(PhoneTestCase):
    def test_operator_detected_from_prefix(self):
        self.assertEqual(parse_phone_number("07801234567").operator, self.zain)
        self.assertEqual(parse_phone_number("07701234567").operator, self.asiacell)

    def test_longest_prefix_wins(self):
        PhonePrefix.objects.create(country=self.iraq, operator=self.korek, prefix="789")
        self.assertEqual(detect_operator(self.iraq, "7891234567"), self.korek)
        self.assertEqual(detect_operator(self.iraq, "7801234567"), self.zain)

    def test_no_matching_prefix_returns_none(self):
        self.assertIsNone(detect_operator(self.iraq, "7501234567"))

    def test_inactive_prefix_is_ignored(self):
        PhonePrefix.objects.filter(prefix="78").update(is_active=False)
        self.assertIsNone(detect_operator(self.iraq, "7801234567"))

    def test_inactive_operator_is_ignored(self):
        self.zain.is_active = False
        self.zain.save()
        self.assertIsNone(detect_operator(self.iraq, "7801234567"))

    def test_prefix_is_unique_within_country(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            PhonePrefix.objects.create(country=self.iraq, operator=self.korek, prefix="78")

    def test_prefix_operator_must_belong_to_country(self):
        jordan = PhoneCountry.objects.create(code="JO", name="الأردن", calling_code="962", min_length=9, max_length=9)
        prefix = PhonePrefix(country=jordan, operator=self.zain, prefix="79")
        with self.assertRaises(ValidationError):
            prefix.full_clean()


class PhoneNumberTests(PhoneTestCase):
    def test_add_phone_number_stores_normalized_data(self):
        phone = add_phone_number(self.user, " 0780 123 4567 ")

        self.assertEqual(phone.number, "0780 123 4567")
        self.assertEqual(phone.normalized_number, "+9647801234567")
        self.assertEqual(phone.country, self.iraq)
        self.assertEqual(phone.operator, self.zain)
        self.assertTrue(phone.is_active)

    def test_invalid_number_is_not_saved(self):
        with self.assertRaises(ValidationError):
            add_phone_number(self.user, "12345")
        self.assertFalse(PhoneNumber.objects.exists())

    def test_user_can_have_multiple_numbers(self):
        add_phone_number(self.user, "07801234567")
        add_phone_number(self.user, "07701234567")
        self.assertEqual(self.user.phone_numbers.count(), 2)

    def test_same_active_number_cannot_belong_to_two_accounts(self):
        add_phone_number(self.user, "07801234567")
        other = create_account(username="other")
        with self.assertRaises(ValidationError):
            add_phone_number(other, "+9647801234567")

    def test_active_number_uniqueness_is_enforced_by_database(self):
        add_phone_number(self.user, "07801234567")
        other = create_account(username="other")
        with self.assertRaises(IntegrityError), transaction.atomic():
            PhoneNumber.objects.create(
                user=other, country=self.iraq, number="x", normalized_number="+9647801234567"
            )

    def test_deactivated_number_can_be_registered_again(self):
        phone = add_phone_number(self.user, "07801234567")
        deactivate_phone(phone)
        other = create_account(username="other")

        self.assertEqual(add_phone_number(other, "07801234567").normalized_number, "+9647801234567")
        self.assertEqual(PhoneNumber.objects.filter(normalized_number="+9647801234567").count(), 2)


class PrimaryPhoneTests(PhoneTestCase):
    def test_first_number_becomes_primary(self):
        first = add_phone_number(self.user, "07801234567")
        second = add_phone_number(self.user, "07701234567")

        self.assertTrue(first.is_primary)
        self.assertFalse(second.is_primary)

    def test_make_primary_moves_primary_flag(self):
        first = add_phone_number(self.user, "07801234567")
        second = add_phone_number(self.user, "07701234567", make_primary=True)

        first.refresh_from_db()
        self.assertTrue(second.is_primary)
        self.assertFalse(first.is_primary)
        self.assertEqual(self.user.phone_numbers.filter(is_primary=True).count(), 1)

    def test_set_primary_phone(self):
        first = add_phone_number(self.user, "07801234567")
        second = add_phone_number(self.user, "07701234567")
        set_primary_phone(second)

        first.refresh_from_db()
        self.assertFalse(first.is_primary)
        self.assertTrue(second.is_primary)

    def test_only_one_primary_enforced_by_database(self):
        add_phone_number(self.user, "07801234567")
        with self.assertRaises(IntegrityError), transaction.atomic():
            PhoneNumber.objects.create(
                user=self.user, country=self.iraq, number="x", normalized_number="+9647701234567", is_primary=True
            )

    def test_deactivating_primary_promotes_next_active_number(self):
        first = add_phone_number(self.user, "07801234567")
        second = add_phone_number(self.user, "07701234567")
        deactivate_phone(first)

        second.refresh_from_db()
        self.assertFalse(first.is_primary)
        self.assertTrue(second.is_primary)

    def test_inactive_number_cannot_be_primary(self):
        phone = add_phone_number(self.user, "07801234567")
        deactivate_phone(phone)
        with self.assertRaises(ValidationError):
            set_primary_phone(phone)


class PhoneVerificationTests(PhoneTestCase):
    def test_valid_number_is_not_verified_by_default(self):
        phone = add_phone_number(self.user, "07801234567")
        self.assertFalse(phone.is_verified)
        self.assertIsNone(phone.verified_at)

    def test_mark_phone_verified(self):
        phone = mark_phone_verified(add_phone_number(self.user, "07801234567"))
        phone.refresh_from_db()

        self.assertTrue(phone.is_verified)
        self.assertIsNotNone(phone.verified_at)

    def test_verifying_twice_keeps_original_timestamp(self):
        phone = mark_phone_verified(add_phone_number(self.user, "07801234567"))
        verified_at = phone.verified_at
        mark_phone_verified(phone)
        self.assertEqual(PhoneNumber.objects.get(pk=phone.pk).verified_at, verified_at)

    def test_inactive_number_cannot_be_verified(self):
        phone = add_phone_number(self.user, "07801234567")
        deactivate_phone(phone)
        with self.assertRaises(ValidationError):
            mark_phone_verified(phone)

    def test_verified_flag_requires_timestamp(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            PhoneNumber.objects.create(
                user=self.user, country=self.iraq, number="x", normalized_number="+9647801234567", is_verified=True
            )
        PhoneNumber.objects.create(
            user=self.user,
            country=self.iraq,
            number="x",
            normalized_number="+9647801234567",
            is_verified=True,
            verified_at=timezone.now(),
        )
