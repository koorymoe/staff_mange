import datetime
from decimal import Decimal

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied, ValidationError
from django.utils import timezone

from ..models.choices import DocumentType
from ..services.documents import approve_document, cancel_document
from ..services.periods import close_period, closed_until, reopen_period
from .test_documents import TODAY, InventoryTestCase


class PeriodCloseTests(InventoryTestCase):
    def test_document_in_a_closed_period_cannot_be_approved(self):
        close_period(warehouse=self.store, until=TODAY, actor=self.admin)
        receipt = self.document(DocumentType.RECEIPT, {"quantity": Decimal("1"), "unit_cost": Decimal("5")})
        with self.assertRaises(ValidationError):
            approve_document(document=receipt, actor=self.admin)

    def test_transfer_into_a_closed_warehouse_is_refused(self):
        self.receive("2")
        close_period(warehouse=self.other_store, until=TODAY, actor=self.admin)
        moved = self.document(DocumentType.STOCK_TRANSFER, {"quantity": Decimal("1")}, to_warehouse=self.other_store)
        with self.assertRaises(ValidationError):
            approve_document(document=moved, actor=self.admin)

    def test_close_moves_forward_only(self):
        close_period(warehouse=self.store, until=TODAY, actor=self.admin)
        with self.assertRaises(ValidationError):
            close_period(warehouse=self.store, until=TODAY - datetime.timedelta(days=1), actor=self.admin)
        self.assertEqual(closed_until(self.store), TODAY)
        self.assertIsNone(closed_until(self.other_store))

    def test_today_and_the_future_cannot_be_closed(self):
        with self.assertRaises(ValidationError):
            close_period(warehouse=self.store, until=timezone.localdate(), actor=self.admin)

    def test_pending_drafts_block_the_close(self):
        self.document(DocumentType.RECEIPT, {"quantity": Decimal("1")})
        with self.assertRaises(ValidationError):
            close_period(warehouse=self.store, until=TODAY, actor=self.admin)

    def test_cancel_still_works_after_close(self):
        receipt = self.receive("2")
        close_period(warehouse=self.store, until=TODAY, actor=self.admin)
        reversal = cancel_document(document=receipt, actor=self.admin, reason="مكرر")
        self.assertEqual(reversal.date, timezone.localdate())

    def test_user_without_grant_cannot_close(self):
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        with self.assertRaises(PermissionDenied):
            close_period(warehouse=self.store, until=TODAY, actor=clerk)


class PeriodReopenTests(InventoryTestCase):
    def test_reopen_lets_the_old_day_through_again(self):
        close_period(warehouse=self.store, until=TODAY, actor=self.admin)
        receipt = self.document(DocumentType.RECEIPT, {"quantity": Decimal("1"), "unit_cost": Decimal("5")})
        with self.assertRaises(ValidationError):
            approve_document(document=receipt, actor=self.admin)
        closing = reopen_period(warehouse=self.store, actor=self.admin, reason="استلام متأخر من المورد")
        self.assertIsNotNone(closing.reopened_at)
        self.assertIsNone(closed_until(self.store))
        approve_document(document=receipt, actor=self.admin)
        close_period(warehouse=self.store, until=TODAY, actor=self.admin)
        self.assertEqual(closed_until(self.store), TODAY)

    def test_reopen_needs_a_reason_and_a_closed_period(self):
        with self.assertRaises(ValidationError):
            reopen_period(warehouse=self.store, actor=self.admin, reason="سبب")
        close_period(warehouse=self.store, until=TODAY, actor=self.admin)
        with self.assertRaises(ValidationError):
            reopen_period(warehouse=self.store, actor=self.admin, reason="  ")

    def test_closing_rights_do_not_reopen(self):
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        close_period(warehouse=self.store, until=TODAY, actor=self.admin)
        with self.assertRaises(PermissionDenied):
            reopen_period(warehouse=self.store, actor=clerk, reason="سبب")
