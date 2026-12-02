from decimal import Decimal

from django.contrib.auth import get_user_model
from rest_framework.test import APIClient

from apps.inventory.models import Supplier
from apps.inventory.models.choices import DocumentType
from apps.procurement.purchase_requests import submit_request

from .test_orders import OrderTestCase


def slices(response):
    """{"دائرة.شريحة": العدد} من /stats/."""
    return {f"{chart['key']}.{row['key']}": row["value"] for chart in response.data["charts"] for row in chart["slices"]}


class StatsTests(OrderTestCase):
    """إحصائيات الصفحات دوائر: من القائمة التي يراها المستخدم، ولا يقيّدها فلتر الحالة نفسه."""

    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)

    def test_documents_count_every_state_whatever_state_is_listed(self):
        super(OrderTestCase, self).receive("5")
        self.document(DocumentType.RECEIPT, {"quantity": Decimal("1"), "unit_cost": Decimal("1")})
        response = self.api.get("/api/inventory/documents/stats/", {"state": "DRAFT"})
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data["total"], 2)
        found = slices(response)
        self.assertEqual((found["state.DRAFT"], found["state.APPROVED"], found["state.CANCELLED"]), (1, 1, 0))
        self.assertEqual(found["type.RECEIPT"], 2)
        state = next(chart for chart in response.data["charts"] if chart["key"] == "state")
        self.assertEqual(state["total"], 2)

    def test_orders_show_states_and_what_is_still_to_arrive(self):
        self.receive(self.order(quantity="10", price="25"), "4")
        found = slices(self.api.get("/api/procurement/orders/stats/"))
        self.assertEqual(found["state.APPROVED"], 1)
        self.assertEqual((found["value.received"], found["value.waiting"]), (100, 150))

    def test_requests_count_states_and_ones_own(self):
        submit_request(actor=self.admin, warehouse=self.store, reason="للمختبر", lines=[{"item": self.chair, "quantity": "2"}])
        found = slices(self.api.get("/api/procurement/requests/stats/"))
        self.assertEqual((found["state.SUBMITTED"], found["mine.SUBMITTED"]), (1, 1))

    def test_catalogue_pages_have_stats(self):
        Supplier.objects.create(code="S-STATS", name_ar="شركة الإحصاء", is_approved=True)
        approved = Supplier.objects.filter(is_approved=True).count()
        self.assertEqual(slices(self.api.get("/api/inventory/suppliers/stats/"))["approval.approved"], approved)
        self.assertEqual(slices(self.api.get("/api/inventory/items/stats/"))["status.active"], 1)
        self.assertEqual(self.api.get("/api/inventory/categories/stats/").data["total"], 20)
        self.assertEqual(slices(self.api.get("/api/inventory/warehouses/stats/"))["status.active"], 2)
        for path in ("serials", "counts", "periods"):
            self.assertEqual(self.api.get(f"/api/inventory/{path}/stats/").status_code, 200, path)

    def test_someone_without_a_warehouse_counts_nothing(self):
        super(OrderTestCase, self).receive("5")
        self.api.force_authenticate(get_user_model().objects.create_user(username="clerk", password="pass12345"))
        self.assertEqual(self.api.get("/api/inventory/documents/stats/").data["total"], 0)
        self.assertEqual(self.api.get("/api/procurement/orders/stats/").data["total"], 0)
