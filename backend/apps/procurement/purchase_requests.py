"""Purchase requests: an employee asks for materials, a reviewer decides, and an approved request becomes a draft
purchase order. Every check runs against the request's warehouse, like the orders."""

from decimal import Decimal, InvalidOperation

from django.core.exceptions import ValidationError
from django.db import transaction
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.inventory.models import Item

from . import codes, signals
from .models import PurchaseRequest, RequestState
from .services import create_order


def _lock(purchase_request):
    return PurchaseRequest.objects.select_for_update().get(pk=purchase_request.pk)


def _clean_lines(lines):
    if not lines:
        raise ValidationError("يجب أن يحتوي الطلب على مادة واحدة على الأقل.")
    cleaned = []
    for number, line in enumerate(lines, start=1):
        item, description = line.get("item"), (line.get("description") or "").strip()
        if bool(item) == bool(description):
            raise ValidationError(f"السطر {number}: اختر مادة من الكتالوج أو اكتب وصف المادة غير الموجودة، وليس الاثنين.")
        try:
            quantity = Decimal(str(line.get("quantity")))
        except (InvalidOperation, TypeError):
            raise ValidationError(f"السطر {number}: الكمية غير صالحة.")
        if quantity <= 0:
            raise ValidationError(f"السطر {number}: يجب أن تكون الكمية أكبر من صفر.")
        cleaned.append({"item": item, "description": description[:255], "quantity": quantity})
    return cleaned


def submit_request(*, actor, warehouse, reason, lines, request=None):
    """lines: [{"item": Item or None, "description": "...", "quantity": "2"}]."""
    engine.require(actor, codes.REQUEST_PURCHASE, warehouse, request=request)
    if not (reason or "").strip():
        raise ValidationError("يجب كتابة سبب الطلب.")
    lines = _clean_lines(lines)
    with transaction.atomic():
        purchase_request = PurchaseRequest.objects.create(warehouse=warehouse, reason=reason.strip(), requested_by=actor)
        for line in lines:
            purchase_request.lines.create(**line)
        record_event(AuditLog.Action.CREATE, actor=actor, target=purchase_request, request=request)
    return purchase_request


def withdraw_request(*, purchase_request, actor, request=None):
    """The requester takes back a request nobody has reviewed yet."""
    with transaction.atomic():
        purchase_request = _lock(purchase_request)
        if purchase_request.requested_by_id != actor.pk:
            raise ValidationError("يسحب الطلبَ من قدّمه فقط.")
        if purchase_request.state != RequestState.SUBMITTED:
            raise ValidationError("لا يُسحب إلا طلب لم تتم مراجعته بعد.")
        purchase_request.state = RequestState.WITHDRAWN
        purchase_request.save(update_fields=["state", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE, actor=actor, target=purchase_request, request=request,
            changes={"operation": "withdraw"},
        )
    return purchase_request


def review_request(*, purchase_request, actor, approve, note="", request=None):
    """Approve or reject a submitted request. A rejection must say why."""
    with transaction.atomic():
        purchase_request = _lock(purchase_request)
        engine.require(actor, codes.REVIEW_REQUEST, purchase_request.warehouse, request=request, lock=True)
        if purchase_request.state != RequestState.SUBMITTED:
            raise ValidationError("تمت مراجعة هذا الطلب مسبقًا.")
        note = (note or "").strip()
        if not approve and not note:
            raise ValidationError("يجب كتابة سبب الرفض.")
        purchase_request.state = RequestState.APPROVED if approve else RequestState.REJECTED
        purchase_request.reviewed_by = actor
        purchase_request.reviewed_at = timezone.now()
        purchase_request.review_note = note
        purchase_request.save(update_fields=["state", "reviewed_by", "reviewed_at", "review_note", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE, actor=actor, target=purchase_request, request=request,
            changes={"operation": "approve" if approve else "reject", "note": note},
        )
        transaction.on_commit(
            lambda: signals.request_reviewed.send(sender=PurchaseRequest, purchase_request=purchase_request)
        )
    return purchase_request


def convert_to_order(
    *, purchase_request, actor, supplier, receipt_method, prices, items=None, date=None, request=None
):
    """Turn an approved request into a draft purchase order (not approved: the order keeps its own approval).
    prices is {line_id: unit price}; items is {line_id: Item} for lines that were only described, because an
    order can only buy catalogue materials."""
    items = items or {}
    with transaction.atomic():
        purchase_request = _lock(purchase_request)
        engine.require(actor, codes.REVIEW_REQUEST, purchase_request.warehouse, request=request, lock=True)
        if purchase_request.state != RequestState.APPROVED:
            raise ValidationError("يُحوَّل إلى أمر شراء الطلبُ الموافق عليه فقط.")
        order_lines = []
        for line in purchase_request.lines.select_related("item"):
            item = line.item or items.get(line.pk)
            if item is None:
                raise ValidationError(
                    f"«{line.description}» غير موجودة في الكتالوج: أضفها مادةً أولًا ثم اخترها لهذا السطر."
                )
            if not isinstance(item, Item):
                raise ValidationError("مادة غير صالحة.")
            if line.item is None:
                line.item = item
                line.save(update_fields=["item", "updated_at"])
            try:
                price = Decimal(str(prices[line.pk]))
            except (KeyError, InvalidOperation, TypeError):
                raise ValidationError(f"«{item.name_ar}»: يجب تحديد سعر الوحدة.")
            if price < 0:
                raise ValidationError(f"«{item.name_ar}»: لا يجوز أن يكون السعر سالبًا.")
            order_lines.append({"item": item, "quantity": line.quantity, "unit_price": price})
        order = create_order(
            actor=actor,
            lines=order_lines,
            request=request,
            supplier=supplier,
            warehouse=purchase_request.warehouse,
            receipt_method=receipt_method,
            date=date or timezone.localdate(),
            notes=f"من {purchase_request}: {purchase_request.reason}"[:2000],
        )
        purchase_request.state = RequestState.ORDERED
        purchase_request.order = order
        purchase_request.save(update_fields=["state", "order", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE, actor=actor, target=purchase_request, request=request,
            changes={"operation": "order", "order": order.pk},
        )
    return order
