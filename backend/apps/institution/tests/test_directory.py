"""Stage C: منع التكرار، الأسماء البديلة، التصفية، المؤسسات حسب محافظة الدراسة، والصلاحيات كما هي."""

from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.authorization import services as authz
from apps.geo.tests.helpers import continent, country, division, division_type
from apps.institution import directory
from apps.institution.models import Institution, InstitutionAlias, InstitutionType
from apps.institution.normalize import normalize, similar
from core.system_actor import system_actor

BASE = "/api/institutions/"
SETUP = system_actor("institution directory tests")


def client_for(user):
    client = APIClient()
    client.force_authenticate(user)
    return client


class Fixture(TestCase):
    def setUp(self):
        self.root = create_account(username="dir.root", is_staff=True, is_superuser=True, actor=SETUP)
        self.reader = create_account(username="dir.reader")
        self.manager = create_account(username="dir.manager")
        permission = authz.create_permission(actor=SETUP, code="institution.manage_institutions", name_en="manage")
        role = authz.create_role(actor=SETUP, code="inst-managers", name_en="managers")
        authz.grant_role_permission(actor=SETUP, role=role, permission=permission)
        authz.assign_role(actor=SETUP, profile=self.manager.profile, role=role,
                          scope=authz.get_or_create_scope(actor=SETUP, scope_type="GLOBAL")[0])
        iraq = country(continent("AS", "آسيا"), "IQ", "العراق")
        gov, dist = division_type("governorate", "محافظة"), division_type("district", "قضاء")
        self.baghdad = division(iraq, "IQG08", "بغداد", kind=gov)
        self.karkh = division(iraq, "IQG08Q01", "الكرخ", parent=self.baghdad, kind=dist)
        self.basra = division(iraq, "IQG02", "البصرة", kind=gov)
        self.najaf = division(iraq, "IQG04", "النجف", kind=gov)
        self.uni_type = InstitutionType.objects.create(code="university", name_ar="جامعة", name_en="University")
        self.college_type = InstitutionType.objects.create(code="college", name_ar="كلية", name_en="College")
        self.ministry_type = InstitutionType.objects.create(code="ministry", name_ar="وزارة", name_en="Ministry")
        self.api = client_for(self.root)

    def make(self, name, kind, parent=None, place=None, active=True):
        return Institution.objects.create(institution_type=kind, name_ar=name, name_en=name, parent=parent,
                                          administrative_division=place, country=place.country if place else None, is_active=active)


class NormalizeTests(TestCase):
    def test_exact_normalization_keeps_words(self):
        self.assertEqual(normalize("جامعة  البصرة"), normalize("جامعه البصره"))
        self.assertEqual(normalize("إدارة الأحوال"), normalize("اداره الاحوال"))
        self.assertNotEqual(normalize("جامعة البصرة"), normalize("جامعة بصرة"))

    def test_similarity_is_only_a_hint(self):
        self.assertTrue(similar("جامعة البصرة", "جامعة بصرة"))
        self.assertFalse(similar("جامعة بغداد", "جامعة البصرة"))


class DuplicateTests(Fixture):
    def add(self, name, parent=None, **extra):
        return self.api.post(BASE + "manage/", {"name_ar": name, "type": self.uni_type.pk, "parent": parent, **extra}, format="json")

    def test_exact_duplicate_rejected_even_with_confirm(self):
        self.assertEqual(self.add("جامعة البصرة").status_code, 201)
        for name in ("جامعة البصرة", "جامعه البصره", "  جامعة   البصرة "):
            with self.subTest(name=name):
                response = self.add(name, confirm_similar=True)
                self.assertEqual(response.status_code, 400)
                self.assertEqual(response.data["code"], ["duplicate"])
        self.assertEqual(Institution.objects.count(), 1)

    def test_alias_counts_as_exact(self):
        item = self.make("الجامعة التكنولوجية", self.uni_type)
        InstitutionAlias.objects.create(institution=item, alias="جامعة التكنولوجيا")
        self.assertEqual(self.add("جامعة التكنولوجيا", confirm_similar=True).data["code"], ["duplicate"])

    def test_similar_warns_then_saves_on_confirm_without_merging(self):
        self.add("جامعة البصرة")
        warned = self.add("جامعة بصرة")
        self.assertEqual((warned.status_code, warned.data["code"]), (400, ["similar"]))
        self.assertEqual(warned.data["matches"][0]["name_ar"], "جامعة البصرة")
        self.assertEqual(self.add("جامعة بصرة", confirm_similar=True).status_code, 201)
        self.assertEqual(Institution.objects.count(), 2)

    def test_same_name_allowed_under_different_parent(self):
        first = self.make("وزارة الأولى", self.ministry_type)
        second = self.make("وزارة الثانية", self.ministry_type)
        self.assertEqual(self.add("مديرية التخطيط", parent=first.pk).status_code, 201)
        self.assertEqual(self.add("مديرية التخطيط", parent=second.pk).status_code, 201)

    def test_rename_checked_and_aliases_managed(self):
        self.make("جامعة الكوفة", self.uni_type)
        other = self.make("جامعة الموصل", self.uni_type)
        self.assertEqual(self.api.patch(f"{BASE}manage/{other.pk}/", {"name_ar": "جامعه الكوفه"}, format="json").status_code, 400)
        added = self.api.post(f"{BASE}manage/{other.pk}/aliases/", {"alias": "Mosul University"}, format="json")
        self.assertEqual(added.status_code, 201, added.data)
        self.assertEqual(self.api.post(f"{BASE}manage/{other.pk}/aliases/", {"alias": "جامعة الكوفة"}, format="json").status_code, 400)
        self.assertEqual(self.api.delete(f"{BASE}manage/{other.pk}/aliases/{added.data['id']}/").status_code, 204)


class StudySiteTests(Fixture):
    def setUp(self):
        super().setUp()
        self.basra_uni = self.make("جامعة البصرة", self.uni_type, place=self.basra)
        self.baghdad_uni = self.make("جامعة بغداد", self.uni_type, place=self.karkh)
        self.make("كلية بغداد في البصرة", self.college_type, parent=self.baghdad_uni, place=self.basra)
        self.make("جامعة بلا موقع", self.uni_type)

    def sites(self, governorate, type_id=None):
        return self.api.get(BASE + "study-sites/", {"governorate": governorate.pk, "type": type_id or self.uni_type.pk})

    def test_headquarters_or_active_branch(self):
        names = {row["name_ar"] for row in self.sites(self.basra).data["results"]}
        self.assertEqual(names, {"جامعة البصرة", "جامعة بغداد"})
        via = next(row for row in self.sites(self.basra).data["results"] if row["name_ar"] == "جامعة بغداد")["via"]
        self.assertEqual(via[0]["name_ar"], "كلية بغداد في البصرة")
        self.assertEqual({row["name_ar"] for row in self.sites(self.baghdad).data["results"]}, {"جامعة بغداد"})
        self.assertEqual(self.sites(self.najaf).data["results"], [])

    def test_inactive_branch_or_university_excluded(self):
        Institution.objects.filter(name_ar="كلية بغداد في البصرة").update(is_active=False)
        self.assertEqual({row["name_ar"] for row in self.sites(self.basra).data["results"]}, {"جامعة البصرة"})
        Institution.objects.filter(pk=self.basra_uni.pk).update(is_active=False)
        self.assertEqual(self.sites(self.basra).data["results"], [])

    def test_backend_rule_matches_list(self):
        self.assertTrue(directory.matches_governorate(self.baghdad_uni.pk, self.basra.pk, [self.uni_type.pk]))
        self.assertFalse(directory.matches_governorate(self.basra_uni.pk, self.baghdad.pk, [self.uni_type.pk]))

    def test_requires_governorate_and_type(self):
        self.assertEqual(self.api.get(BASE + "study-sites/", {"type": self.uni_type.pk}).status_code, 400)
        self.assertEqual(self.api.get(BASE + "study-sites/", {"governorate": self.basra.pk}).status_code, 400)


class ChoicesAndFiltersTests(Fixture):
    def setUp(self):
        super().setUp()
        self.ministry = self.make("وزارة الداخلية", self.ministry_type)
        self.office = self.make("مديرية الأحوال المدنية", self.ministry_type, parent=self.ministry, place=self.basra)
        InstitutionAlias.objects.create(institution=self.office, alias="الجنسية")

    def test_choices_search_alias_type_and_inactive_parent(self):
        found = client_for(self.reader).get(BASE + "choices/", {"search": "جنسيه"}).data
        self.assertEqual([(row["name_ar"], row["parent_name"]) for row in found], [("مديرية الأحوال المدنية", "وزارة الداخلية")])
        Institution.objects.filter(pk=self.ministry.pk).update(is_active=False)
        self.assertEqual(client_for(self.reader).get(BASE + "choices/").data, [])

    def test_manage_filters(self):
        by_gov = self.api.get(BASE + "manage/", {"governorate": self.basra.pk}).data["results"]
        self.assertEqual([row["name_ar"] for row in by_gov], ["مديرية الأحوال المدنية"])
        self.assertEqual(by_gov[0]["governorate"], "البصرة")
        by_type = self.api.get(BASE + "manage/", {"type": self.ministry_type.pk}).data["results"]
        self.assertEqual(len(by_type), 2)
        under = self.api.get(BASE + "manage/", {"parent": self.ministry.pk}).data["results"]
        self.assertEqual([row["name_ar"] for row in under], ["مديرية الأحوال المدنية"])

    def test_institution_without_governorate_allowed(self):
        response = self.api.post(BASE + "manage/", {"name_ar": "هيئة النزاهة", "type": self.ministry_type.pk}, format="json")
        self.assertEqual(response.status_code, 201, response.data)
        self.assertIsNone(Institution.objects.get(pk=response.data["id"]).administrative_division)


class PermissionTests(Fixture):
    def test_superuser_granted_user_and_plain_user(self):
        body = {"name_ar": "جامعة ذي قار", "type": self.uni_type.pk}
        self.assertEqual(self.api.post(BASE + "manage/", body, format="json").status_code, 201)
        self.assertEqual(client_for(self.manager).post(BASE + "manage/", {**body, "name_ar": "جامعة ميسان"}, format="json").status_code, 201)
        self.assertEqual(client_for(self.reader).post(BASE + "manage/", {**body, "name_ar": "جامعة واسط"}, format="json").status_code, 403)
        self.assertEqual(client_for(self.reader).get(BASE + "manage/").status_code, 403)
        self.assertEqual(client_for(self.reader).post(f"{BASE}manage/1/aliases/", {"alias": "x"}, format="json").status_code, 403)
        self.assertEqual(client_for(self.reader).get(BASE + "choices/").status_code, 200)
        self.assertEqual(APIClient().get(BASE + "choices/").status_code, 401)
