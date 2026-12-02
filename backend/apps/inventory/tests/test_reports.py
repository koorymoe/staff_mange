import datetime
from decimal import Decimal

from ..models.choices import DocumentType, ItemCondition
from ..services import reports
from ..services.documents import approve_document
from .test_documents import TODAY, InventoryTestCase


class ReportTests(InventoryTestCase):
    def test_warehouse_balance_values_stock_at_average_cost(self):
        self.receive("2", cost="100")
        self.receive("2", cost="200")
        approve_document(
            document=self.document(DocumentType.ISSUE, {"quantity": Decimal("1"), "holder": self.ali}), actor=self.admin
        )
        approve_document(
            document=self.document(
                DocumentType.RETURN, {"quantity": Decimal("1"), "holder": self.ali, "condition": ItemCondition.DAMAGED}
            ),
            actor=self.admin,
        )
        [row] = reports.warehouse_balance(self.store)
        self.assertEqual(row["on_hand"], Decimal("3"))
        self.assertEqual(row["damaged"], Decimal("1"))
        self.assertEqual(row["value"], Decimal("450.00"))
        self.assertEqual(reports.warehouse_balance(self.other_store), [])

    def test_item_card_runs_the_balance(self):
        self.receive("5")
        approve_document(
            document=self.document(DocumentType.ISSUE, {"quantity": Decimal("2"), "holder": self.ali}), actor=self.admin
        )
        card = reports.item_card(self.chair, self.store)
        self.assertEqual(card["opening"], Decimal("0"))
        self.assertEqual([row["balance"] for row in card["moves"]], [Decimal("5"), Decimal("3")])
        self.assertEqual(card["moves"][1]["quantity_out"], Decimal("2"))
        self.assertEqual(card["closing"], Decimal("3"))

    def test_item_card_opening_balance_before_the_range(self):
        self.receive("5")
        card = reports.item_card(self.chair, self.store, date_from=TODAY + datetime.timedelta(days=1))
        self.assertEqual(card["opening"], Decimal("5"))
        self.assertEqual(card["moves"], [])
        self.assertEqual(card["closing"], Decimal("5"))

    def test_reorder_list(self):
        self.chair.reorder_level = Decimal("3")
        self.chair.save()
        self.receive("2")
        [row] = reports.reorder_list([self.store])
        self.assertEqual(row["shortage"], Decimal("1"))
        self.receive("5")
        self.assertEqual(reports.reorder_list([self.store, self.other_store]), [])


class LocationTests(InventoryTestCase):
    """موقع السطر من مخزن السند فقط، واسمه مع السطر، والرصيد موزّعاً على المواقع."""

    def setUp(self):
        super().setUp()
        from django.core.exceptions import ValidationError

        from ..models import Location, LocationType
        from ..services.documents import create_draft

        self.ValidationError, self.create_draft = ValidationError, create_draft
        kind = LocationType.objects.first() or LocationType.objects.create(code="shelf", name_ar="رف")
        self.shelf = Location.objects.create(warehouse=self.store, code="A", name="رف A", kind=kind)
        self.room = Location.objects.create(warehouse=self.store, code="R2", name="غرفة 2", kind=kind)
        self.foreign = Location.objects.create(warehouse=self.other_store, code="C1", name="رف الكلية", kind=kind)

    def test_a_location_from_another_warehouse_is_refused(self):
        fields = {"doc_type": DocumentType.RECEIPT, "date": TODAY, "warehouse": self.store, "receipt_method": self.method}
        with self.assertRaises(self.ValidationError):
            self.create_draft(actor=self.admin, lines=[{"item": self.chair, "quantity": Decimal("1"), "location": self.foreign}], **fields)
        document = self.create_draft(actor=self.admin, lines=[{"item": self.chair, "quantity": Decimal("1"), "location": self.shelf}], **fields)
        from ..api.serializers import StockDocumentSerializer
        self.assertEqual(StockDocumentSerializer(document).data["lines"][0]["location_name"], "رف A")
        wrong = self.document(DocumentType.RECEIPT, {"quantity": Decimal("1"), "location": self.foreign})
        with self.assertRaises(self.ValidationError):  # حتى ما دخل من غير هذه الطريق يُرفض عند الاعتماد
            approve_document(document=wrong, actor=self.admin)

    def test_balance_by_location(self):
        approve_document(document=self.document(DocumentType.RECEIPT, {"quantity": Decimal("3"), "location": self.shelf}), actor=self.admin)
        approve_document(document=self.document(DocumentType.RECEIPT, {"quantity": Decimal("2"), "location": self.room}), actor=self.admin)
        self.receive("1")
        rows = {row["location_name"]: row["on_hand"] for row in reports.location_balance(self.store)}
        self.assertEqual(rows, {"رف A": Decimal("3"), "غرفة 2": Decimal("2"), "بلا موقع": Decimal("1")})
