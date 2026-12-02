from datetime import date

from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.db.models import ProtectedError
from django.utils import timezone, translation

from apps.document.models import Document, DocumentType
from apps.document.services import create_document

from .helpers import MediaTestCase, document_type, pdf_file


class DocumentTypeTests(MediaTestCase):
    def test_code_is_unique_and_a_new_type_is_just_a_row(self):
        self.assertEqual(str(document_type(code="national-id", name_ar="البطاقة الوطنية", name_en="National ID")), "البطاقة الوطنية")
        with transaction.atomic(), self.assertRaises(IntegrityError):
            document_type(code="passport")

    def test_a_type_in_use_cannot_be_deleted(self):
        create_document(profile=self.profile, document_type=self.passport, file=pdf_file(), actor=self.owner, request=None)
        with self.assertRaises(ProtectedError):
            self.passport.delete()


class DocumentTests(MediaTestCase):
    def build(self, **fields):
        return Document(profile=self.profile, document_type=self.passport, file=pdf_file(), **fields)

    def test_a_new_document_is_pending_and_active(self):
        document = create_document(profile=self.profile, document_type=self.passport, file=pdf_file(), actor=self.owner, request=None)
        self.assertEqual((document.verification_status, document.is_active), (Document.VerificationStatus.PENDING, True))
        self.assertEqual(list(self.profile.documents.all()), [document])

    def test_expiry_cannot_precede_issue(self):
        with self.assertRaises(ValidationError) as refused:
            self.build(issue_date=date(2025, 1, 1), expiry_date=date(2024, 12, 31)).full_clean()
        self.assertIn("expiry_date", refused.exception.message_dict)
        self.build(issue_date=date(2025, 1, 1), expiry_date=date(2025, 1, 1)).full_clean()

    def test_a_pending_document_carries_no_review(self):
        for fields in ({"verified_by": self.owner}, {"verified_at": timezone.now()}):
            with self.subTest(fields=list(fields)), self.assertRaises(ValidationError):
                self.build(**fields).full_clean()

    def test_a_review_status_needs_the_review_services(self):
        for status in (Document.VerificationStatus.VERIFIED, Document.VerificationStatus.REJECTED):
            with self.subTest(status=status), self.assertRaises(ValidationError):
                self.build(verification_status=status).full_clean()
            self.build(verification_status=status, verified_at=timezone.now(), verified_by=self.owner).full_clean()

    def test_the_profile_is_the_accounts_profile_and_is_protected(self):
        document = create_document(profile=self.profile, document_type=self.passport, file=pdf_file(), actor=self.owner, request=None)
        self.assertEqual(document.profile.user, self.owner)
        with self.assertRaises(ProtectedError):
            self.profile.delete()

    def test_string_names_owner_type_and_status(self):
        document = create_document(profile=self.profile, document_type=self.passport, file=pdf_file(), actor=self.owner, request=None)
        self.assertEqual(str(document), f"{self.profile} - جواز سفر (PENDING)")

    def test_types_are_ordered_by_english_name_as_in_the_source(self):
        document_type(code="b", name_ar="ب", name_en="A")
        document_type(code="a", name_ar="أ", name_en="B")
        self.assertEqual(list(DocumentType.objects.values_list("code", flat=True)), ["b", "a", "passport"])

    def test_name_follows_the_active_language_and_falls_back_to_english(self):
        untranslated = DocumentType.objects.create(code="residence", name_en="Residence Card")
        with translation.override("ar"):
            self.assertEqual((self.passport.name, untranslated.name), ("جواز سفر", "Residence Card"))
        with translation.override("en"):
            self.assertEqual((self.passport.name, str(untranslated)), ("Passport", "Residence Card"))

    def test_the_english_name_is_required_and_the_arabic_one_is_not(self):
        with self.assertRaises(ValidationError) as refused:
            DocumentType(code="x", name_ar="س").full_clean()
        self.assertEqual(list(refused.exception.message_dict), ["name_en"])
        DocumentType(code="y", name_en="Y").full_clean()
