from decimal import Decimal

from django.core.exceptions import ValidationError

from ..models.choices import DocumentType, ItemCondition
from ..services import balances
from ..services.documents import approve_document
from .test_documents import InventoryTestCase


class WriteOffTests(InventoryTestCase):
    def return_damaged(self, quantity):
        approve_document(
            document=self.document(DocumentType.ISSUE, {"quantity": Decimal(quantity), "holder": self.ali}),
            actor=self.admin,
        )
        approve_document(
            document=self.document(
                DocumentType.RETURN,
                {"quantity": Decimal(quantity), "holder": self.ali, "condition": ItemCondition.DAMAGED},
            ),
            actor=self.admin,
        )

    def test_damaged_stock_is_written_off(self):
        self.receive("3", cost="100")
        self.return_damaged("2")
        document = approve_document(
            document=self.document(
                DocumentType.WRITE_OFF, {"quantity": Decimal("2"), "condition": ItemCondition.DAMAGED}
            ),
            actor=self.admin,
        )
        self.assertEqual(document.number, "WOF/2026/0001")
        self.assertEqual(document.lines.get().unit_cost, Decimal("100.00"))
        self.assertEqual(balances.damaged(self.chair, self.store), Decimal("0"))
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("1"))

    def test_more_than_the_damaged_stock_is_refused(self):
        self.receive("3")
        self.return_damaged("1")
        write_off = self.document(DocumentType.WRITE_OFF, {"quantity": Decimal("2"), "condition": ItemCondition.DAMAGED})
        with self.assertRaises(ValidationError):
            approve_document(document=write_off, actor=self.admin)

    def test_intact_stock_can_be_written_off_too(self):
        self.receive("3")
        approve_document(
            document=self.document(DocumentType.WRITE_OFF, {"quantity": Decimal("1"), "notes": "منتهي الصلاحية"}),
            actor=self.admin,
        )
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("2"))
        with self.assertRaises(ValidationError):
            approve_document(
                document=self.document(DocumentType.WRITE_OFF, {"quantity": Decimal("5")}), actor=self.admin
            )
