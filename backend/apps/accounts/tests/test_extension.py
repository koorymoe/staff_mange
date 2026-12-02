from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.test import TestCase

from apps.accounts.models import Extension


class ExtensionTests(TestCase):
    def test_create_extension(self):
        extension = Extension.objects.create(extension_number="2105")
        self.assertTrue(extension.is_active)
        self.assertEqual(str(extension), "2105")

    def test_extension_number_is_unique(self):
        Extension.objects.create(extension_number="2105")
        with self.assertRaises(IntegrityError), transaction.atomic():
            Extension.objects.create(extension_number="2105")

    def test_extension_number_accepts_digits_only(self):
        for value in ("21A5", "+964", "21 05"):
            with self.subTest(value=value), self.assertRaises(ValidationError):
                Extension(extension_number=value).full_clean()

    def test_extension_can_be_deactivated(self):
        extension = Extension.objects.create(extension_number="2105")
        extension.is_active = False
        extension.save()
        self.assertFalse(Extension.objects.get(pk=extension.pk).is_active)
