from decimal import Decimal

from django.core.exceptions import ValidationError
from rest_framework.test import APIClient

from apps.procurement.services import approve_order, create_order, receive_order

from ..models import Item, ReceiptMethod, SerialUnit, Supplier
from ..models.choices import DocumentType, ItemCondition, SerialStatus, TrackingMode
from ..services import balances, serials
from ..services.documents import approve_document, cancel_document
from ..services.stocktake import post_count, record_counts, start_count
from .test_documents import TODAY, InventoryTestCase


class SerialTestCase(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.chair.category.tracking = TrackingMode.SERIAL
        self.chair.category.save()
        self.laptop = Item.objects.create(name_ar="حاسبة محمولة", category=self.chair.category)

    def doc(self, doc_type, numbers, **line):
        line.setdefault("quantity", Decimal(len(serials.parse(numbers))))
        document = self.document(doc_type, **{})
        document.lines.all().delete()
        document.lines.create(item=self.laptop, serial_numbers=numbers, **line)
        return document

    def run_doc(self, doc_type, numbers, extra=None, **line):
        document = self.doc(doc_type, numbers, **line)
        if extra:
            for name, value in extra.items():
                setattr(document, name, value)
            document.save()
        return approve_document(document=document, actor=self.admin)

    def piece(self, number):
        return SerialUnit.objects.get(item=self.laptop, serial_number=number)


class SerialTrackingTests(SerialTestCase):
    def test_parse_accepts_lines_and_commas(self):
        self.assertEqual(serials.parse("A1\nA2, A3،A4\n\n"), ["A1", "A2", "A3", "A4"])

    def test_receipt_creates_pieces_in_the_store(self):
        self.run_doc(DocumentType.RECEIPT, "SN1\nSN2", unit_cost=Decimal("900"))
        self.assertEqual(SerialUnit.objects.filter(item=self.laptop, status=SerialStatus.IN_STOCK).count(), 2)
        self.assertEqual(self.piece("SN1").warehouse, self.store)
        self.assertEqual(balances.on_hand(self.laptop, self.store), Decimal("2"))

    def test_count_must_match_and_be_whole(self):
        with self.assertRaises(ValidationError):
            self.run_doc(DocumentType.RECEIPT, "SN1", quantity=Decimal("2"))
        with self.assertRaises(ValidationError):
            self.run_doc(DocumentType.RECEIPT, "SN1\nSN1")
        with self.assertRaises(ValidationError):
            self.run_doc(DocumentType.RECEIPT, "", quantity=Decimal("1.5"))
        self.assertFalse(SerialUnit.objects.exists())

    def test_a_serial_cannot_come_in_twice(self):
        self.run_doc(DocumentType.RECEIPT, "SN1")
        with self.assertRaises(ValidationError):
            self.run_doc(DocumentType.RECEIPT, "SN1")

    def test_untracked_items_refuse_serial_numbers(self):
        document = self.document(DocumentType.RECEIPT, {"quantity": Decimal("1"), "serial_numbers": "X"})
        self.chair.category.tracking = TrackingMode.NONE
        self.chair.category.save()
        other = Item.objects.create(name_ar="ورق", category=self.chair.category)
        document.lines.update(item=other)
        with self.assertRaises(ValidationError):
            approve_document(document=document, actor=self.admin)

    def test_full_life_of_a_piece(self):
        self.run_doc(DocumentType.RECEIPT, "SN1\nSN2")
        self.run_doc(DocumentType.ISSUE, "SN1", holder=self.ali)
        self.assertEqual(self.piece("SN1").holder, self.ali)
        self.assertEqual(self.piece("SN1").status, SerialStatus.WITH_HOLDER)

        with self.assertRaises(ValidationError):
            self.run_doc(DocumentType.ISSUE, "SN1", holder=self.sara)

        self.run_doc(DocumentType.CUSTODY_TRANSFER, "SN1", holder=self.ali, to_holder=self.sara)
        self.assertEqual(self.piece("SN1").holder, self.sara)

        with self.assertRaises(ValidationError):
            self.run_doc(DocumentType.RETURN, "SN1", holder=self.ali)
        self.run_doc(DocumentType.RETURN, "SN1", holder=self.sara, condition=ItemCondition.DAMAGED)
        piece = self.piece("SN1")
        self.assertEqual(piece.status, SerialStatus.IN_STOCK)
        self.assertTrue(piece.is_damaged)

        with self.assertRaises(ValidationError):
            self.run_doc(DocumentType.ISSUE, "SN1", holder=self.ali)
        self.run_doc(DocumentType.WRITE_OFF, "SN1", condition=ItemCondition.DAMAGED)
        self.assertEqual(self.piece("SN1").status, SerialStatus.WRITTEN_OFF)
        self.assertEqual(self.piece("SN1").movements.count(), 5)

    def test_transfer_moves_the_piece_to_the_other_store(self):
        self.run_doc(DocumentType.RECEIPT, "SN1")
        self.run_doc(DocumentType.STOCK_TRANSFER, "SN1", extra={"to_warehouse": self.other_store})
        self.assertEqual(self.piece("SN1").warehouse, self.other_store)

    def test_cancel_puts_pieces_back_and_refuses_once_moved(self):
        receipt = self.run_doc(DocumentType.RECEIPT, "SN1\nSN2")
        issue = self.run_doc(DocumentType.ISSUE, "SN1", holder=self.ali)
        with self.assertRaises(ValidationError):
            cancel_document(document=receipt, actor=self.admin, reason="غلط")
        cancel_document(document=issue, actor=self.admin, reason="غلط بالمستلم")
        piece = self.piece("SN1")
        self.assertEqual(piece.status, SerialStatus.IN_STOCK)
        self.assertIsNone(piece.holder)
        cancel_document(document=receipt, actor=self.admin, reason="إدخال مكرر")
        self.assertEqual(self.piece("SN2").status, SerialStatus.VOID)
        # A voided number can be received again, for example once the right document is entered.
        self.run_doc(DocumentType.RECEIPT, "SN2")
        self.assertEqual(self.piece("SN2").status, SerialStatus.IN_STOCK)

    def test_stocktake_names_the_missing_piece(self):
        self.run_doc(DocumentType.RECEIPT, "SN1\nSN2\nSN3")
        count = start_count(warehouse=self.store, actor=self.admin, date=TODAY, items=[self.laptop])
        record_counts(count=count, counts={self.laptop.pk: "2"}, actor=self.admin)
        with self.assertRaises(ValidationError):
            post_count(count=count, actor=self.admin)
        count.lines.update(serial_numbers="SN2")
        post_count(count=count, actor=self.admin)
        self.assertEqual(self.piece("SN2").status, SerialStatus.MISSING)
        self.assertEqual(balances.on_hand(self.laptop, self.store), Decimal("2"))

    def test_purchase_order_delivery_with_serials(self):
        supplier = Supplier.objects.create(code="S1", name_ar="شركة")
        order = create_order(
            actor=self.admin,
            lines=[{"item": self.laptop, "quantity": Decimal("2"), "unit_price": Decimal("900")}],
            supplier=supplier, warehouse=self.store, receipt_method=ReceiptMethod.objects.get(code="DONATION"),
            date=TODAY,
        )
        approve_order(order=order, actor=self.admin)
        line = order.lines.get()
        with self.assertRaises(ValidationError):
            receive_order(order=order, actor=self.admin, quantities={line.pk: "2"}, date=TODAY)
        receive_order(order=order, actor=self.admin, quantities={line.pk: "2"}, serials={line.pk: "P1\nP2"}, date=TODAY)
        self.assertEqual(SerialUnit.objects.filter(item=self.laptop).count(), 2)

    def test_api_finds_a_piece_and_its_history(self):
        self.run_doc(DocumentType.RECEIPT, "SN-77")
        self.run_doc(DocumentType.ISSUE, "SN-77", holder=self.ali)
        api = APIClient()
        api.force_authenticate(self.admin)
        [row] = api.get("/api/inventory/serials/?search=77").data["results"]
        self.assertEqual(row["holder"], self.ali.pk)
        history = api.get(f"/api/inventory/serials/{row['id']}/history/").data
        self.assertEqual([step["after_status"] for step in history], [SerialStatus.IN_STOCK, SerialStatus.WITH_HOLDER])
