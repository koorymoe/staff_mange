from decimal import Decimal

from django.contrib.auth import get_user_model
from rest_framework.test import APIClient

from ..models import Supplier
from .test_documents import InventoryTestCase


class PlainEmployeeTests(InventoryTestCase):
    """An employee with no stock or purchasing role sees no staff names, no suppliers and no false alerts."""

    def setUp(self):
        super().setUp()
        self.receive("2")
        self.chair.reorder_level = Decimal("10")
        self.chair.save()
        Supplier.objects.create(code="SUP-1", name_ar="مورد", phone="07800000000")
        self.api = APIClient()
        self.api.force_authenticate(get_user_model().objects.create_user(username="plain", password="pass12345"))

    def test_no_staff_list(self):
        self.assertEqual(self.api.get("/api/inventory/people/").status_code, 403)

    def test_no_suppliers(self):
        self.assertEqual(self.api.get("/api/inventory/suppliers/").status_code, 403)

    def test_no_name_behind_a_custody_id(self):
        # B23: before, any id answered with that person's name.
        response = self.api.get(f"/api/inventory/custody/?holder={self.ali.pk}")
        self.assertEqual(response.status_code, 403)
        self.assertNotIn("holder_name", response.data)

    def test_own_custody_is_still_open(self):
        self.assertEqual(self.api.get("/api/inventory/custody/mine/").status_code, 200)

    def test_no_reorder_alerts_without_a_warehouse(self):
        # Before, every item counted as «0 on hand» and was reported short.
        response = self.api.get("/api/inventory/items/reorder/")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data["items"], [])


class StockStaffTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)

    def test_stock_staff_still_see_people_and_suppliers(self):
        self.assertEqual(self.api.get("/api/inventory/people/").status_code, 200)
        self.assertEqual(self.api.get("/api/inventory/suppliers/").status_code, 200)

    def test_reorder_still_reports_a_real_shortage(self):
        self.receive("2")
        self.chair.reorder_level = Decimal("10")
        self.chair.save()
        rows = self.api.get("/api/inventory/items/reorder/").data["items"]
        self.assertEqual([row["item"] for row in rows], [self.chair.pk])
