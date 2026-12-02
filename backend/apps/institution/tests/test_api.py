from datetime import date

from django.db import connection
from django.test import TestCase
from django.test.utils import CaptureQueriesContext
from drf_spectacular.generators import SchemaGenerator
from rest_framework.test import APIClient

from apps.accounts.models import User
from apps.accounts.services.account import create_account
from apps.accounts.tokens import refresh_token_for
from apps.institution.models import InstitutionAlias
from apps.institution.services import appoint_institution_leader

from .helpers import geo_tree, institution, institution_type, position

BASE = "/api/institutions"


def jwt_client(user):
    client = APIClient()
    client.credentials(HTTP_AUTHORIZATION=f"Bearer {refresh_token_for(user).access_token}")
    return client


class InstitutionApiTestCase(TestCase):
    @classmethod
    def setUpTestData(cls):
        cls.geo = geo_tree()
        cls.university = institution_type()
        cls.institute = institution_type(code="institute", name_ar="معهد", name_en="Institute")
        cls.baghdad = institution(
            cls.university,
            established_year=1957,
            country=cls.geo["iraq"],
            administrative_division=cls.geo["karkh"],
            locality=cls.geo["area"],
        )
        InstitutionAlias.objects.create(institution=cls.baghdad, alias="جامعه بغداد")
        InstitutionAlias.objects.create(institution=cls.baghdad, alias="UoB")
        cls.technical = institution(cls.institute, name_ar="معهد تقني", name_en="Technical Institute")
        cls.closed = institution(
            cls.university, name_ar="جامعة مغلقة", name_en="Closed University", country=cls.geo["jordan"], is_active=False
        )
        cls.president = position()
        appoint_institution_leader(
            institution=cls.baghdad, position=cls.president, start_date=date(2020, 1, 1), full_name_en="President A"
        )
        appoint_institution_leader(
            institution=cls.baghdad, position=cls.president, start_date=date(2024, 1, 1), full_name_ar="الرئيس ب"
        )
        cls.user = create_account(username="institution.reader")

    def setUp(self):
        self.client = jwt_client(self.user)

    def get(self, path, **params):
        return self.client.get(f"{BASE}{path}", params)

    def names(self, **params):
        response = self.get("/", **params)
        self.assertEqual(response.status_code, 200, response.data)
        return {row["name_en"] for row in response.data["results"]}


class AccessTests(InstitutionApiTestCase):
    def test_anonymous_is_rejected(self):
        for path in ("/", f"/{self.baghdad.pk}/", "/types/", "/leadership-positions/"):
            with self.subTest(path=path):
                self.assertEqual(APIClient().get(f"{BASE}{path}").status_code, 401)

    def test_any_signed_in_account_can_read(self):
        for path in (
            "/",
            f"/{self.baghdad.pk}/",
            f"/{self.baghdad.pk}/current-leadership/",
            f"/{self.baghdad.pk}/leadership-history/",
            "/types/",
            f"/types/{self.university.pk}/",
            "/leadership-positions/",
            f"/leadership-positions/{self.president.pk}/",
        ):
            with self.subTest(path=path):
                self.assertEqual(self.get(path).status_code, 200)

    def test_every_write_is_refused(self):
        admin = jwt_client(User.objects.create_superuser(username="institution.root", password="Asbat-Admin-2026"))
        detail = f"{BASE}/{self.baghdad.pk}/"
        for method, path in (
            ("post", f"{BASE}/"),
            ("put", detail),
            ("patch", detail),
            ("delete", detail),
            ("post", f"{BASE}/types/"),
            ("post", f"{BASE}/leadership-positions/"),
            ("post", f"{detail}current-leadership/"),
        ):
            with self.subTest(method=method, path=path):
                self.assertEqual(getattr(admin, method)(path, {}, format="json").status_code, 405)


class ResponseTests(InstitutionApiTestCase):
    def test_detail_carries_type_location_aliases_and_current_leadership(self):
        data = self.get(f"/{self.baghdad.pk}/").data
        self.assertEqual(data["institution_type"]["code"], "university")
        self.assertEqual(data["established_year"], 1957)
        self.assertEqual(data["country"], {"id": self.geo["iraq"].pk, "code": "IQ", "name_ar": "العراق", "name_en": "Iraq"})
        self.assertEqual(data["administrative_division"]["parent"], self.geo["baghdad"].pk)
        self.assertEqual(data["locality"]["code"], "area-1")
        self.assertEqual({alias["alias"] for alias in data["aliases"]}, {"جامعه بغداد", "UoB"})
        self.assertEqual([term["full_name_ar"] for term in data["current_leadership"]], ["الرئيس ب"])
        self.assertTrue(data["current_leadership"][0]["is_current"])

    def test_current_leadership_and_history(self):
        current = self.get(f"/{self.baghdad.pk}/current-leadership/").data
        self.assertEqual([term["full_name_ar"] for term in current], ["الرئيس ب"])
        history = self.get(f"/{self.baghdad.pk}/leadership-history/").data
        self.assertEqual([(term["full_name_en"], term["is_current"]) for term in history], [("", True), ("President A", False)])
        self.assertEqual(history[1]["end_date"], "2023-12-31")
        self.assertEqual(history[1]["position"]["code"], "president")

    def test_types_and_positions(self):
        self.assertEqual({row["code"] for row in self.get("/types/").data}, {"university", "institute"})
        self.assertEqual([row["code"] for row in self.get("/leadership-positions/").data], ["president"])

    def test_unknown_or_malformed_ids_are_not_found(self):
        for path in ("/999999/", "/abc/", "/999999/current-leadership/"):
            with self.subTest(path=path):
                self.assertEqual(self.get(path).status_code, 404)


class SearchAndFilterTests(InstitutionApiTestCase):
    def test_search_by_arabic_english_and_alias(self):
        self.assertEqual(self.names(search="بغداد"), {"University of Baghdad"})
        self.assertEqual(self.names(search="baghdad"), {"University of Baghdad"})
        self.assertEqual(self.names(search="UoB"), {"University of Baghdad"})
        self.assertEqual(self.names(search="جامعه"), {"University of Baghdad"})
        self.assertEqual(self.names(search="nowhere"), set())

    def test_an_institution_matching_twice_is_listed_once(self):
        response = self.get("/", search="University of Baghdad")
        self.assertEqual(response.data["count"], 1)

    def test_filters(self):
        self.assertEqual(self.names(institution_type=self.institute.pk), {"Technical Institute"})
        self.assertEqual(self.names(country=self.geo["iraq"].pk), {"University of Baghdad"})
        self.assertEqual(self.names(is_active="false"), {"Closed University"})
        self.assertEqual(len(self.names(is_active="true")), 2)
        self.assertEqual(len(self.names()), 3)

    def test_unknown_ids_return_an_empty_page(self):
        for name in ("institution_type", "country"):
            with self.subTest(filter=name):
                self.assertEqual(self.names(**{name: 999999}), set())

    def test_malformed_filters_are_bad_requests(self):
        for name, value in (
            ("institution_type", "abc"),
            ("country", "abc"),
            ("country", "1.5"),
            ("institution_type", "-1"),
            ("is_active", "maybe"),
        ):
            with self.subTest(filter=name, value=value):
                response = self.get("/", **{name: value})
                self.assertEqual(response.status_code, 400)
                self.assertIn(name, response.json())


class PaginationTests(InstitutionApiTestCase):
    @classmethod
    def setUpTestData(cls):
        super().setUpTestData()
        for index in range(22):
            institution(cls.university, name_ar=f"جامعة الصفحات {index:02}", name_en=f"Paging University {index:02}")

    def test_default_page_is_twenty(self):
        data = self.get("/").data
        self.assertEqual((data["count"], len(data["results"])), (25, 20))
        self.assertIsNotNone(data["next"])
        self.assertEqual(len(self.get("/", page=2).data["results"]), 5)

    def test_page_size_is_capped_at_one_hundred(self):
        self.assertEqual(len(self.get("/", page_size=5).data["results"]), 5)
        self.assertEqual(len(self.get("/", page_size=500).data["results"]), 25)

    def test_search_results_are_paginated(self):
        data = self.get("/", search="Paging", page_size=10).data
        self.assertEqual((data["count"], len(data["results"])), (22, 10))

    def test_detail_and_leadership_are_not_paginated(self):
        self.assertNotIn("results", self.get(f"/{self.baghdad.pk}/").data)
        self.assertIsInstance(self.get(f"/{self.baghdad.pk}/leadership-history/").data, list)
        self.assertIsInstance(self.get("/types/").data, list)


class QueryCountTests(InstitutionApiTestCase):
    def queries(self, path, **params):
        with CaptureQueriesContext(connection) as captured:
            self.assertEqual(self.get(path, **params).status_code, 200)
        return len(captured)

    def test_list_does_not_query_per_institution(self):
        before = self.queries("/")
        for index in range(6):
            record = institution(
                self.university,
                name_ar=f"مؤسسة {index}",
                name_en=f"Institution {index}",
                country=self.geo["iraq"],
                administrative_division=self.geo["karkh"],
                locality=self.geo["area"],
            )
            InstitutionAlias.objects.create(institution=record, alias=f"alias {index}")
            appoint_institution_leader(
                institution=record, position=self.president, start_date=date(2022, 1, 1), full_name_en=f"Head {index}"
            )
        self.assertEqual(self.queries("/"), before)
        self.assertEqual(self.queries("/", search="Institution"), self.queries("/", search="Baghdad"))


class SchemaTests(TestCase):
    def test_paths_filters_and_errors_are_documented(self):
        paths = SchemaGenerator().get_schema(request=None, public=True)["paths"]
        institution_paths = {path: ops for path, ops in paths.items() if path.startswith("/api/institutions/")}
        self.assertEqual(
            set(institution_paths),
            {
                "/api/institutions/",
                "/api/institutions/{id}/",
                "/api/institutions/{id}/current-leadership/",
                "/api/institutions/{id}/leadership-history/",
                "/api/institutions/types/",
                "/api/institutions/types/{id}/",
                "/api/institutions/leadership-positions/",
                "/api/institutions/leadership-positions/{id}/",
                "/api/institutions/choices/",
                "/api/institutions/manage/",
                "/api/institutions/manage/{id}/",
                "/api/institutions/manage/access/",
                "/api/institutions/manage/{id}/aliases/",
                "/api/institutions/manage/{id}/aliases/{alias_id}/",
                "/api/institutions/study-sites/",
            },
        )
        # --- القراءة عامة؛ الكتابة فقط في مسارات الإدارة المحمية بالصلاحية ---
        writable = {path for path, ops in institution_paths.items() if set(ops) - {"parameters", "get"}}
        self.assertEqual(writable, {"/api/institutions/manage/", "/api/institutions/manage/{id}/",
                                    "/api/institutions/manage/{id}/aliases/", "/api/institutions/manage/{id}/aliases/{alias_id}/"})
        listing = institution_paths["/api/institutions/"]["get"]
        self.assertLessEqual(
            {"search", "institution_type", "country", "is_active", "page", "page_size"},
            {param["name"] for param in listing["parameters"]},
        )
        self.assertIn("400", listing["responses"])
