from django.test import TestCase
from django.urls import reverse

from apps.accounts.models import User
from apps.geo.models import AdministrativeDivision, CountryAdministrativeLevel

from .helpers import continent, country, division, division_type, locality

MODELS = ("continent", "country", "administrativedivisiontype", "countryadministrativelevel", "administrativedivision", "locality")


class GeoAdminTests(TestCase):
    def setUp(self):
        self.client.force_login(User.objects.create_superuser(username="root", password="Asbat-Admin-2026"))
        self.iraq = country(continent("AS", "Asia"), "IQ", "Iraq")
        self.governorate = division_type("governorate", "Governorate")
        CountryAdministrativeLevel.objects.create(country=self.iraq, depth=0, division_type=self.governorate)
        locality(division(self.iraq, "baghdad", "Baghdad", kind=self.governorate), "area-1", "Area 1")

    def test_pages_render(self):
        for model in MODELS:
            with self.subTest(model=model):
                self.assertEqual(self.client.get(reverse(f"admin:geo_{model}_changelist")).status_code, 200)
                self.assertEqual(self.client.get(reverse(f"admin:geo_{model}_add")).status_code, 200)

    def test_admin_form_enforces_the_declared_level(self):
        url = reverse("admin:geo_administrativedivision_add")
        data = {"country": self.iraq.pk, "code": "basra", "name_ar": "البصرة", "name_en": "Basra", "is_active": "on"}
        self.assertEqual(self.client.post(url, data).status_code, 200)
        self.assertFalse(AdministrativeDivision.objects.filter(code="basra").exists())

        self.assertEqual(self.client.post(url, {**data, "division_type": self.governorate.pk}).status_code, 302)
        self.assertTrue(AdministrativeDivision.objects.filter(code="basra").exists())
