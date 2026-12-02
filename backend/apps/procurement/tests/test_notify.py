from django.contrib.auth import get_user_model

from apps.notifications.models import NotificationDelivery
from apps.procurement.purchase_requests import convert_to_order, review_request, submit_request
from apps.procurement.services import approve_order

from .test_orders import OrderTestCase


class ProcurementNotificationTests(OrderTestCase):
    """إشعارات المشتريات تصل عبر نظام إشعارات الجامعة."""

    def setUp(self):
        super().setUp()
        self.teacher = get_user_model().objects.create_user(username="teacher", password="pass12345", is_superuser=True)

    def requested(self, approve=True, note=""):
        request = submit_request(
            actor=self.teacher, warehouse=self.store, reason="للمختبر", lines=[{"item": self.chair, "quantity": "2"}]
        )
        with self.captureOnCommitCallbacks(execute=True):
            review_request(purchase_request=request, actor=self.admin, approve=approve, note=note)
        return request

    def delivered_to(self, user):
        return NotificationDelivery.objects.filter(recipient=user).select_related("notification")

    def test_requester_hears_the_decision(self):
        self.requested(approve=False, note="متوفرة في مخزن الكلية")
        notice = self.delivered_to(self.teacher).get().notification
        self.assertTrue(notice.is_system)
        self.assertTrue(notice.title.startswith("رُفض"))
        self.assertIn("متوفرة في مخزن الكلية", notice.body)

    def test_requester_hears_when_the_goods_arrive(self):
        request = self.requested()
        order = convert_to_order(
            purchase_request=request, actor=self.admin, supplier=self.supplier, receipt_method=self.purchase,
            prices={request.lines.get().pk: "25"},
        )
        order = approve_order(order=order, actor=self.admin)
        with self.captureOnCommitCallbacks(execute=True):
            self.receive(order, "2")
        titles = [d.notification.title for d in self.delivered_to(self.teacher)]
        self.assertEqual(len(titles), 2)
        self.assertTrue(any(self.store.name_ar in title for title in titles))
        self.assertFalse(self.delivered_to(self.admin).exists())

    def test_order_without_requests_tells_nobody(self):
        with self.captureOnCommitCallbacks(execute=True):
            self.receive(self.order(), "1")
        self.assertFalse(NotificationDelivery.objects.exists())
