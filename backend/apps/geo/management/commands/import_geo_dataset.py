import csv
import json
from pathlib import Path

from django.core.exceptions import ValidationError
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from ...models import AdministrativeDivisionType, Continent, Country, CountryAdministrativeLevel
from ...services import upsert_administrative_division

DATA_ROOT = Path(__file__).resolve().parents[2] / "data"


class Command(BaseCommand):
    help = "Imports a country's Geo dataset from apps/geo/data/<country>/. Safe to re-run."

    def add_arguments(self, parser):
        parser.add_argument("country", help="Data directory under apps/geo/data/, e.g. iraq.")

    def handle(self, *args, **options):
        country_dir = DATA_ROOT / options["country"]
        manifest_path = country_dir / "manifest.json"
        if not manifest_path.exists():
            raise CommandError(f"No manifest.json found at {manifest_path}")
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))

        try:
            with transaction.atomic():
                self.import_manifest(manifest, country_dir)
        except ValidationError as error:
            raise CommandError(f"Dataset rejected: {error.messages}") from error
        self.stdout.write(self.style.SUCCESS(f"Import of '{options['country']}' complete."))

    def import_manifest(self, manifest, country_dir):
        continent, created = Continent.objects.get_or_create(
            code=manifest["continent_code"],
            defaults={"name_ar": manifest["continent_name_ar"], "name_en": manifest["continent_name_en"]},
        )
        self.report(f"Continent {continent.code}", created)

        country, created = Country.objects.get_or_create(
            code=manifest["country_code"],
            defaults={
                "continent": continent,
                "name_ar": manifest["country_name_ar"],
                "name_en": manifest["country_name_en"],
            },
        )
        self.report(f"Country {country.code}", created)

        files = {}
        for level in manifest["levels"]:
            division_type, created = AdministrativeDivisionType.objects.get_or_create(
                code=level["type_code"],
                defaults={"name_ar": level["type_name_ar"], "name_en": level["type_name_en"]},
            )
            self.report(f"Type {division_type.code}", created)
            _, created = CountryAdministrativeLevel.objects.get_or_create(
                country=country, depth=level["depth"], defaults={"division_type": division_type}
            )
            self.report(f"Level {level['depth']} = {division_type.code}", created)
            files[level["depth"]] = (division_type, level["file"])

        parents = {}
        for depth in sorted(files):
            division_type, filename = files[depth]
            rows = self.read_csv(country_dir / filename)
            divisions, created_count = {}, 0
            for row in rows:
                parent = None
                if depth > 0:
                    parent = parents.get(row["parent_code"])
                    if parent is None:
                        raise CommandError(
                            f"{filename}: row {row['code']!r} references parent_code {row['parent_code']!r}, "
                            "which is not in the previous level."
                        )
                division, created = upsert_administrative_division(
                    country=country,
                    parent=parent,
                    code=row["code"],
                    name_ar=row["name_ar"],
                    name_en=row["name_en"],
                    division_type=division_type,
                )
                divisions[division.code] = division
                created_count += created
            parents = divisions
            self.stdout.write(
                f"Depth {depth} ({filename}): {len(rows)} rows, {created_count} created, "
                f"{len(rows) - created_count} updated"
            )

    def report(self, label, created):
        self.stdout.write(f"{label}: {'created' if created else 'already existed'}")

    @staticmethod
    def read_csv(path):
        if not path.exists():
            raise CommandError(f"Expected data file not found: {path}")
        with path.open(encoding="utf-8", newline="") as file:
            return list(csv.DictReader(file))
