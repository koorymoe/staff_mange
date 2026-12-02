from datetime import date

from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.db.models import ProtectedError
from django.test import TestCase

from apps.institution.models import Institution, InstitutionAlias, InstitutionLeadership
from apps.institution.services import appoint_institution_leader, end_institution_leadership

from .helpers import geo_tree, institution, institution_type, position


def duplicate(test, create):
    with test.assertRaises(IntegrityError), transaction.atomic():
        create()


class LookupTests(TestCase):
    def test_type_and_position_codes_are_unique(self):
        institution_type(code="college")
        position(code="dean")
        duplicate(self, lambda: institution_type(code="college"))
        duplicate(self, lambda: position(code="dean"))

    def test_a_new_kind_is_just_a_row(self):
        kind = institution_type(code="research-center", name_ar="مركز بحثي", name_en="Research Center")
        self.assertTrue(kind.is_active)
        self.assertEqual(str(kind), "مركز بحثي")

    def test_type_in_use_cannot_be_deleted(self):
        kind = institution_type()
        institution(kind)
        with self.assertRaises(ProtectedError):
            kind.delete()


class InstitutionTests(TestCase):
    def test_bilingual_name_and_defaults(self):
        record = institution()
        self.assertEqual((record.name_ar, record.name_en, record.is_active), ("جامعة بغداد", "University of Baghdad", True))

    def test_both_names_are_required(self):
        for names in ({"name_ar": ""}, {"name_en": ""}):
            with self.subTest(names=names), self.assertRaises(ValidationError):
                institution(**names)

    def test_established_year_rules(self):
        self.assertEqual(institution(established_year=1957).established_year, 1957)
        self.assertIsNone(institution(name_ar="ب", name_en="B").established_year)
        for year in (date.today().year + 5, 500):
            with self.subTest(year=year), self.assertRaises(ValidationError):
                institution(name_ar="ج", name_en="C", established_year=year)

    def test_the_current_year_is_allowed(self):
        self.assertEqual(institution(established_year=date.today().year).established_year, date.today().year)

    def test_several_institutions_share_nothing(self):
        institution()
        institution(institution_type(code="institute"), name_ar="معهد تقني", name_en="Technical Institute")
        self.assertEqual(Institution.objects.count(), 2)


class GeoTests(TestCase):
    def setUp(self):
        self.geo = geo_tree()

    def test_full_location_chain(self):
        record = institution(
            country=self.geo["iraq"], administrative_division=self.geo["karkh"], locality=self.geo["area"]
        )
        self.assertEqual((record.country, record.locality), (self.geo["iraq"], self.geo["area"]))

    def test_location_is_optional(self):
        self.assertIsNone(institution().country)

    def test_inconsistent_location_is_rejected(self):
        for location in (
            {"country": self.geo["jordan"], "administrative_division": self.geo["baghdad"]},
            {"administrative_division": self.geo["baghdad"], "locality": self.geo["area"]},
            {"country": self.geo["jordan"], "locality": self.geo["area"]},
        ):
            with self.subTest(location=location), self.assertRaises(ValidationError):
                institution(**location)

    def test_geo_rows_in_use_cannot_be_deleted(self):
        institution(country=self.geo["iraq"], administrative_division=self.geo["karkh"], locality=self.geo["area"])
        for row in (self.geo["area"], self.geo["iraq"]):
            with self.subTest(row=row), self.assertRaises(ProtectedError):
                row.delete()


class AliasTests(TestCase):
    def test_alias_never_changes_the_official_name(self):
        record = institution()
        InstitutionAlias.objects.create(institution=record, alias="جامعه بغداد")
        record.refresh_from_db()
        self.assertEqual(record.name_ar, "جامعة بغداد")

    def test_alias_is_unique_per_institution_only(self):
        first = institution()
        second = institution(name_ar="جامعة أخرى", name_en="Another University")
        InstitutionAlias.objects.create(institution=first, alias="UoB")
        InstitutionAlias.objects.create(institution=second, alias="UoB")
        duplicate(self, lambda: InstitutionAlias.objects.create(institution=first, alias="UoB"))


class LeadershipTests(TestCase):
    def setUp(self):
        self.institution = institution()
        self.president = position()

    def appoint(self, start, name="President A", role=None):
        return appoint_institution_leader(
            institution=self.institution, position=role or self.president, start_date=start, full_name_en=name
        )

    def test_first_appointment_is_current(self):
        leadership = appoint_institution_leader(
            institution=self.institution,
            position=self.president,
            start_date=date(2020, 1, 1),
            full_name_ar="الرئيس أ",
        )
        self.assertTrue(leadership.is_current)

    def test_successor_closes_the_previous_term_and_history_stays(self):
        first = self.appoint(date(2020, 1, 1))
        second = self.appoint(date(2024, 1, 1), "President B")
        first.refresh_from_db()
        self.assertEqual(first.end_date, date(2023, 12, 31))
        self.assertTrue(second.is_current)
        self.assertEqual(self.institution.leaderships.count(), 2)
        self.assertEqual([term.full_name_en for term in self.institution.current_leadership], ["President B"])

    def test_different_positions_are_current_together(self):
        self.appoint(date(2020, 1, 1))
        self.appoint(date(2021, 1, 1), "VP A", role=position(code="vice-president", name_en="Vice President"))
        self.assertEqual(len(self.institution.current_leadership), 2)

    def test_successor_must_start_after_the_current_holder(self):
        self.appoint(date(2020, 1, 1))
        for start in (date(2019, 1, 1), date(2020, 1, 1)):
            with self.subTest(start=start), self.assertRaises(ValidationError):
                self.appoint(start, "Impossible")
        self.assertEqual(self.institution.leaderships.count(), 1)

    def test_a_name_is_required(self):
        with self.assertRaises(ValidationError):
            appoint_institution_leader(institution=self.institution, position=self.president, start_date=date(2020, 1, 1))

    def test_two_open_terms_are_impossible_in_the_database(self):
        InstitutionLeadership.objects.create(
            institution=self.institution, position=self.president, full_name_en="A", start_date=date(2020, 1, 1)
        )
        duplicate(
            self,
            lambda: InstitutionLeadership.objects.create(
                institution=self.institution, position=self.president, full_name_en="B", start_date=date(2021, 1, 1)
            ),
        )

    def test_ending_a_term_without_a_successor(self):
        ended = end_institution_leadership(leadership=self.appoint(date(2020, 1, 1)), end_date=date(2022, 6, 30))
        self.assertFalse(ended.is_current)
        self.assertEqual(self.institution.current_leadership, [])

    def test_an_ended_term_cannot_be_ended_again(self):
        term = end_institution_leadership(leadership=self.appoint(date(2020, 1, 1)), end_date=date(2022, 6, 30))
        with self.assertRaises(ValidationError):
            end_institution_leadership(leadership=term, end_date=date(2023, 1, 1))
        term.refresh_from_db()
        self.assertEqual(term.end_date, date(2022, 6, 30))

    def test_end_date_cannot_precede_start_date(self):
        with self.assertRaises(ValidationError):
            end_institution_leadership(leadership=self.appoint(date(2020, 1, 1)), end_date=date(2019, 1, 1))

    def test_position_in_use_cannot_be_deleted(self):
        self.appoint(date(2020, 1, 1))
        with self.assertRaises(ProtectedError):
            self.president.delete()
