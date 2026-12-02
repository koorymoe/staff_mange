from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.db.models import ProtectedError
from django.test import TestCase

from apps.geo.models import AdministrativeDivision, CountryAdministrativeLevel
from apps.geo.services import upsert_administrative_division
from apps.geo.validators import validate_hierarchy_consistency

from .helpers import continent, country, division, division_type, locality, names


def duplicate(test, create):
    with test.assertRaises(IntegrityError), transaction.atomic():
        create()


class ContinentCountryTests(TestCase):
    def test_create_continent_and_country(self):
        asia = continent("AS", "Asia")
        iraq = country(asia, "IQ", "Iraq")
        self.assertEqual(iraq.continent, asia)
        self.assertTrue(iraq.is_active)

    def test_codes_are_unique(self):
        asia = continent("AS", "Asia")
        country(asia, "IQ", "Iraq")
        duplicate(self, lambda: continent("AS", "Asia again"))
        duplicate(self, lambda: country(asia, "IQ", "Iraq again"))

    def test_arabic_and_english_names_are_stored(self):
        asia = continent("AS", "Asia")
        asia.name_ar = "آسيا"
        asia.save()
        asia.refresh_from_db()
        self.assertEqual((asia.name_ar, asia.name_en, str(asia)), ("آسيا", "Asia", "آسيا"))

    def test_continent_in_use_cannot_be_deleted(self):
        asia = continent("AS", "Asia")
        country(asia, "IQ", "Iraq")
        with self.assertRaises(ProtectedError):
            asia.delete()


class AdministrativeDivisionTests(TestCase):
    def setUp(self):
        asia = continent("AS", "Asia")
        self.iraq = country(asia, "IQ", "Iraq")
        self.jordan = country(asia, "JO", "Jordan")

    def test_nested_divisions_of_any_depth(self):
        level1 = division(self.iraq, "l1", "Level 1")
        level2 = division(self.iraq, "l2", "Level 2", parent=level1)
        level3 = division(self.iraq, "l3", "Level 3", parent=level2)
        level4 = division(self.iraq, "l4", "Level 4", parent=level3)
        self.assertEqual(level4.parent.parent.parent, level1)
        self.assertIn(level2, level1.children.all())

    def test_single_level_country_is_valid(self):
        amman = division(self.jordan, "amman", "Amman")
        amman.full_clean()
        self.assertFalse(amman.children.exists())

    def test_top_level_code_unique_per_country(self):
        division(self.iraq, "baghdad", "Baghdad")
        division(self.jordan, "baghdad", "Other")
        duplicate(self, lambda: division(self.iraq, "baghdad", "Baghdad again"))

    def test_child_code_unique_per_parent_only(self):
        baghdad = division(self.iraq, "baghdad", "Baghdad")
        basra = division(self.iraq, "basra", "Basra")
        division(self.iraq, "karkh", "Karkh", parent=baghdad)
        division(self.iraq, "karkh", "Also Karkh", parent=basra)
        duplicate(self, lambda: division(self.iraq, "karkh", "Karkh again", parent=baghdad))

    def test_cannot_be_its_own_parent(self):
        node = division(self.iraq, "self", "Self")
        node.parent = node
        with self.assertRaises(ValidationError):
            node.full_clean()
        duplicate(self, lambda: AdministrativeDivision.objects.filter(pk=node.pk).update(parent=node))

    def test_cannot_create_a_cycle(self):
        a = division(self.iraq, "cycle-a", "A")
        b = division(self.iraq, "cycle-b", "B", parent=a)
        a.parent = b
        with self.assertRaises(ValidationError):
            a.full_clean()

    def test_parent_must_belong_to_the_same_country(self):
        parent = division(self.iraq, "iraq-parent", "Iraq parent")
        child = AdministrativeDivision(country=self.jordan, parent=parent, code="mismatch", **names("Mismatch"))
        with self.assertRaises(ValidationError):
            child.full_clean()


class CountryAdministrativeLevelTests(TestCase):
    def setUp(self):
        asia, europe = continent("AS", "Asia"), continent("EU", "Europe")
        self.iraq = country(asia, "IQ", "Iraq")
        self.germany = country(europe, "DE", "Germany")
        self.asia = asia
        self.governorate = division_type("governorate", "Governorate")
        self.district = division_type("iraq-district", "District")
        self.subdistrict = division_type("subdistrict", "Subdistrict")
        self.state = division_type("state", "State")
        self.regierungsbezirk = division_type("regierungsbezirk", "Regierungsbezirk")
        self.de_district = division_type("de-district", "District (DE)")
        for depth, kind in enumerate([self.governorate, self.district, self.subdistrict]):
            CountryAdministrativeLevel.objects.create(country=self.iraq, depth=depth, division_type=kind)
        for depth, kind in enumerate([self.state, self.regierungsbezirk, self.de_district]):
            CountryAdministrativeLevel.objects.create(country=self.germany, depth=depth, division_type=kind)

    @staticmethod
    def create(of, code, kind=None, parent=None):
        node = AdministrativeDivision(country=of, parent=parent, division_type=kind, code=code, **names(code))
        node.full_clean()
        node.save()
        return node

    def test_declared_type_at_each_depth_is_accepted(self):
        baghdad = self.create(self.iraq, "baghdad", self.governorate)
        karkh = self.create(self.iraq, "karkh", self.district, parent=baghdad)
        self.create(self.iraq, "mansour", self.subdistrict, parent=karkh)
        bavaria = self.create(self.germany, "bavaria", self.state)
        self.create(self.germany, "oberbayern", self.regierungsbezirk, parent=bavaria)

    def test_wrong_type_at_top_level_is_rejected(self):
        with self.assertRaises(ValidationError):
            self.create(self.iraq, "wrong-top", self.district)

    def test_skipping_a_level_is_rejected(self):
        baghdad = self.create(self.iraq, "baghdad", self.governorate)
        with self.assertRaises(ValidationError):
            self.create(self.iraq, "skip", self.subdistrict, parent=baghdad)

    def test_another_countrys_type_is_rejected(self):
        with self.assertRaises(ValidationError):
            self.create(self.iraq, "borrowed", self.state)

    def test_missing_type_is_rejected_once_levels_are_declared(self):
        with self.assertRaises(ValidationError):
            self.create(self.iraq, "blank-type")

    def test_country_without_declared_levels_is_unconstrained(self):
        self.create(country(self.asia, "JO", "Jordan"), "amman")

    def test_one_type_per_depth_and_one_depth_per_type(self):
        duplicate(self, lambda: CountryAdministrativeLevel.objects.create(country=self.iraq, depth=0, division_type=self.subdistrict))
        duplicate(self, lambda: CountryAdministrativeLevel.objects.create(country=self.iraq, depth=3, division_type=self.governorate))

    def test_a_type_may_serve_several_countries(self):
        shared = division_type("shared-province", "Province")
        CountryAdministrativeLevel.objects.create(country=self.iraq, depth=5, division_type=shared)
        level = CountryAdministrativeLevel.objects.create(
            country=country(self.asia, "LB", "Lebanon"), depth=0, division_type=shared
        )
        self.assertEqual(level.division_type, shared)

    def test_upsert_runs_the_same_checks(self):
        with self.assertRaises(ValidationError):
            upsert_administrative_division(
                country=self.iraq, code="bad", name_ar="خطأ", name_en="Bad", division_type=self.district
            )
        node, created = upsert_administrative_division(
            country=self.iraq, code="baghdad", name_ar="بغداد", name_en="Baghdad", division_type=self.governorate
        )
        again, created_again = upsert_administrative_division(
            country=self.iraq, code="baghdad", name_ar="بغداد", name_en="Baghdad City", division_type=self.governorate
        )
        self.assertEqual((created, created_again, again.pk, again.name_en), (True, False, node.pk, "Baghdad City"))


class LocalityTests(TestCase):
    def setUp(self):
        self.baghdad = division(country(continent("AS", "Asia"), "IQ", "Iraq"), "baghdad", "Baghdad")

    def test_create_locality(self):
        self.assertEqual(locality(self.baghdad, "area-1", "Area 1").administrative_division, self.baghdad)

    def test_code_unique_per_division(self):
        locality(self.baghdad, "area-1", "Area 1")
        duplicate(self, lambda: locality(self.baghdad, "area-1", "Duplicate"))


class HierarchyConsistencyTests(TestCase):
    def setUp(self):
        asia = continent("AS", "Asia")
        self.iraq = country(asia, "IQ", "Iraq")
        self.jordan = country(asia, "JO", "Jordan")
        self.baghdad = division(self.iraq, "baghdad", "Baghdad")
        self.basra = division(self.iraq, "basra", "Basra")
        self.karkh = division(self.iraq, "karkh", "Karkh", parent=self.baghdad)
        self.locality = locality(self.karkh, "area-1", "Area 1")

    def test_consistent_and_partial_selections_pass(self):
        validate_hierarchy_consistency(country=self.iraq, administrative_division=self.karkh, locality=self.locality)
        validate_hierarchy_consistency(country=self.iraq)
        validate_hierarchy_consistency(administrative_division=self.baghdad)

    def test_mismatches_are_rejected(self):
        for selection in (
            {"country": self.jordan, "administrative_division": self.baghdad},
            {"administrative_division": self.basra, "locality": self.locality},
            {"country": self.jordan, "locality": self.locality},
        ):
            with self.subTest(selection=selection), self.assertRaises(ValidationError):
                validate_hierarchy_consistency(**selection)
