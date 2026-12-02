from django.test import TestCase
from rest_framework.test import APIClient

from apps.assignments.tests import World

URL = "/api/finder/"


class FinderTests(World, TestCase):
    """البحث الموحد: يرجّع بس اللي يحق للشخص يشوفه، ويرفض المدخلات الغلط."""

    def setUp(self):
        self.make_world()
        self.task = self.assign(title="تقرير الميزانية السنوية")

    def search(self, account, **params):
        return self.client_for(account).get(URL, params)

    def test_signed_out_is_refused(self):
        self.assertEqual(APIClient().get(URL, {"q": "الميزانية"}).status_code, 401)

    def test_manager_finds_a_task_in_their_unit(self):
        response = self.search(self.manager, q="الميزانية")
        self.assertEqual(response.status_code, 200)
        self.assertEqual([row["id"] for row in response.data["results"]["tasks"]], [self.task.pk])

    def test_an_outsider_finds_nothing_they_cannot_see(self):
        response = self.search(self.outsider, q="الميزانية")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data["results"]["tasks"], [])

    def test_a_one_letter_search_returns_nothing(self):
        response = self.search(self.manager, q="ت")
        self.assertEqual(response.data["results"]["tasks"], [])

    def test_a_bad_person_id_is_refused(self):
        self.assertEqual(self.search(self.manager, person="abc").status_code, 400)
