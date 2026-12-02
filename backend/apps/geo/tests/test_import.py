import json
from io import StringIO
from pathlib import Path

from django.core.management import CommandError, call_command
from django.db.models import Count
from django.test import TestCase

from apps.geo.models import (
    AdministrativeDivision,
    AdministrativeDivisionType,
    Continent,
    Country,
    CountryAdministrativeLevel,
    Locality,
)

from .helpers import division

DATA_DIR = Path(__file__).resolve().parents[1] / "data" / "iraq"


def import_iraq():
    call_command("import_geo_dataset", "iraq", stdout=StringIO())


class IraqDatasetImportTests(TestCase):
    @classmethod
    def setUpTestData(cls):
        cls.manifest = json.loads((DATA_DIR / "manifest.json").read_text(encoding="utf-8"))
        import_iraq()
        cls.iraq = Country.objects.get(code=cls.manifest["country_code"])

    def divisions(self, **filters):
        return AdministrativeDivision.objects.filter(country=self.iraq, **filters)

    def test_continent_and_country(self):
        self.assertEqual((self.iraq.name_ar, self.iraq.name_en), ("العراق", "Iraq"))
        self.assertEqual(self.iraq.continent, Continent.objects.get(code="AS"))

    def test_levels_match_the_manifest(self):
        levels = dict(CountryAdministrativeLevel.objects.filter(country=self.iraq).values_list("depth", "division_type__code"))
        self.assertEqual(levels, {level["depth"]: level["type_code"] for level in self.manifest["levels"]})
        self.assertEqual(levels, {0: "governorate", 1: "district", 2: "subdistrict"})

    def test_counts_match_the_manifest(self):
        counts = self.manifest["counts"]
        self.assertEqual(self.divisions(parent__isnull=True).count(), counts["governorates"])
        self.assertEqual(self.divisions(parent__isnull=False, parent__parent__isnull=True).count(), counts["districts"])
        self.assertEqual(self.divisions(parent__parent__isnull=False).count(), counts["subdistricts"])
        self.assertEqual(Locality.objects.count(), counts["localities"])
        self.assertFalse(self.manifest["localities_imported"])

    def test_hierarchy_is_well_formed(self):
        for district in self.divisions(parent__isnull=False, parent__parent__isnull=True).select_related("parent"):
            self.assertEqual(district.parent.country_id, self.iraq.pk)
        for subdistrict in self.divisions(parent__parent__isnull=False).select_related("parent__parent"):
            self.assertIsNone(subdistrict.parent.parent.parent_id)

    def test_known_baghdad_hierarchy(self):
        baghdad = self.divisions().get(code="IQG08")
        kadhmiyah = self.divisions().get(code="IQG08Q02")
        abu_ghraib = self.divisions().get(code="IQG08Q02N02")
        self.assertEqual((baghdad.name_ar, baghdad.name_en), ("بغداد", "Baghdad"))
        self.assertEqual((kadhmiyah.name_en, kadhmiyah.parent), ("Al-Kadhmiyah", baghdad))
        self.assertEqual((abu_ghraib.name_en, abu_ghraib.parent), ("Abu Ghraib", kadhmiyah))

    def test_no_cross_country_relationships(self):
        jordan = Country.objects.create(continent=self.iraq.continent, code="JO", name_ar="الأردن", name_en="Jordan")
        division(jordan, "amman", "Amman")
        self.assertFalse(self.divisions(parent__isnull=False).exclude(parent__country=self.iraq).exists())
        self.assertEqual(AdministrativeDivision.objects.filter(country=jordan).count(), 1)

    def test_rerunning_is_idempotent(self):
        def snapshot():
            return [
                model.objects.count()
                for model in (Continent, Country, AdministrativeDivisionType, CountryAdministrativeLevel, AdministrativeDivision)
            ]

        before = snapshot()
        import_iraq()
        self.assertEqual(snapshot(), before)
        duplicates = self.divisions().values("parent", "code").annotate(n=Count("id")).filter(n__gt=1)
        self.assertFalse(duplicates.exists())

    def test_manifest_keeps_source_and_license(self):
        source = self.manifest["source"]
        self.assertIn("humdata.org", source["dataset_url"])
        self.assertEqual(source["dataset_version"], "v01")
        self.assertIn("CC BY-IGO", source["license"])
        self.assertEqual(len(source["sha256_of_source_xlsx"]), 64)


class ImportFailureTests(TestCase):
    def test_unknown_country_directory_fails(self):
        with self.assertRaises(CommandError):
            call_command("import_geo_dataset", "atlantis", stdout=StringIO())
        self.assertFalse(Country.objects.exists())
