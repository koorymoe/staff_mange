from decimal import Decimal

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied, ValidationError
from rest_framework.test import APIClient

from apps.inventory.models import ReceiptMethod, Supplier
from apps.inventory.models.choices import DocumentState, DocumentType
from apps.inventory.services import balances
from apps.inventory.services.documents import cancel_document
from apps.inventory.tests.test_documents import TODAY, InventoryTestCase

from ..models import OrderState
from ..services import (
    approve_order, cancel_order, cancel_receipt, close_order, create_order, receive_order,
)


class OrderTestCase(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.supplier = Supplier.objects.create(code="S1", name_ar="شركة النور")
        self.purchase = ReceiptMethod.objects.get(code="PURCHASE")

    def order(self, quantity="10", price="25"):
        order = create_order(
            actor=self.admin,
            lines=[{"item": self.chair, "quantity": Decimal(quantity), "unit_price": Decimal(price)}],
            supplier=self.supplier,
            warehouse=self.store,
            receipt_method=self.purchase,
            date=TODAY,
        )
        return approve_order(order=order, actor=self.admin)

    def receive(self, order, quantity, reference="INV-1"):
        line = order.lines.get()
        return receive_order(
            order=order, actor=self.admin, quantities={line.pk: quantity}, date=TODAY, reference_number=reference
        )


class PurchaseOrderTests(OrderTestCase):
    def test_approve_numbers_the_order(self):
        order = self.order()
        self.assertEqual(order.number, "PO/2026/0001")
        self.assertEqual(order.state, OrderState.APPROVED)

    def test_partial_then_full_delivery(self):
        order = self.order("10", "25")
        receipt = self.receive(order, "4")
        document = receipt.document
        self.assertEqual(document.doc_type, DocumentType.RECEIPT)
        self.assertEqual(document.state, DocumentState.APPROVED)
        self.assertEqual(document.receipt_method, self.purchase)
        self.assertEqual(document.supplier, self.supplier)
        self.assertEqual(document.source, "أمر شراء PO/2026/0001")
        self.assertEqual(document.lines.get().unit_cost, Decimal("25.00"))
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("4"))
        order.refresh_from_db()
        self.assertEqual(order.state, OrderState.APPROVED)
        self.assertEqual(order.lines.get().remaining, Decimal("6"))

        self.receive(order, "6", reference="INV-2")
        order.refresh_from_db()
        self.assertEqual(order.state, OrderState.CLOSED)
        self.assertIsNone(order.closed_by)
        self.chair.refresh_from_db()
        self.assertEqual(self.chair.average_cost, Decimal("25.00"))

    def test_over_delivery_is_refused_and_writes_nothing(self):
        order = self.order("5")
        with self.assertRaises(ValidationError):
            self.receive(order, "6")
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("0"))
        self.assertEqual(order.lines.get().received_quantity, Decimal("0"))

    def test_method_rules_still_apply_through_the_order(self):
        order = self.order()
        with self.assertRaises(ValidationError):
            self.receive(order, "1", reference="")
        self.assertFalse(order.receipts.exists())

    def test_draft_order_cannot_be_received(self):
        draft = create_order(
            actor=self.admin,
            lines=[{"item": self.chair, "quantity": Decimal("1"), "unit_price": Decimal("1")}],
            supplier=self.supplier, warehouse=self.store, receipt_method=self.purchase, date=TODAY,
        )
        with self.assertRaises(ValidationError):
            receive_order(order=draft, actor=self.admin, quantities={draft.lines.get().pk: "1"})

    def test_cancel_receipt_gives_the_quantity_back(self):
        order = self.order("4")
        receipt = self.receive(order, "4")
        order.refresh_from_db()
        self.assertEqual(order.state, OrderState.CLOSED)
        with self.assertRaises(ValidationError):
            cancel_document(document=receipt.document, actor=self.admin, reason="مباشر")
        cancel_receipt(receipt=receipt, actor=self.admin, reason="مواد مخالفة للمواصفات")
        order.refresh_from_db()
        self.assertEqual(order.state, OrderState.APPROVED)
        self.assertEqual(order.lines.get().remaining, Decimal("4"))
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("0"))
        with self.assertRaises(ValidationError):
            cancel_receipt(receipt=receipt, actor=self.admin, reason="مرة ثانية")

    def test_cancel_only_before_delivery_then_close(self):
        order = self.order("10")
        self.receive(order, "3")
        with self.assertRaises(ValidationError):
            cancel_order(order=order, actor=self.admin, reason="ما نحتاجه")
        close_order(order=order, actor=self.admin, reason="المورد ما يكدر يجهز الباقي")
        order.refresh_from_db()
        self.assertEqual(order.state, OrderState.CLOSED)
        self.assertEqual(order.closed_by, self.admin)
        with self.assertRaises(ValidationError):
            self.receive(order, "1")

        untouched = self.order()
        cancel_order(order=untouched, actor=self.admin, reason="تكرار")
        untouched.refresh_from_db()
        self.assertEqual(untouched.state, OrderState.CANCELLED)

    def test_user_without_grant_is_refused(self):
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        draft = create_order(
            actor=clerk,
            lines=[{"item": self.chair, "quantity": Decimal("1"), "unit_price": Decimal("1")}],
            supplier=self.supplier, warehouse=self.store, receipt_method=self.purchase, date=TODAY,
        )
        with self.assertRaises(PermissionDenied):
            approve_order(order=draft, actor=clerk)


class PurchaseOrderApiTests(OrderTestCase):
    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)

    def test_order_flow(self):
        response = self.api.post(
            "/api/procurement/orders/",
            {
                "supplier": self.supplier.pk, "warehouse": self.store.pk, "receipt_method": self.purchase.pk,
                "date": str(TODAY), "lines": [{"item": self.chair.pk, "quantity": "5", "unit_price": "12"}],
            },
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        order_id = response.data["id"]
        line_id = response.data["lines"][0]["id"]
        response = self.api.post(f"/api/procurement/orders/{order_id}/approve/")
        self.assertEqual(response.data["number"], "PO/2026/0001")

        response = self.api.post(
            f"/api/procurement/orders/{order_id}/receive/",
            {"lines": [{"line": line_id, "quantity": "5"}], "reference_number": "F-1", "date": str(TODAY)},
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["document_number"], "IN/2026/0001")
        receipt_id = response.data["id"]
        self.assertEqual(self.api.get(f"/api/procurement/orders/{order_id}/").data["state"], OrderState.CLOSED)

        response = self.api.post(f"/api/procurement/receipts/{receipt_id}/cancel/", {"reason": "غلط"}, format="json")
        self.assertEqual(response.status_code, 200, response.data)
        self.assertTrue(response.data["is_cancelled"])

    def test_bad_receive_payload_is_a_400(self):
        order = self.order()
        url = f"/api/procurement/orders/{order.pk}/receive/"
        self.assertEqual(self.api.post(url, {"lines": "x"}, format="json").status_code, 400)
        self.assertEqual(self.api.post(url, {"lines": [{"line": "a"}]}, format="json").status_code, 400)
        line = order.lines.get().pk
        self.assertEqual(
            self.api.post(url, {"lines": [{"line": line, "quantity": "abc"}]}, format="json").status_code, 400
        )

    def test_orders_are_hidden_without_view_order(self):
        self.order()
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        api = APIClient()
        api.force_authenticate(clerk)
        self.assertEqual(api.get("/api/procurement/orders/").data["count"], 0)


class PurchaseOrderAdminTests(OrderTestCase):
    def test_receive_remaining_from_admin_needs_reference_when_the_method_does(self):
        self.admin.is_staff = True
        self.admin.save()
        self.client.force_login(self.admin)
        donation = ReceiptMethod.objects.get(code="DONATION")
        order = create_order(
            actor=self.admin,
            lines=[{"item": self.chair, "quantity": Decimal("3"), "unit_price": Decimal("0")}],
            supplier=self.supplier, warehouse=self.store, receipt_method=donation, date=TODAY,
        )
        approve_order(order=order, actor=self.admin)
        self.client.post(
            "/admin/procurement/purchaseorder/",
            {"action": "receive_remaining", "_selected_action": [order.pk]},
            follow=True,
        )
        order.refresh_from_db()
        self.assertEqual(order.state, OrderState.CLOSED)
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("3"))
