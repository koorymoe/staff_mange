from decimal import Decimal

from django.core.exceptions import ValidationError
from rest_framework.test import APIClient

from ..models import ReceiptMethod, Supplier
from ..models.choices import DocumentType
from ..services import balances
from ..services.documents import approve_document, cancel_document
from .test_documents import InventoryTestCase


class ReceiptMethodTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.purchase = ReceiptMethod.objects.get(code="PURCHASE")
        self.supplier = Supplier.objects.create(code="S1", name_ar="شركة النور")

    def receipt(self, **extra):
        return self.document(DocumentType.RECEIPT, {"quantity": Decimal("2"), "unit_cost": Decimal("10")}, **extra)

    def test_starting_methods_are_seeded(self):
        self.assertEqual(
            set(ReceiptMethod.objects.values_list("code", flat=True)),
            {"PURCHASE", "DONATION", "GOV_TRANSFER", "PROJECT", "FOUND", "TEST"},
        )

    def test_receipt_needs_a_method(self):
        with self.assertRaises(ValidationError):
            approve_document(document=self.receipt(receipt_method=None), actor=self.admin)

    def test_method_requirements_come_from_its_row(self):
        with self.assertRaises(ValidationError):
            approve_document(document=self.receipt(receipt_method=self.purchase), actor=self.admin)
        with self.assertRaises(ValidationError):
            approve_document(
                document=self.receipt(receipt_method=self.purchase, supplier=self.supplier), actor=self.admin
            )
        document = approve_document(
            document=self.receipt(receipt_method=self.purchase, supplier=self.supplier, reference_number="INV-77"),
            actor=self.admin,
        )
        self.assertEqual(document.receipt_method, self.purchase)
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("2"))

    def test_a_new_method_added_as_data_works_without_code(self):
        grant = ReceiptMethod.objects.create(code="GRANT", name_ar="منحة دولية", requires_reference=True)
        approve_document(document=self.receipt(receipt_method=grant, reference_number="UN/5"), actor=self.admin)
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("2"))

    def test_retired_method_is_refused(self):
        self.purchase.is_active = False
        self.purchase.save()
        with self.assertRaises(ValidationError):
            approve_document(
                document=self.receipt(receipt_method=self.purchase, supplier=self.supplier, reference_number="1"),
                actor=self.admin,
            )

    def test_reversal_keeps_the_method_and_supplier(self):
        document = approve_document(
            document=self.receipt(receipt_method=self.purchase, supplier=self.supplier, reference_number="INV-1"),
            actor=self.admin,
        )
        reversal = cancel_document(document=document, actor=self.admin, reason="فاتورة مكررة")
        self.assertEqual(reversal.receipt_method, self.purchase)
        self.assertEqual(reversal.supplier, self.supplier)

    def test_api_lists_active_methods(self):
        self.purchase.is_active = False
        self.purchase.save()
        api = APIClient()
        api.force_authenticate(self.admin)
        codes = {row["code"] for row in api.get("/api/inventory/receipt-methods/?active=1").data["results"]}
        self.assertNotIn("PURCHASE", codes)
        self.assertIn("DONATION", codes)
