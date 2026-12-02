from django.test import TestCase
from rest_framework.test import APIClient

from .. import codes
from .test_letters import LettersFixture

OPTIONS = "/api/archive/options/"


class OptionsTests(LettersFixture, TestCase):
    def setUp(self):
        self.make_letters_world()

    def get(self, user=None):
        client = APIClient()
        if user is not None:
            client.force_authenticate(user)
        return client.get(OPTIONS)

    # --- الوحدات حسب صلاحية التسجيل ---
    def test_units_follow_register_scope_per_direction(self):
        clerk = self.person("dept.clerk", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, at=self.dept)
        response = self.get(clerk)
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data["codes"], sorted([codes.REGISTER_INCOMING, codes.VIEW_LETTER]))
        self.assertEqual([row["id"] for row in response.data["units"]["IN"]], [self.dept.pk])
        self.assertEqual(response.data["units"]["IN"][0]["organisation"], self.organisation.pk)
        self.assertEqual(response.data["units"]["OUT"], [])

    def test_subtree_scope_lists_children(self):
        head = self.person("head", "SUBTREE", codes.REGISTER_OUTGOING, at=self.college)
        ids = {row["id"] for row in self.get(head).data["units"]["OUT"]}
        self.assertEqual(ids, {self.college.pk, self.dept.pk, self.other.pk})

    def test_without_archive_codes_everything_is_empty(self):
        response = self.get(self.person("stranger"))
        self.assertEqual((response.status_code, response.data), (200, {"codes": [], "units": {"IN": [], "OUT": []}}))

    def test_unauthenticated_is_401(self):
        self.assertEqual(self.get().status_code, 401)
