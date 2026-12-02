from django.db import IntegrityError, transaction
from django.db.models import ProtectedError
from django.test import TestCase
from django.utils import timezone

from ..models import (
    ArchiveEvent, ArchiveLetter, Category, ConfidentialityLevel, ExternalParty, NumberingPolicy, PolicyImmutable,
)
from .base import ArchiveFixture


class SeedTests(TestCase):

    # --- البيانات الافتراضية ---
    def test_three_levels_ranked_with_cumulative_codes(self):
        rows = list(ConfidentialityLevel.objects.values_list("code", "rank", "required_code"))
        self.assertEqual(rows, [("normal", 1, ""), ("confidential", 2, "archive.view_confidential"),
                                ("secret", 3, "archive.view_secret")])

    def test_one_current_policy_per_direction(self):
        current = NumberingPolicy.objects.filter(is_current=True)
        self.assertEqual(sorted(current.values_list("direction", "prefix")), [("IN", "IN"), ("OUT", "OUT")])
        for policy in current:
            self.assertEqual((policy.parts, policy.separator, policy.padding, policy.reset),
                             (["PREFIX", "YEAR", "SEQUENCE"], "-", 4, "YEARLY"))


class ConstraintTests(ArchiveFixture, TestCase):
    def setUp(self):
        self.make_world()

    def refused(self, **fields):
        with self.assertRaises(IntegrityError), transaction.atomic():
            self.register(**fields)

    # --- قيود الكتاب ---
    def test_a_number_is_unique_within_its_direction_only(self):
        with transaction.atomic():
            self.register("IN", number="X-1", manual=True)
            self.register("OUT", number="X-1", manual=True)
        self.refused(direction="IN", number="X-1", manual=True)

    def test_a_registered_letter_needs_its_number_and_registration(self):
        self.refused(number="", manual=True)
        with self.assertRaises(IntegrityError), transaction.atomic():
            ArchiveLetter.objects.create(direction="IN", state="REGISTERED", subject="s", confidentiality=self.normal,
                                         organisation=self.organisation, created_by=self.clerk)

    def test_a_draft_has_no_number(self):
        ArchiveLetter.objects.create(direction="IN", subject="s", confidentiality=self.normal,
                                     organisation=self.organisation, created_by=self.clerk)
        with self.assertRaises(IntegrityError), transaction.atomic():
            ArchiveLetter.objects.create(direction="IN", subject="s", confidentiality=self.normal, registry_number="1",
                                         organisation=self.organisation, created_by=self.clerk)

    def test_an_automatic_number_records_its_policy(self):
        with transaction.atomic():
            letter = self.register()
        self.assertTrue(letter.numbering_policy.is_current)
        with self.assertRaises(IntegrityError), transaction.atomic():
            ArchiveLetter.objects.create(direction="IN", state="REGISTERED", subject="s", registry_number="Z",
                                         confidentiality=self.normal, organisation=self.organisation,
                                         created_by=self.clerk, registered_by=self.clerk,
                                         registered_at=timezone.now())

    def test_archived_state_and_date_go_together(self):
        self.refused(number="A-1", manual=True, state="ARCHIVED")

    def test_a_used_level_or_party_cannot_be_deleted(self):
        party = ExternalParty.objects.create(name_ar="وزارة التعليم العالي", kind="MINISTRY")
        with transaction.atomic():
            self.register(party=party)
        for row in (party, self.normal):
            with self.subTest(row=row), self.assertRaises(ProtectedError), transaction.atomic():
                row.delete()

    def test_an_unknown_confidentiality_code_is_refused_by_the_database(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            ConfidentialityLevel.objects.create(code="x", name_ar="x", name_en="x", rank=9, required_code="accounts.view_user")

    def test_a_party_or_category_is_not_its_own_parent(self):
        party = ExternalParty.objects.create(name_ar="جهة")
        category = Category.objects.create(code="c", name_ar="تصنيف")
        for row in (party, category):
            with self.subTest(row=row), self.assertRaises(IntegrityError), transaction.atomic():
                type(row).objects.filter(pk=row.pk).update(parent_id=row.pk)


class ImmutabilityTests(ArchiveFixture, TestCase):
    def setUp(self):
        self.make_world()

    # --- ما لا يُعدَّل ---
    def test_a_published_policy_cannot_be_edited(self):
        policy = NumberingPolicy.objects.get(direction="IN", is_current=True)
        policy.prefix = "CHANGED"
        with self.assertRaises(PolicyImmutable):
            policy.save()
        with self.assertRaises(PolicyImmutable):
            policy.save(update_fields=["prefix"])

    def test_events_are_append_only(self):
        with transaction.atomic():
            letter = self.register()
        event = ArchiveEvent.objects.create(letter=letter, kind="REGISTERED", actor=self.clerk)
        for attempt in (event.save, event.delete, ArchiveEvent.objects.all().delete,
                        lambda: ArchiveEvent.objects.update(kind="CHANGED")):
            with self.subTest(attempt=attempt), self.assertRaises(ValueError):
                attempt()
