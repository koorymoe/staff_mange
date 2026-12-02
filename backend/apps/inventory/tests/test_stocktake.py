from decimal import Decimal

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied, ValidationError

from ..models import StockCount
from ..models.choices import CountState, DocumentState, DocumentType
from ..services import balances
from ..services.documents import approve_document, cancel_document
from ..services.stocktake import post_count, record_counts, start_count
from .test_documents import TODAY, InventoryTestCase


class StocktakeTests(InventoryTestCase):
    def count(self):
        return start_count(warehouse=self.store, actor=self.admin, date=TODAY)

    def test_start_snapshots_what_the_system_holds(self):
        self.receive("5")
        count = self.count()
        line = count.lines.get()
        self.assertEqual(line.item, self.chair)
        self.assertEqual(line.system_quantity, Decimal("5"))
        self.assertIsNone(line.counted_quantity)

    def test_shortage_posts_a_decrease_adjustment(self):
        self.receive("5", cost="100")
        count = self.count()
        record_counts(count=count, counts={self.chair.pk: "3"}, actor=self.admin)
        count = post_count(count=count, actor=self.admin)
        self.assertEqual(count.state, CountState.POSTED)
        self.assertEqual(count.adjustment.doc_type, DocumentType.ADJUSTMENT)
        self.assertEqual(count.adjustment.state, DocumentState.APPROVED)
        self.assertEqual(count.adjustment.number, "ADJ/2026/0001")
        line = count.adjustment.lines.get()
        self.assertTrue(line.is_decrease)
        self.assertEqual(line.quantity, Decimal("2"))
        self.assertEqual(line.unit_cost, Decimal("100.00"))
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("3"))

    def test_surplus_posts_an_increase_adjustment(self):
        self.receive("2")
        count = self.count()
        record_counts(count=count, counts={self.chair.pk: "4"}, actor=self.admin)
        post_count(count=count, actor=self.admin)
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("4"))

    def test_no_difference_posts_without_a_document(self):
        self.receive("2")
        count = self.count()
        record_counts(count=count, counts={self.chair.pk: "2"}, actor=self.admin)
        count = post_count(count=count, actor=self.admin)
        self.assertEqual(count.state, CountState.POSTED)
        self.assertIsNone(count.adjustment)

    def test_every_line_must_be_counted(self):
        self.receive("2")
        count = self.count()
        with self.assertRaises(ValidationError):
            post_count(count=count, actor=self.admin)

    def test_stock_that_moved_during_the_count_is_refused(self):
        self.receive("2")
        count = self.count()
        record_counts(count=count, counts={self.chair.pk: "2"}, actor=self.admin)
        self.receive("1")
        with self.assertRaises(ValidationError):
            post_count(count=count, actor=self.admin)
        count.refresh_from_db()
        self.assertEqual(count.state, CountState.DRAFT)

    def test_posted_count_is_final(self):
        self.receive("2")
        count = self.count()
        record_counts(count=count, counts={self.chair.pk: "1"}, actor=self.admin)
        count = post_count(count=count, actor=self.admin)
        with self.assertRaises(ValidationError):
            record_counts(count=count, counts={self.chair.pk: "2"}, actor=self.admin)
        with self.assertRaises(ValidationError):
            post_count(count=count, actor=self.admin)
        with self.assertRaises(ValidationError):
            cancel_document(document=count.adjustment, actor=self.admin, reason="غلط")

    def test_shortage_beyond_stock_cannot_be_approved_by_hand(self):
        self.receive("1")
        adjustment = self.document(DocumentType.ADJUSTMENT, {"quantity": Decimal("2"), "is_decrease": True})
        with self.assertRaises(ValidationError):
            approve_document(document=adjustment, actor=self.admin)

    def test_user_without_grant_cannot_count(self):
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        with self.assertRaises(PermissionDenied):
            start_count(warehouse=self.store, actor=clerk, date=TODAY)
        self.assertFalse(StockCount.objects.exists())


class StocktakeAdminTests(InventoryTestCase):
    def test_add_count_and_post_from_admin(self):
        self.admin.is_staff = True
        self.admin.save()
        self.client.force_login(self.admin)
        self.receive("3")
        response = self.client.post(
            "/admin/inventory/stockcount/add/",
            {
                "warehouse": self.store.pk, "date": str(TODAY), "scope": "ALL", "notes": "",
                "lines-TOTAL_FORMS": "0", "lines-INITIAL_FORMS": "0",
            },
        )
        self.assertEqual(response.status_code, 302)
        count = StockCount.objects.get()
        self.assertEqual(count.lines.get().system_quantity, Decimal("3"))
        record_counts(count=count, counts={self.chair.pk: "3"}, actor=self.admin)
        self.client.post(
            "/admin/inventory/stockcount/", {"action": "post_selected", "_selected_action": [count.pk]}, follow=True
        )
        count.refresh_from_db()
        self.assertEqual(count.state, CountState.POSTED)

    def test_close_period_from_admin_shows_form_errors(self):
        self.admin.is_staff = True
        self.admin.save()
        self.client.force_login(self.admin)
        self.document(DocumentType.RECEIPT, {"quantity": Decimal("1")})
        response = self.client.post(
            "/admin/inventory/periodclose/add/", {"warehouse": self.store.pk, "closed_until": str(TODAY), "notes": ""}
        )
        self.assertEqual(response.status_code, 200)
        self.assertContains(response, "مسودة غير معتمدة")
