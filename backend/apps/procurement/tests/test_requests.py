from decimal import Decimal

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied, ValidationError
from rest_framework.test import APIClient

from apps.inventory.models import Category, Item

from .. import signals
from ..models import OrderState, RequestState
from ..purchase_requests import convert_to_order, review_request, submit_request, withdraw_request
from ..services import approve_order
from .test_orders import OrderTestCase


class PurchaseRequestTests(OrderTestCase):
    def ask(self, *lines, actor=None):
        return submit_request(
            actor=actor or self.admin, warehouse=self.store, reason="نحتاجها للقاعة الجديدة",
            lines=list(lines) or [{"item": self.chair, "quantity": "4"}],
        )

    def test_request_flows_into_a_draft_order(self):
        request = self.ask({"item": self.chair, "quantity": "4"}, {"description": "سبورة ذكية", "quantity": "1"})
        review_request(purchase_request=request, actor=self.admin, approve=True)
        board = Item.objects.create(code="13401-050", name_ar="سبورة ذكية", category=Category.objects.get(code="13401"))
        chair_line, board_line = request.lines.order_by("id")
        order = convert_to_order(
            purchase_request=request, actor=self.admin, supplier=self.supplier, receipt_method=self.purchase,
            prices={chair_line.pk: "25", board_line.pk: "900"}, items={board_line.pk: board},
        )
        request.refresh_from_db()
        self.assertEqual((request.state, request.order), (RequestState.ORDERED, order))
        self.assertEqual(order.state, OrderState.DRAFT)
        self.assertEqual(
            sorted((line.item.name_ar, line.quantity) for line in order.lines.all()),
            [("سبورة ذكية", Decimal("1")), ("كرسي مكتبي", Decimal("4"))],
        )

    def test_line_needs_an_item_or_a_description(self):
        with self.assertRaises(ValidationError):
            self.ask({"quantity": "1"})
        with self.assertRaises(ValidationError):
            self.ask({"item": self.chair, "description": "كرسي", "quantity": "1"})
        with self.assertRaises(ValidationError):
            self.ask({"item": self.chair, "quantity": "0"})

    def test_described_line_must_get_an_item_before_ordering(self):
        request = self.ask({"description": "طابعة ليزرية", "quantity": "1"})
        review_request(purchase_request=request, actor=self.admin, approve=True)
        with self.assertRaises(ValidationError):
            convert_to_order(
                purchase_request=request, actor=self.admin, supplier=self.supplier, receipt_method=self.purchase,
                prices={request.lines.get().pk: "100"},
            )

    def test_reject_needs_a_reason_and_ends_the_request(self):
        request = self.ask()
        with self.assertRaises(ValidationError):
            review_request(purchase_request=request, actor=self.admin, approve=False)
        review_request(purchase_request=request, actor=self.admin, approve=False, note="متوفرة في مخزن الكلية")
        request.refresh_from_db()
        self.assertEqual(request.state, RequestState.REJECTED)
        with self.assertRaises(ValidationError):
            convert_to_order(
                purchase_request=request, actor=self.admin, supplier=self.supplier, receipt_method=self.purchase,
                prices={},
            )

    def test_only_the_requester_withdraws_and_only_before_review(self):
        request = self.ask()
        other = get_user_model().objects.create_user(username="other", password="pass12345", is_superuser=True)
        with self.assertRaises(ValidationError):
            withdraw_request(purchase_request=request, actor=other)
        withdraw_request(purchase_request=request, actor=self.admin)
        request.refresh_from_db()
        self.assertEqual(request.state, RequestState.WITHDRAWN)
        with self.assertRaises(ValidationError):
            review_request(purchase_request=request, actor=self.admin, approve=True)

    def test_without_permission_nothing_is_requested_or_reviewed(self):
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        with self.assertRaises(PermissionDenied):
            self.ask(actor=clerk)
        request = self.ask()
        with self.assertRaises(PermissionDenied):
            review_request(purchase_request=request, actor=clerk, approve=True)

    def test_receipt_tells_the_requesters(self):
        heard = []

        def listener(sender, order, receipt, requesters, **kwargs):
            heard.append((order.pk, receipt.document.number, [user.pk for user in requesters]))

        signals.goods_received.connect(listener)
        self.addCleanup(signals.goods_received.disconnect, listener)

        request = self.ask()
        review_request(purchase_request=request, actor=self.admin, approve=True)
        order = convert_to_order(
            purchase_request=request, actor=self.admin, supplier=self.supplier, receipt_method=self.purchase,
            prices={request.lines.get().pk: "25"},
        )
        order = approve_order(order=order, actor=self.admin)
        with self.captureOnCommitCallbacks(execute=True):
            self.receive(order, "4")
        self.assertEqual(len(heard), 1)
        self.assertEqual(heard[0][0], order.pk)
        self.assertEqual(heard[0][2], [self.admin.pk])

    def test_review_is_announced(self):
        heard = []

        def listener(sender, purchase_request, **kwargs):
            heard.append(purchase_request.state)

        signals.request_reviewed.connect(listener)
        self.addCleanup(signals.request_reviewed.disconnect, listener)
        with self.captureOnCommitCallbacks(execute=True):
            review_request(purchase_request=self.ask(), actor=self.admin, approve=True)
        self.assertEqual(heard, [RequestState.APPROVED])


class PurchaseRequestApiTests(OrderTestCase):
    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)

    def test_full_flow_over_the_api(self):
        response = self.api.post(
            "/api/procurement/requests/",
            {
                "warehouse": self.store.pk, "reason": "نفدت الكراسي",
                "lines": [{"item": self.chair.pk, "quantity": "3"}, {"description": "حامل عرض", "quantity": "1"}],
            },
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        request_id = response.data["id"]
        self.assertEqual(response.data["state"], RequestState.SUBMITTED)

        response = self.api.post(f"/api/procurement/requests/{request_id}/approve/", {}, format="json")
        self.assertEqual(response.data["state"], RequestState.APPROVED)

        stand = Item.objects.create(code="13401-060", name_ar="حامل عرض", category=Category.objects.get(code="13401"))
        lines = {line["description"] or "chair": line["id"] for line in response.data["lines"]}
        response = self.api.post(
            f"/api/procurement/requests/{request_id}/order/",
            {
                "supplier": self.supplier.pk, "receipt_method": self.purchase.pk,
                "lines": [
                    {"line": lines["chair"], "unit_price": "25"},
                    {"line": lines["حامل عرض"], "unit_price": "60", "item": stand.pk},
                ],
            },
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        detail = self.api.get(f"/api/procurement/requests/{request_id}/").data
        self.assertEqual(detail["order"], response.data["order"])
        self.assertEqual(detail["state"], RequestState.ORDERED)

    def test_catalogue_shows_what_is_missing(self):
        self.receive_stock = super(OrderTestCase, self).receive
        self.receive_stock("2")
        paper = Item.objects.create(code="13405-001", name_ar="ورق طباعة", category=Category.objects.get(code="13405"))
        url = "/api/procurement/requests/catalogue/"
        everything = self.api.get(url, {"warehouse": self.store.pk}).data["results"]
        self.assertEqual({row["item"]: row["on_hand"] for row in everything}[self.chair.pk], "2.000")
        missing = self.api.get(url, {"warehouse": self.store.pk, "available": "false"}).data["results"]
        self.assertEqual([row["item"] for row in missing], [paper.pk])
        found = self.api.get(url, {"warehouse": self.store.pk, "search": "ورق"}).data["results"]
        self.assertEqual([row["item"] for row in found], [paper.pk])
        self.assertEqual(self.api.get(url).status_code, 400)

    def test_employee_sees_only_own_requests(self):
        submit_request(actor=self.admin, warehouse=self.store, reason="x", lines=[{"item": self.chair, "quantity": 1}])
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        self.api.force_authenticate(clerk)
        self.assertEqual(self.api.get("/api/procurement/requests/").data["count"], 0)
