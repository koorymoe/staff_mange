from django.db import connection
from django.test import TestCase
from django.test.utils import CaptureQueriesContext
from drf_spectacular.generators import SchemaGenerator
from rest_framework.test import APIClient
from rest_framework_simplejwt.tokens import RefreshToken

from apps.accounts.models import User
from apps.accounts.services.account import create_account

from .helpers import continent, country, division, locality

BASE = "/api/geo"


def jwt_client(user):
    client = APIClient()
    client.credentials(HTTP_AUTHORIZATION=f"Bearer {RefreshToken.for_user(user).access_token}")
    return client


class GeoApiTestCase(TestCase):
    @classmethod
    def setUpTestData(cls):
        cls.asia = continent("AS", "Asia")
        europe = continent("EU", "Europe")
        cls.iraq = country(cls.asia, "IQ", "Iraq")
        country(cls.asia, "JO", "Jordan")
        country(europe, "DE", "Germany")
        cls.baghdad = division(cls.iraq, "baghdad", "Baghdad")
        cls.basra = division(cls.iraq, "basra", "Basra")
        cls.karkh = division(cls.iraq, "karkh", "Karkh", parent=cls.baghdad)
        locality(cls.karkh, "area-1", "Area 1")
        cls.user = create_account(username="geo.reader")

    def setUp(self):
        self.client = jwt_client(self.user)

    def codes(self, path):
        response = self.client.get(f"{BASE}{path}")
        self.assertEqual(response.status_code, 200, response.data)
        return [row["code"] for row in response.data]


class AccessTests(GeoApiTestCase):
    def test_anonymous_is_rejected(self):
        self.assertEqual(APIClient().get(f"{BASE}/continents/").status_code, 401)

    def test_any_signed_in_account_can_read(self):
        for path in (
            "/continents/",
            "/countries/",
            "/division-types/",
            f"/administrative-divisions/?country={self.iraq.pk}",
            f"/localities/?administrative_division={self.karkh.pk}",
        ):
            with self.subTest(path=path):
                self.assertEqual(self.client.get(f"{BASE}{path}").status_code, 200)

    def test_there_are_no_write_routes(self):
        admin = jwt_client(User.objects.create_superuser(username="geo.root", password="Asbat-Admin-2026"))
        self.assertEqual(admin.post(f"{BASE}/countries/", {"code": "EG"}, format="json").status_code, 405)
        self.assertEqual(admin.patch(f"{BASE}/countries/{self.iraq.pk}/", {"code": "XX"}, format="json").status_code, 405)
        self.assertEqual(admin.delete(f"{BASE}/countries/{self.iraq.pk}/").status_code, 405)


class CascadingTests(GeoApiTestCase):
    def test_countries_by_continent(self):
        self.assertEqual(set(self.codes(f"/countries/?continent={self.asia.pk}")), {"IQ", "JO"})

    def test_divisions_by_country_are_top_level_only(self):
        self.assertEqual(set(self.codes(f"/administrative-divisions/?country={self.iraq.pk}")), {"baghdad", "basra"})

    def test_divisions_by_parent(self):
        self.assertEqual(self.codes(f"/administrative-divisions/?parent={self.baghdad.pk}"), ["karkh"])

    def test_unscoped_division_list_is_empty(self):
        self.assertEqual(self.codes("/administrative-divisions/"), [])

    def test_a_division_is_retrievable_by_id_and_its_parents_can_be_walked(self):
        chain, current = [], self.karkh.pk
        while current is not None:
            response = self.client.get(f"{BASE}/administrative-divisions/{current}/")
            self.assertEqual(response.status_code, 200, response.data)
            chain.insert(0, response.data["id"])
            current = response.data["parent"]
        self.assertEqual(chain, [self.baghdad.pk, self.karkh.pk])

    def test_has_children(self):
        rows = self.client.get(f"{BASE}/administrative-divisions/?country={self.iraq.pk}").data
        self.assertEqual({row["code"]: row["has_children"] for row in rows}, {"baghdad": True, "basra": False})
        self.assertFalse(self.client.get(f"{BASE}/administrative-divisions/{self.karkh.pk}/").data["has_children"])

    def test_has_children_needs_no_query_per_row(self):
        def queries():
            with CaptureQueriesContext(connection) as captured:
                self.client.get(f"{BASE}/administrative-divisions/?country={self.iraq.pk}")
            return len(captured)

        before = queries()
        for index in range(5):
            division(self.iraq, f"extra-{index}", f"Extra {index}")
        self.assertEqual(queries(), before)

    def test_localities_by_division(self):
        self.assertEqual(self.codes(f"/localities/?administrative_division={self.karkh.pk}"), ["area-1"])
        self.assertEqual(self.codes(f"/localities/?administrative_division={self.basra.pk}"), [])

    def test_rows_carry_both_names(self):
        row = self.client.get(f"{BASE}/countries/{self.iraq.pk}/").data
        self.assertLessEqual({"name_ar", "name_en", "code", "continent"}, set(row))


class FilterValueTests(GeoApiTestCase):
    def filters(self):
        return [
            ("/countries/", "continent", self.asia.pk),
            ("/administrative-divisions/", "country", self.iraq.pk),
            ("/administrative-divisions/", "parent", self.baghdad.pk),
            ("/localities/", "administrative_division", self.karkh.pk),
        ]

    def test_non_numeric_filter_is_a_bad_request(self):
        for path, name, _ in self.filters():
            for value in ("abc", "1.5", "-1", "1;DROP"):
                with self.subTest(filter=name, value=value):
                    response = self.client.get(f"{BASE}{path}", {name: value})
                    self.assertEqual(response.status_code, 400)
                    self.assertIn(name, response.json())

    def test_valid_ids_still_filter(self):
        expected = {
            "continent": {"IQ", "JO"},
            "country": {"baghdad", "basra"},
            "parent": {"karkh"},
            "administrative_division": {"area-1"},
        }
        for path, name, value in self.filters():
            with self.subTest(filter=name):
                self.assertEqual(set(self.codes(f"{path}?{name}={value}")), expected[name])

    def test_unknown_ids_still_return_an_empty_list(self):
        for path, name, _ in self.filters():
            with self.subTest(filter=name):
                self.assertEqual(self.codes(f"{path}?{name}=999999"), [])

    def test_parent_still_wins_over_country(self):
        self.assertEqual(self.codes(f"/administrative-divisions/?country=999999&parent={self.baghdad.pk}"), ["karkh"])


class SchemaTests(TestCase):
    def test_list_filters_are_documented(self):
        paths = SchemaGenerator().get_schema(request=None, public=True)["paths"]
        expected = {
            "/api/geo/countries/": {"continent"},
            "/api/geo/administrative-divisions/": {"country", "parent"},
            "/api/geo/localities/": {"administrative_division"},
        }
        for path, params in expected.items():
            with self.subTest(path=path):
                documented = {param["name"] for param in paths[path]["get"].get("parameters", [])}
                self.assertTrue(params <= documented)
                self.assertIn("400", paths[path]["get"]["responses"])
