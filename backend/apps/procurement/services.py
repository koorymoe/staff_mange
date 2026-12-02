from decimal import Decimal

from django.core.exceptions import ValidationError
from django.db import transaction
from django.db.models import F
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.inventory.models import StockDocument
from apps.inventory.models.choices import DocumentType
from apps.inventory.services.documents import approve_document, cancel_document

from . import codes, signals
from .models import OrderSequence, OrderState, PurchaseOrder, PurchaseOrderLine, PurchaseReceipt


def next_order_number(year):
    """PO/2026/0001. Must run inside transaction.atomic()."""
    sequence, _ = OrderSequence.objects.select_for_update().get_or_create(year=year)
    sequence.last_number += 1
    sequence.save(update_fields=["last_number", "updated_at"])
    return f"PO/{year}/{sequence.last_number:04d}"


def _lock(order):
    return PurchaseOrder.objects.select_for_update().get(pk=order.pk)


def create_order(*, actor, lines, request=None, **fields):
    """Save a draft order with its lines. It commits nothing until approved."""
    if not lines:
        raise ValidationError("يجب أن يحتوي أمر الشراء على سطر واحد على الأقل.")
    with transaction.atomic():
        order = PurchaseOrder.objects.create(created_by=actor, **fields)
        for line in lines:
            order.lines.create(**line)
        record_event(AuditLog.Action.CREATE, actor=actor, target=order, request=request)
        return order


def approve_order(*, order, actor, request=None):
    with transaction.atomic():
        order = _lock(order)
        if order.state != OrderState.DRAFT:
            raise ValidationError("يُعتمد أمر الشراء وهو مسودة فقط.")
        engine.require(actor, codes.APPROVE_ORDER, order.warehouse, request=request, lock=True)
        if not order.lines.exists():
            raise ValidationError("لا يحتوي أمر الشراء على أسطر.")
        if not order.receipt_method.is_active:
            raise ValidationError({"receipt_method": f"طريقة الإدخال «{order.receipt_method}» موقوفة."})
        if not order.supplier.is_active:
            raise ValidationError({"supplier": f"المورد «{order.supplier}» موقوف."})
        order.number = next_order_number(order.date.year)
        order.state = OrderState.APPROVED
        order.approved_by = actor
        order.approved_at = timezone.now()
        order.save(update_fields=["number", "state", "approved_by", "approved_at", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE,
            actor=actor,
            target=order,
            request=request,
            changes={"operation": "approve", "number": order.number},
        )
        return order


def receive_order(
    *, order, actor, quantities, serials=None, batches=None, date=None, reference_number="", reference_date=None,
    request=None,
):
    """Record a delivery. quantities is {order_line_id: quantity}; serials is {order_line_id: "SN1\nSN2"} for
    serial-tracked items; batches is {order_line_id: (batch_number, expiry_date)} for batch-tracked ones. The stock comes in through an ordinary
    inventory receipt, approved here, so every inventory rule (method, period, permission) still applies."""
    with transaction.atomic():
        order = _lock(order)
        if order.state != OrderState.APPROVED:
            raise ValidationError("يُستلم على أمر شراء معتمد ومفتوح فقط.")
        engine.require(actor, codes.RECEIVE_ORDER, order.warehouse, request=request, lock=True)
        lines = {line.pk: line for line in PurchaseOrderLine.objects.select_for_update().filter(order=order)}
        received = []
        for line_id, quantity in quantities.items():
            line = lines.get(line_id)
            if line is None:
                raise ValidationError(f"السطر {line_id} لا يتبع هذا الأمر.")
            quantity = Decimal(str(quantity))
            if quantity <= 0:
                continue
            if quantity > line.remaining:
                raise ValidationError(
                    f"«{line.item.name_ar}»: المتبقي {line.remaining} فقط، والمستلم {quantity}."
                )
            received.append((line, quantity))
        if not received:
            raise ValidationError("لم تُحدَّد أي كمية مستلمة.")

        document = StockDocument.objects.create(
            doc_type=DocumentType.RECEIPT,
            date=date or timezone.localdate(),
            warehouse=order.warehouse,
            receipt_method=order.receipt_method,
            supplier=order.supplier,
            reference_number=reference_number,
            reference_date=reference_date,
            source=f"أمر شراء {order.number}",
            notes=f"استلام على {order}",
            created_by=actor,
        )
        for line, quantity in received:
            document.lines.create(
                item=line.item,
                quantity=quantity,
                unit_cost=line.unit_price,
                serial_numbers=(serials or {}).get(line.pk, ""),
                batch_number=(batches or {}).get(line.pk, ("", None))[0],
                expiry_date=(batches or {}).get(line.pk, ("", None))[1],
            )
        document = approve_document(document=document, actor=actor, request=request)

        receipt = PurchaseReceipt.objects.create(order=order, document=document)
        for line, quantity in received:
            receipt.lines.create(order_line=line, quantity=quantity)
            PurchaseOrderLine.objects.filter(pk=line.pk).update(received_quantity=F("received_quantity") + quantity)

        if not any(line.remaining > 0 for line in PurchaseOrderLine.objects.filter(order=order)):
            order.state = OrderState.CLOSED
            order.closed_at = timezone.now()
            order.save(update_fields=["state", "closed_at", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE,
            actor=actor,
            target=order,
            request=request,
            changes={"operation": "receive", "document": document.number},
        )
        requesters = list({r.requested_by for r in order.requests.select_related("requested_by")})
        transaction.on_commit(
            lambda: signals.goods_received.send(
                sender=PurchaseOrder, order=order, receipt=receipt, requesters=requesters
            )
        )
        return receipt


def cancel_receipt(*, receipt, actor, reason, request=None):
    """Undo a delivery: cancel its inventory receipt and give the quantities back to the order."""
    with transaction.atomic():
        order = _lock(receipt.order)
        receipt = PurchaseReceipt.objects.select_for_update().get(pk=receipt.pk)
        if receipt.is_cancelled:
            raise ValidationError("الاستلام ملغى مسبقًا.")
        if order.state == OrderState.CLOSED and order.closed_by_id:
            raise ValidationError("أُغلق الأمر يدويًا، لذا لا يمكن إرجاع كميات إليه.")
        engine.require(actor, codes.RECEIVE_ORDER, order.warehouse, request=request, lock=True)
        cancel_document(document=receipt.document, actor=actor, reason=reason, request=request, from_source=True)
        for row in receipt.lines.all():
            PurchaseOrderLine.objects.filter(pk=row.order_line_id).update(
                received_quantity=F("received_quantity") - row.quantity
            )
        receipt.is_cancelled = True
        receipt.save(update_fields=["is_cancelled", "updated_at"])
        if order.state == OrderState.CLOSED:
            order.state = OrderState.APPROVED
            order.closed_at = None
            order.save(update_fields=["state", "closed_at", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE,
            actor=actor,
            target=order,
            request=request,
            changes={"operation": "cancel_receipt", "document": receipt.document.number, "reason": reason.strip()},
        )
        return receipt


def _end(order, *, actor, reason, state, operation, request):
    if not reason or not reason.strip():
        raise ValidationError("يجب كتابة السبب.")
    order.state = state
    order.closed_by = actor
    order.closed_at = timezone.now()
    order.close_reason = reason.strip()
    order.save(update_fields=["state", "closed_by", "closed_at", "close_reason", "updated_at"])
    record_event(
        AuditLog.Action.UPDATE,
        actor=actor,
        target=order,
        request=request,
        changes={"operation": operation, "reason": order.close_reason},
    )
    return order


def cancel_order(*, order, actor, reason, request=None):
    """Cancel an order nothing was delivered on. Once something came in, close it instead."""
    with transaction.atomic():
        order = _lock(order)
        if order.state not in {OrderState.DRAFT, OrderState.APPROVED}:
            raise ValidationError("الأمر مغلق أو ملغى مسبقًا.")
        engine.require(actor, codes.CANCEL_ORDER, order.warehouse, request=request, lock=True)
        if order.receipts.filter(is_cancelled=False).exists():
            raise ValidationError("وصلت مواد على هذا الأمر، لذا لا يمكن إلغاؤه. أغلقه بدلًا من الإلغاء.")
        return _end(order, actor=actor, reason=reason, state=OrderState.CANCELLED, operation="cancel", request=request)


def close_order(*, order, actor, reason, request=None):
    """Stop waiting for what is left, e.g. the supplier cannot deliver the rest."""
    with transaction.atomic():
        order = _lock(order)
        if order.state != OrderState.APPROVED:
            raise ValidationError("يُغلق الأمر المعتمد والمفتوح فقط.")
        engine.require(actor, codes.CANCEL_ORDER, order.warehouse, request=request, lock=True)
        return _end(order, actor=actor, reason=reason, state=OrderState.CLOSED, operation="close", request=request)
