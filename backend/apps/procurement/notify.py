"""إشعارات المشتريات عبر نظام إشعارات الجامعة (إشعار نظام لأشخاص محددين، ولا يتكرر للحدث نفسه):
  استلام مواد أمر شراء → من طلبوا هذه المواد. مراجعة طلب شراء → مقدّم الطلب.
الإشارتان تُرسلان بعد نجاح المعاملة (signals.py)، فلا يصل إشعار عن حدث تراجع."""

from django.dispatch import receiver

from .models import RequestState
from .signals import goods_received, request_reviewed


def _send(user_ids, *, title, body, key, sender):
    from apps.notifications.services import notify_system

    for pk in sorted({pk for pk in user_ids if pk}):
        notify_system(recipients=[pk], title=title, body=body, event_key=f"{key}:{pk}", sender=sender)


@receiver(goods_received)
def tell_requesters_goods_arrived(sender, order, receipt, requesters, **kwargs):
    if not requesters:
        return
    items = "، ".join(
        f"{line.order_line.item.name_ar} ({line.quantity.normalize():f})"
        for line in receipt.lines.select_related("order_line__item")
    )
    _send(
        [user.pk for user in requesters],
        title=f"وصلت المواد التي طلبتها إلى {order.warehouse.name_ar}",
        body=f"استُلمت على {order} بسند الإدخال {receipt.document.number}: {items}.",
        key=f"procurement.receipt:{receipt.pk}",
        sender=receipt.document.created_by,
    )


@receiver(request_reviewed)
def tell_requester_the_decision(sender, purchase_request, **kwargs):
    approved = purchase_request.state == RequestState.APPROVED
    body = f"طلب شراء لمخزن {purchase_request.warehouse.name_ar}."
    if purchase_request.review_note:
        body += f" ملاحظة المراجع: {purchase_request.review_note}"
    _send(
        [purchase_request.requested_by_id],
        title=f"{'تمت الموافقة على' if approved else 'رُفض'} {purchase_request}",
        body=body,
        key=f"procurement.request:{purchase_request.pk}:{purchase_request.state}",
        sender=purchase_request.reviewed_by,
    )
