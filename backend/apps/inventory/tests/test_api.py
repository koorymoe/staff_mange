from decimal import Decimal

from django.contrib.auth import get_user_model
from rest_framework.test import APIClient

from ..models.choices import CountState
from .test_documents import TODAY, InventoryTestCase


class InventoryApiTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)

    def test_count_flow(self):
        self.receive("5")
        response = self.api.post("/api/inventory/counts/", {"warehouse": self.store.pk, "date": str(TODAY)}, format="json")
        self.assertEqual(response.status_code, 201, response.data)
        count_id = response.data["id"]
        self.assertEqual(response.data["lines"][0]["system_quantity"], "5.000")

        response = self.api.post(
            f"/api/inventory/counts/{count_id}/counts/",
            {"counts": [{"item": self.chair.pk, "counted_quantity": "4"}]},
            format="json",
        )
        self.assertEqual(response.status_code, 200, response.data)
        self.assertEqual(response.data["lines"][0]["difference"], "-1.000")

        response = self.api.post(f"/api/inventory/counts/{count_id}/post/")
        self.assertEqual(response.status_code, 200, response.data)
        self.assertEqual(response.data["state"], CountState.POSTED)
        self.assertEqual(response.data["adjustment_number"], "ADJ/2026/0001")

    def test_bad_counts_payload_is_a_400(self):
        self.receive("1")
        count_id = self.api.post("/api/inventory/counts/", {"warehouse": self.store.pk}, format="json").data["id"]
        response = self.api.post(f"/api/inventory/counts/{count_id}/counts/", {"counts": [{"item": "x"}]}, format="json")
        self.assertEqual(response.status_code, 400)
        response = self.api.post(f"/api/inventory/counts/{count_id}/post/")
        self.assertEqual(response.status_code, 400)

    def test_period_close(self):
        response = self.api.post(
            "/api/inventory/periods/", {"warehouse": self.store.pk, "closed_until": str(TODAY)}, format="json"
        )
        self.assertEqual(response.status_code, 201, response.data)
        response = self.api.post(
            "/api/inventory/periods/", {"warehouse": self.store.pk, "closed_until": str(TODAY)}, format="json"
        )
        self.assertEqual(response.status_code, 400)

    def test_reports(self):
        self.receive("2", cost="50")
        response = self.api.get(f"/api/inventory/warehouses/{self.store.pk}/balance/")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data["total_value"], Decimal("100.00"))
        response = self.api.get(f"/api/inventory/items/{self.chair.pk}/card/?warehouse={self.store.pk}")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data["closing"], Decimal("2"))
        self.assertEqual(self.api.get(f"/api/inventory/items/{self.chair.pk}/card/").status_code, 400)
        self.assertEqual(self.api.get("/api/inventory/items/reorder/?warehouse=999").status_code, 400)
        self.assertEqual(self.api.get("/api/inventory/items/reorder/").status_code, 200)

    def test_reopen_period(self):
        self.api.post("/api/inventory/periods/", {"warehouse": self.store.pk, "closed_until": str(TODAY)}, format="json")
        response = self.api.post(
            "/api/inventory/periods/reopen/", {"warehouse": self.store.pk, "reason": "تصحيح"}, format="json"
        )
        self.assertEqual(response.status_code, 200, response.data)
        self.assertEqual(response.data["reopen_reason"], "تصحيح")


class StockVisibilityTests(InventoryTestCase):
    """A user without inventory.view_stock sees no warehouse, document or balance."""

    def setUp(self):
        super().setUp()
        self.receive("2")
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        self.api = APIClient()
        self.api.force_authenticate(clerk)

    def test_lists_are_empty(self):
        for url in ("warehouses", "documents", "counts", "periods"):
            response = self.api.get(f"/api/inventory/{url}/")
            self.assertEqual(response.status_code, 200)
            self.assertEqual(response.data["count"], 0, url)

    def test_reports_are_hidden(self):
        self.assertEqual(self.api.get(f"/api/inventory/warehouses/{self.store.pk}/balance/").status_code, 404)
        response = self.api.get(f"/api/inventory/items/{self.chair.pk}/card/?warehouse={self.store.pk}")
        self.assertEqual(response.status_code, 400)
        self.assertEqual(self.api.get(f"/api/inventory/items/{self.chair.pk}/stock/").data["stock"], [])
        # B23: no warehouse in view, so not even the name behind the id.
        self.assertEqual(self.api.get(f"/api/inventory/custody/?holder={self.ali.pk}").status_code, 403)
