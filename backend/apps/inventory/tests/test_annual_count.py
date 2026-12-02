import datetime
from decimal import Decimal

from django.core.exceptions import ValidationError
from rest_framework.test import APIClient

from ..models import Category, Item
from ..models.choices import CountScope, CountState
from ..services import stocktake
from .test_documents import TODAY, InventoryTestCase


class CountScopeTests(InventoryTestCase):
    """The chair is in 13401 (fixed); paper is in 13405 (consumable)."""

    def setUp(self):
        super().setUp()
        self.paper = Item.objects.create(code="13405-001", name_ar="ورق طباعة", category=Category.objects.get(code="13405"))
        self.receive("2")
        receipt = self.document("RECEIPT", {"quantity": Decimal("10"), "unit_cost": Decimal("5")})
        receipt.lines.update(item=self.paper)
        from ..services.documents import approve_document

        approve_document(document=receipt, actor=self.admin)

    def items_of(self, count):
        return set(count.lines.values_list("item_id", flat=True))

    def test_scope_picks_the_items(self):
        everything = stocktake.start_count(warehouse=self.store, actor=self.admin, date=TODAY)
        consumable = stocktake.start_count(warehouse=self.store, actor=self.admin, date=TODAY, scope=CountScope.CONSUMABLE)
        fixed = stocktake.start_count(warehouse=self.store, actor=self.admin, date=TODAY, scope=CountScope.FIXED)
        self.assertEqual(self.items_of(everything), {self.chair.pk, self.paper.pk})
        self.assertEqual(self.items_of(consumable), {self.paper.pk})
        self.assertEqual(self.items_of(fixed), {self.chair.pk})

    def test_item_of_the_other_type_is_refused(self):
        count = stocktake.start_count(warehouse=self.store, actor=self.admin, date=TODAY, scope=CountScope.CONSUMABLE)
        with self.assertRaises(ValidationError):
            stocktake.record_counts(count=count, counts={self.chair.pk: 2}, actor=self.admin)

    def test_annual_count_once_a_year_per_type(self):
        start = lambda scope, date=TODAY: stocktake.start_count(  # noqa: E731
            warehouse=self.store, actor=self.admin, date=date, scope=scope, is_annual=True
        )
        first = start(CountScope.CONSUMABLE)
        self.assertEqual(first.year, TODAY.year)
        with self.assertRaises(ValidationError):
            start(CountScope.CONSUMABLE)
        with self.assertRaises(ValidationError):
            start(CountScope.ALL)
        start(CountScope.FIXED)
        start(CountScope.CONSUMABLE, date=datetime.date(TODAY.year + 1, 1, 15))
        # Ordinary (not annual) counts are never limited.
        stocktake.start_count(warehouse=self.store, actor=self.admin, date=TODAY, scope=CountScope.CONSUMABLE)

    def test_comprehensive_annual_blocks_both_types(self):
        stocktake.start_count(warehouse=self.store, actor=self.admin, date=TODAY, is_annual=True)
        for scope in (CountScope.CONSUMABLE, CountScope.FIXED):
            with self.assertRaises(ValidationError):
                stocktake.start_count(warehouse=self.store, actor=self.admin, date=TODAY, scope=scope, is_annual=True)


class AnnualCountApiTests(CountScopeTests):
    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)

    def test_open_annual_count_and_see_status(self):
        response = self.api.post(
            "/api/inventory/counts/",
            {"warehouse": self.store.pk, "date": str(TODAY), "scope": "CONSUMABLE", "is_annual": True},
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["year"], TODAY.year)
        self.assertEqual(response.data["scope_display"], CountScope.CONSUMABLE.label)
        self.assertEqual([line["item"] for line in response.data["lines"]], [self.paper.pk])

        again = self.api.post(
            "/api/inventory/counts/",
            {"warehouse": self.store.pk, "date": str(TODAY), "scope": "CONSUMABLE", "is_annual": True},
            format="json",
        )
        self.assertEqual(again.status_code, 400)

        status = self.api.get("/api/inventory/counts/annual-status/", {"year": TODAY.year}).data
        row = next(r for r in status["warehouses"] if r["warehouse"] == self.store.pk)
        self.assertEqual(row["consumable"]["state"], CountState.DRAFT)
        self.assertIsNone(row["fixed"])

        listed = self.api.get("/api/inventory/counts/", {"annual": "true", "year": TODAY.year}).data
        self.assertEqual(listed["count"], 1)


class AnnualCountAdminTests(InventoryTestCase):
    def test_admin_refuses_a_second_annual_count(self):
        self.admin.is_staff = True
        self.admin.save()
        self.client.force_login(self.admin)
        self.receive("1")
        data = {
            "warehouse": self.store.pk, "date": str(TODAY), "scope": "FIXED", "is_annual": "on", "notes": "",
            "lines-TOTAL_FORMS": "0", "lines-INITIAL_FORMS": "0",
        }
        self.assertEqual(self.client.post("/admin/inventory/stockcount/add/", data).status_code, 302)
        self.assertEqual(self.client.post("/admin/inventory/stockcount/add/", data).status_code, 200)
        from ..models import StockCount

        count = StockCount.objects.get()
        self.assertEqual((count.scope, count.year), ("FIXED", TODAY.year))
