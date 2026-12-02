from django.core.exceptions import ValidationError
from django.test import TestCase

from apps.inventory.models import Category, Item
from apps.inventory.tests.test_documents import ensure_inventory_codes

from .tests import RequestsWorld


class SupplyItemsTests(RequestsWorld, TestCase):
    """طلب التجهيز: يختار المقدّم المواد وكمياتها من كتالوج المخزن."""

    @classmethod
    def setUpTestData(cls):
        ensure_inventory_codes()

    def setUp(self):
        self.make_world()
        self.kind.asks_for_items = True
        self.kind.save()
        category = Category.objects.get(code="13401")
        self.chair = Item.objects.create(code="13401-001", name_ar="كرسي مكتبي", category=category)
        self.desk = Item.objects.create(code="13401-002", name_ar="مكتب", category=category)

    def test_the_chosen_items_are_kept_with_their_names_and_reach_the_handler(self):
        row, instance = self.submit(items=[{"item": self.chair.pk, "quantity": "2"}, {"item": self.desk.pk, "quantity": 1}])
        self.assertEqual(row.items, [
            {"item": self.chair.pk, "code": "13401-001", "name": "كرسي مكتبي", "quantity": "2"},
            {"item": self.desk.pk, "code": "13401-002", "name": "مكتب", "quantity": "1"},
        ])
        # الاسم محفوظ كما كان عند التقديم، ولو تغيّر الكتالوج بعده
        self.chair.name_ar = "اسم جديد"
        self.chair.save()
        row.refresh_from_db()
        self.assertEqual(row.items[0]["name"], "كرسي مكتبي")
        self.assertEqual(self.review_task(instance).instance.subject_id, row.pk)

    def test_a_supply_request_needs_at_least_one_valid_item(self):
        for items in ([], [{"item": self.chair.pk, "quantity": "0"}], [{"item": self.chair.pk, "quantity": "-1"}],
                      [{"item": 999999, "quantity": "1"}], [{"item": self.chair.pk}],
                      [{"item": self.chair.pk, "quantity": "1"}, {"item": self.chair.pk, "quantity": "2"}]):
            with self.subTest(items=items), self.assertRaises(ValidationError):
                self.submit(items=items)
        self.chair.is_active = False
        self.chair.save()
        with self.assertRaises(ValidationError):
            self.submit(items=[{"item": self.chair.pk, "quantity": "1"}])
        self.assertTrue(self.nothing_written())

    def test_a_plain_request_takes_no_items(self):
        self.kind.asks_for_items = False
        self.kind.save()
        with self.assertRaises(ValidationError):
            self.submit(items=[{"item": self.chair.pk, "quantity": "1"}])
        row, _instance = self.submit()
        self.assertEqual(row.items, [])

    def test_the_items_go_through_the_api(self):
        from rest_framework.test import APIClient

        client = APIClient()
        client.force_authenticate(self.employee)
        types = client.get("/api/requests/types/").json()
        self.assertTrue(next(kind for kind in types if kind["id"] == self.kind.pk)["asks_for_items"])
        response = client.post("/api/requests/", {"organisation_unit": self.finance.pk, "request_type": self.kind.pk,
                                                  "title": "تجهيز", "body": "للمكتب الجديد",
                                                  "items": [{"item": self.chair.pk, "quantity": "3"}]}, format="json")
        self.assertEqual(response.status_code, 201, response.content)
        self.assertEqual(response.json()["items"][0]["quantity"], "3")
