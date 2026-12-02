import datetime
from decimal import Decimal

from django.core.exceptions import ValidationError
from django.utils import timezone
from rest_framework.test import APIClient

from ..models import Batch, Item, ItemPackUnit, StockMove
from ..models.choices import DocumentType, ItemCondition, TrackingMode
from ..services import balances, batches
from ..services.documents import approve_document, cancel_document
from ..services.stocktake import post_count, record_counts, start_count
from .test_documents import TODAY, InventoryTestCase

TODAY_REAL = timezone.localdate()
SOON = TODAY_REAL + datetime.timedelta(days=10)
LATER = TODAY_REAL + datetime.timedelta(days=200)
PAST = TODAY_REAL - datetime.timedelta(days=5)


class BatchTestCase(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.chair.category.tracking = TrackingMode.BATCH
        self.chair.category.save()
        self.acid = Item.objects.create(name_ar="حامض", category=self.chair.category)

    def line_doc(self, doc_type, quantity, extra=None, **line):
        document = self.document(doc_type, **(extra or {}))
        document.lines.create(item=self.acid, quantity=Decimal(quantity), **line)
        return approve_document(document=document, actor=self.admin)

    def bring(self, quantity, number, expiry):
        return self.line_doc(DocumentType.RECEIPT, quantity, batch_number=number, expiry_date=expiry)

    def lot(self, number):
        return Batch.objects.get(item=self.acid, batch_number=number)

    def shelf(self, number, warehouse=None):
        return batches.balance(self.lot(number), {"warehouse": warehouse or self.store, "holder": None, "is_damaged": False})


class BatchTrackingTests(BatchTestCase):
    def test_receipt_needs_a_batch_and_records_its_expiry(self):
        with self.assertRaises(ValidationError):
            self.line_doc(DocumentType.RECEIPT, "5")
        self.bring("5", "L1", SOON)
        self.assertEqual(self.lot("L1").expiry_date, SOON)
        self.assertEqual(self.shelf("L1"), Decimal("5"))
        with self.assertRaises(ValidationError):
            self.bring("1", "L1", LATER)

    def test_issue_takes_the_earliest_expiry_first(self):
        self.bring("5", "LATE", LATER)
        self.bring("3", "EARLY", SOON)
        self.line_doc(DocumentType.ISSUE, "4", holder=self.ali)
        self.assertEqual(self.shelf("EARLY"), Decimal("0"))
        self.assertEqual(self.shelf("LATE"), Decimal("4"))
        moves = StockMove.objects.filter(item=self.acid, holder=self.ali)
        self.assertEqual({m.batch.batch_number: m.quantity for m in moves}, {"EARLY": Decimal("3"), "LATE": Decimal("1")})
        self.assertEqual(balances.custody_of(self.ali, self.acid), Decimal("4"))

    def test_named_batch_is_used_as_asked(self):
        self.bring("5", "LATE", LATER)
        self.bring("3", "EARLY", SOON)
        self.line_doc(DocumentType.CONSUME, "2", batch_number="LATE")
        self.assertEqual(self.shelf("LATE"), Decimal("3"))
        with self.assertRaises(ValidationError):
            self.line_doc(DocumentType.CONSUME, "4", batch_number="EARLY")

    def test_expired_lots_are_not_issued_but_can_be_written_off(self):
        self.bring("2", "OLD", PAST)
        self.bring("1", "NEW", LATER)
        with self.assertRaises(ValidationError):
            self.line_doc(DocumentType.ISSUE, "2", holder=self.ali)
        with self.assertRaises(ValidationError):
            self.line_doc(DocumentType.ISSUE, "1", holder=self.ali, batch_number="OLD")
        self.line_doc(DocumentType.ISSUE, "1", holder=self.ali)
        self.assertEqual(self.shelf("NEW"), Decimal("0"))
        self.line_doc(DocumentType.WRITE_OFF, "2", batch_number="OLD", notes="منتهي")
        self.assertEqual(balances.on_hand(self.acid, self.store), Decimal("0"))

    def test_lots_follow_transfers_and_returns(self):
        self.bring("4", "L1", LATER)
        self.line_doc(DocumentType.STOCK_TRANSFER, "1", extra={"to_warehouse": self.other_store})
        self.assertEqual(self.shelf("L1", self.other_store), Decimal("1"))
        self.line_doc(DocumentType.ISSUE, "2", holder=self.ali)
        self.line_doc(DocumentType.RETURN, "1", holder=self.ali, condition=ItemCondition.DAMAGED)
        damaged = batches.balance(self.lot("L1"), {"warehouse": self.store, "holder": None, "is_damaged": True})
        self.assertEqual(damaged, Decimal("1"))

    def test_cancel_carries_the_batch_and_refuses_once_the_lot_moved(self):
        receipt = self.bring("3", "L1", LATER)
        issue = self.line_doc(DocumentType.ISSUE, "3", holder=self.ali)
        with self.assertRaises(ValidationError):
            cancel_document(document=receipt, actor=self.admin, reason="غلط")
        cancel_document(document=issue, actor=self.admin, reason="غلط")
        self.assertEqual(self.shelf("L1"), Decimal("3"))
        cancel_document(document=receipt, actor=self.admin, reason="مكرر")
        self.assertEqual(self.shelf("L1"), Decimal("0"))

    def test_untracked_item_refuses_a_batch(self):
        self.chair.category.tracking = TrackingMode.NONE
        self.chair.category.save()
        with self.assertRaises(ValidationError):
            self.line_doc(DocumentType.RECEIPT, "1", batch_number="X")

    def test_stocktake_surplus_needs_a_batch(self):
        self.bring("2", "L1", LATER)
        count = start_count(warehouse=self.store, actor=self.admin, date=TODAY, items=[self.acid])
        record_counts(count=count, counts={self.acid.pk: "3"}, actor=self.admin)
        with self.assertRaises(ValidationError):
            post_count(count=count, actor=self.admin)
        count.lines.update(batch_number="L1")
        post_count(count=count, actor=self.admin)
        self.assertEqual(self.shelf("L1"), Decimal("3"))

    def test_expiring_report(self):
        self.bring("2", "SOON", SOON)
        self.bring("2", "LATE", LATER)
        rows = batches.expiring([self.store], 30)
        self.assertEqual([row["batch_number"] for row in rows], ["SOON"])
        api = APIClient()
        api.force_authenticate(self.admin)
        response = api.get(f"/api/inventory/batches/expiring/?days=365&warehouse={self.store.pk}")
        self.assertEqual([row["batch_number"] for row in response.data["lots"]], ["SOON", "LATE"])


class PackUnitTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.box = ItemPackUnit.objects.create(item=self.chair, name="كرتون", quantity=Decimal("12"))

    def test_quantity_comes_from_the_pack(self):
        document = self.document(DocumentType.RECEIPT)
        line = document.lines.create(item=self.chair, pack_unit=self.box, pack_count=Decimal("5"))
        self.assertEqual(line.quantity, Decimal("60"))
        approve_document(document=document, actor=self.admin)
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("60"))

    def test_pack_of_another_item_is_refused(self):
        other = Item.objects.create(name_ar="طاولة", category=self.chair.category)
        document = self.document(DocumentType.RECEIPT)
        document.lines.create(item=other, pack_unit=self.box, pack_count=Decimal("1"))
        with self.assertRaises(ValidationError):
            approve_document(document=document, actor=self.admin)

    def test_api_accepts_packs_and_requires_a_quantity_otherwise(self):
        api = APIClient()
        api.force_authenticate(self.admin)
        base = {"doc_type": DocumentType.RECEIPT, "date": str(TODAY), "warehouse": self.store.pk,
                "receipt_method": self.method.pk}
        response = api.post(
            "/api/inventory/documents/",
            {**base, "lines": [{"item": self.chair.pk, "pack_unit": self.box.pk, "pack_count": "2"}]},
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["lines"][0]["quantity"], "24.000")
        response = api.post("/api/inventory/documents/", {**base, "lines": [{"item": self.chair.pk}]}, format="json")
        self.assertEqual(response.status_code, 400)
