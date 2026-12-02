from django.core.exceptions import ValidationError
from django.db import transaction
from django.db.models import Q
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.organisation.models import PositionAssignment

from .. import codes
from ..models import Item, StockCount, StockDocument, StockMove
from ..models.choices import DocumentState, DocumentType, ItemCondition
from . import balances, batches, serials
from .periods import check_open
from .numbering import next_number

NEEDS_HOLDER = {DocumentType.ISSUE, DocumentType.LOAN, DocumentType.CUSTODY_TRANSFER, DocumentType.RETURN}
SUPPORTED = {
    DocumentType.OPENING,
    DocumentType.RECEIPT,
    DocumentType.ISSUE,
    DocumentType.LOAN,
    DocumentType.CONSUME,
    DocumentType.CUSTODY_TRANSFER,
    DocumentType.STOCK_TRANSFER,
    DocumentType.RETURN,
    DocumentType.ADJUSTMENT,
    DocumentType.WRITE_OFF,
}


def _holder_unit(profile, date):
    assignment = (
        PositionAssignment.objects.filter(profile=profile, is_active=True, start_date__lte=date)
        .filter(Q(end_date__isnull=True) | Q(end_date__gte=date))
        .order_by("start_date")
        .first()
    )
    return assignment.organisation_unit if assignment else None


def _move(document, line, *, quantity, warehouse=None, holder=None, is_damaged=False, batch=None):
    return StockMove.objects.create(
        document=document,
        line=line,
        date=document.date,
        item=line.item,
        warehouse=warehouse or document.warehouse,
        location=line.location,
        holder=holder,
        batch=batch,
        is_damaged=is_damaged,
        quantity=quantity,
        unit_cost=line.unit_cost,
    )


def _pool(warehouse, holder=None, is_damaged=False):
    """Where stock sits: a warehouse's shelves (holder None), or what a person holds."""
    return {"warehouse": warehouse, "holder": holder, "is_damaged": is_damaged}


def _transfer(document, line, quantity, source, target):
    """Move a quantity from one pool to another; None means it comes from outside or leaves the books.
    A batch-tracked item moves lot by lot, so each lot's balance stays right in both pools."""
    if not batches.is_tracked(line.item):
        parts = [(None, quantity)]
    elif source is None:
        parts = [(batches.incoming(line), quantity)]
    else:
        parts = batches.take(document, line, source, quantity)
    for batch, part in parts:
        if source is not None:
            _move(document, line, quantity=-part, batch=batch, **source)
        if target is not None:
            _move(document, line, quantity=part, batch=batch, **target)


def _check_receipt_method(document):
    """A receipt says how the stock came in, and gives what that method asks for."""
    method = document.receipt_method
    if method is None:
        raise ValidationError({"receipt_method": "يجب تحديد طريقة الإدخال."})
    if not method.is_active:
        raise ValidationError({"receipt_method": f"طريقة الإدخال «{method}» موقوفة."})
    if method.requires_supplier and document.supplier_id is None:
        raise ValidationError({"supplier": f"طريقة «{method}» تتطلب تحديد الجهة المورِّدة."})
    if method.requires_reference and not document.reference_number.strip():
        raise ValidationError({"reference_number": f"طريقة «{method}» تتطلب إدخال رقم الفاتورة أو الكتاب."})


def _check_lines(document, lines):
    if not lines:
        raise ValidationError("لا يحتوي المستند على أسطر.")
    if document.doc_type not in SUPPORTED:
        raise ValidationError(f"اعتماد «{document.get_doc_type_display()}» غير مدعوم بعد.")
    if document.doc_type == DocumentType.RECEIPT:
        _check_receipt_method(document)
    if document.doc_type == DocumentType.STOCK_TRANSFER:
        if document.to_warehouse_id is None or document.to_warehouse_id == document.warehouse_id:
            raise ValidationError({"to_warehouse": "يتطلب التحويل مخزنًا مستلمًا مختلفًا."})
    _check_locations(document, lines)
    for line in lines:
        batches.check_untracked(line)
        if line.pack_unit_id and line.pack_unit.item_id != line.item_id:
            raise ValidationError(f"سطر «{line.item.name_ar}»: وحدة التعبئة «{line.pack_unit.name}» لا تخص هذه المادة.")
        if document.doc_type in NEEDS_HOLDER and line.holder_id is None:
            raise ValidationError(f"سطر «{line.item.name_ar}»: يجب تحديد الموظف.")
        if document.doc_type == DocumentType.CUSTODY_TRANSFER and (
            line.to_holder_id is None or line.to_holder_id == line.holder_id
        ):
            raise ValidationError(f"سطر «{line.item.name_ar}»: يتطلب التحويل موظفًا مستلمًا مختلفًا.")


def _check_stock(document, lines):
    """Refuse an outgoing line the warehouse cannot cover, summing lines of the same item."""
    needed = {}
    for line in lines:
        needed[line.item] = needed.get(line.item, 0) + line.quantity
    for item, quantity in needed.items():
        available = balances.on_hand(item, document.warehouse)
        if quantity > available:
            raise ValidationError(f"الرصيد غير كافٍ لـ «{item.name_ar}»: المطلوب {quantity}، المتوفر {available}.")


def _check_damaged(document, lines):
    needed = {}
    for line in lines:
        needed[line.item] = needed.get(line.item, 0) + line.quantity
    for item, quantity in needed.items():
        available = balances.damaged(item, document.warehouse)
        if quantity > available:
            raise ValidationError(f"التالف من «{item.name_ar}» هو {available} فقط، والمطلوب شطب {quantity}.")


def _check_custody(lines):
    needed = {}
    for line in lines:
        key = (line.holder, line.item)
        needed[key] = needed.get(key, 0) + line.quantity
    for (holder, item), quantity in needed.items():
        held = balances.custody_of(holder, item)
        if quantity > held:
            raise ValidationError(f"ذمة «{holder}» من «{item.name_ar}» هي {held} فقط، والمطلوب {quantity}.")


def _update_average_cost(item, quantity, unit_cost):
    before = balances.total_stock(item)
    total = before + quantity
    if total > 0:
        item.average_cost = ((before * item.average_cost) + (quantity * unit_cost)) / total
        item.save(update_fields=["average_cost", "updated_at"])


def approve_document(*, document, actor, request=None, via_workflow=False):
    """Number the document, write its moves to the ledger and mark it approved. All or nothing.
    via_workflow: آخر موافقة في مسار الموافقات؛ المسار نفسه قرّر من يوافق، فلا يُطلب رمز الاعتماد."""
    with transaction.atomic():
        document = StockDocument.objects.select_for_update().get(pk=document.pk)
        if document.state != (DocumentState.SUBMITTED if via_workflow else DocumentState.DRAFT):
            raise ValidationError("يُعتمد المستند وهو مسودة فقط.")
        if not via_workflow:
            engine.require(actor, codes.APPROVE_DOCUMENT, document.warehouse, request=request, lock=True)
        check_open(document.warehouse, document.date)
        if document.to_warehouse_id:
            check_open(document.to_warehouse, document.date)

        lines = list(document.lines.select_related("item__category", "holder", "pack_unit"))
        _check_lines(document, lines)
        # One lock per item, in id order: two approvals touching the same item wait for each other instead of both
        # reading the same balance and both issuing the last piece.
        list(Item.objects.select_for_update().filter(pk__in={line.item_id for line in lines}).order_by("pk"))
        for line in lines:
            line.item.refresh_from_db(fields=["average_cost"])

        kind = document.doc_type
        if kind in {DocumentType.ISSUE, DocumentType.LOAN, DocumentType.CONSUME, DocumentType.STOCK_TRANSFER}:
            _check_stock(document, lines)
        if kind in {DocumentType.CUSTODY_TRANSFER, DocumentType.RETURN}:
            _check_custody(lines)
        if kind == DocumentType.ADJUSTMENT:
            _check_stock(document, [line for line in lines if line.is_decrease])
        if kind == DocumentType.WRITE_OFF:
            _check_damaged(document, [line for line in lines if line.condition == ItemCondition.DAMAGED])
            _check_stock(document, [line for line in lines if line.condition != ItemCondition.DAMAGED])

        serial_steps = {line.pk: serials.plan(document, line) for line in lines}

        for line in lines:
            q = line.quantity
            store = _pool(document.warehouse)
            held = _pool(document.warehouse, holder=line.holder)
            damaged = line.condition == ItemCondition.DAMAGED
            if kind not in {DocumentType.OPENING, DocumentType.RECEIPT, DocumentType.CUSTODY_TRANSFER,
                            DocumentType.RETURN, DocumentType.CONSUME, DocumentType.STOCK_TRANSFER}:
                # Outgoing value is kept on the line at average cost, so a write-off or a shortage has a price.
                line.unit_cost = line.unit_cost or line.item.average_cost
                if kind in {DocumentType.ISSUE, DocumentType.LOAN}:
                    line.holder_unit = line.holder_unit or _holder_unit(line.holder, document.date)
                line.save(update_fields=["unit_cost", "holder_unit", "updated_at"])

            if kind in {DocumentType.OPENING, DocumentType.RECEIPT}:
                if kind == DocumentType.OPENING and line.holder_id:
                    _transfer(document, line, q, None, held)
                else:
                    _update_average_cost(line.item, q, line.unit_cost)
                    _transfer(document, line, q, None, store)
            elif kind in {DocumentType.ISSUE, DocumentType.LOAN}:
                _transfer(document, line, q, store, held)
            elif kind == DocumentType.CONSUME:
                _transfer(document, line, q, store, None)
            elif kind == DocumentType.STOCK_TRANSFER:
                _transfer(document, line, q, store, _pool(document.to_warehouse))
            elif kind == DocumentType.CUSTODY_TRANSFER:
                _transfer(document, line, q, held, _pool(document.warehouse, holder=line.to_holder))
            elif kind == DocumentType.RETURN:
                _transfer(document, line, q, held, _pool(document.warehouse, is_damaged=damaged))
            elif kind == DocumentType.ADJUSTMENT:
                if line.is_decrease:
                    _transfer(document, line, q, store, None)
                else:
                    _update_average_cost(line.item, q, line.unit_cost)
                    _transfer(document, line, q, None, store)
            elif kind == DocumentType.WRITE_OFF:
                _transfer(document, line, q, _pool(document.warehouse, is_damaged=damaged), None)

        for line in lines:
            serials.apply(line, serial_steps[line.pk])

        document.number = next_number(kind, document.date.year)
        document.state = DocumentState.APPROVED
        document.approved_by = actor
        document.approved_at = timezone.now()
        document.save(update_fields=["number", "state", "approved_by", "approved_at", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE,
            actor=actor,
            target=document,
            request=request,
            changes={"operation": "approve", "number": document.number},
        )
        return document


def cancel_document(*, document, actor, reason, request=None, from_source=False):
    """Undo an approved document with a reversing one. Refused when what it moved has moved on since.
    A document another app made (source set) is cancelled through that app, which passes from_source=True."""
    if not reason or not reason.strip():
        raise ValidationError("يجب كتابة سبب الإلغاء.")
    with transaction.atomic():
        document = StockDocument.objects.select_for_update().get(pk=document.pk)
        if document.state != DocumentState.APPROVED:
            raise ValidationError("يُلغى المستند المعتمد فقط.")
        engine.require(actor, codes.CANCEL_DOCUMENT, document.warehouse, request=request, lock=True)

        if document.source and not from_source:
            raise ValidationError(f"هذا المستند صادر من «{document.source}»، لذا يُلغى من هناك.")
        if StockCount.objects.filter(adjustment=document).exists():
            raise ValidationError("لا يُلغى مستند تسوية الجرد. أجرِ جردًا جديدًا إذا كان الجرد خاطئًا.")
        today = timezone.localdate()
        check_open(document.warehouse, today)
        if document.to_warehouse_id:
            check_open(document.to_warehouse, today)

        moves = list(document.moves.select_related("item"))
        list(Item.objects.select_for_update().filter(pk__in={m.item_id for m in moves}).order_by("pk"))

        reversal = StockDocument.objects.create(
            doc_type=document.doc_type,
            date=today,
            warehouse=document.warehouse,
            to_warehouse=document.to_warehouse,
            reversal_of=document,
            receipt_method=document.receipt_method,
            supplier=document.supplier,
            reference_number=document.reference_number,
            reference_date=document.reference_date,
            notes=f"إلغاء {document.number}: {reason.strip()}",
            created_by=actor,
        )
        for move in moves:
            StockMove.objects.create(
                document=reversal,
                line=move.line,
                date=reversal.date,
                item=move.item,
                warehouse=move.warehouse,
                location=move.location,
                holder=move.holder,
                batch=move.batch,
                is_damaged=move.is_damaged,
                quantity=-move.quantity,
                unit_cost=move.unit_cost,
            )
        for move in moves:
            if move.quantity <= 0:
                continue
            if move.holder_id:
                left = balances.custody_of(move.holder, move.item)
            elif move.is_damaged:
                left = 0
            else:
                left = balances.on_hand(move.item, move.warehouse)
            if move.batch_id:
                left = min(left, batches.balance(move.batch, _pool(move.warehouse, move.holder, move.is_damaged)))
            if left < 0:
                raise ValidationError(
                    f"لا يمكن الإلغاء: تحركت «{move.item.name_ar}» بعد هذا المستند. صحّح المستندات اللاحقة أولًا."
                )

        serials.reverse(document)

        reversal.number = next_number(reversal.doc_type, reversal.date.year)
        reversal.state = DocumentState.APPROVED
        reversal.approved_by = actor
        reversal.approved_at = timezone.now()
        reversal.save(update_fields=["number", "state", "approved_by", "approved_at", "updated_at"])
        document.state = DocumentState.CANCELLED
        document.save(update_fields=["state", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE,
            actor=actor,
            target=document,
            request=request,
            changes={"operation": "cancel", "reversal": reversal.number, "reason": reason.strip()},
        )
        return reversal


def _check_locations(document, lines):
    """موقع كل سطر من مواقع مخزن السند (أو المخزن المستلم في التحويل)، لا من مخزن آخر."""
    allowed = {document.warehouse_id, document.to_warehouse_id} - {None}
    for line in lines:
        location = line.get("location") if isinstance(line, dict) else line.location
        if location is not None and location.warehouse_id not in allowed:
            item = line.get("item") if isinstance(line, dict) else line.item
            raise ValidationError({"lines": f"سطر «{getattr(item, 'name_ar', item)}»: الموقع «{location.name}» ليس من مواقع مخزن السند."})


def create_draft(*, actor, lines, request=None, **fields):
    """Save a new draft document with its lines. Nothing moves until it is approved."""
    if not lines:
        raise ValidationError("يجب أن يحتوي المستند على سطر واحد على الأقل.")
    engine.require(actor, codes.CREATE_DOCUMENT, fields["warehouse"], request=request)
    with transaction.atomic():
        document = StockDocument.objects.create(created_by=actor, **fields)
        _check_locations(document, lines)
        for line in lines:
            document.lines.create(**line)
        record_event(AuditLog.Action.CREATE, actor=actor, target=document, request=request)
        return document


def _editable(document, actor, request):
    if document.state != DocumentState.DRAFT:
        raise ValidationError("تُعدَّل المسودة أو تُحذف قبل اعتمادها فقط.")
    if document.source:
        raise ValidationError(f"هذا المستند صادر من «{document.source}»، لذا يُعدَّل من هناك.")
    engine.require(actor, codes.CREATE_DOCUMENT, document.warehouse, request=request)


def update_draft(*, document, actor, lines=None, request=None, **fields):
    """Change a draft before approval. Lines, when given, replace the old ones entirely."""
    _editable(document, actor, request)
    if lines is not None and not lines:
        raise ValidationError("يجب أن يحتوي المستند على سطر واحد على الأقل.")
    if "warehouse" in fields and fields["warehouse"] != document.warehouse:
        engine.require(actor, codes.CREATE_DOCUMENT, fields["warehouse"], request=request)
    with transaction.atomic():
        for name, value in fields.items():
            setattr(document, name, value)
        document.save()
        _check_locations(document, lines if lines is not None else list(document.lines.select_related("item", "location")))
        if lines is not None:
            document.lines.all().delete()
            for line in lines:
                document.lines.create(**line)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=document, request=request)
        return document


def delete_draft(*, document, actor, request=None):
    """A draft has moved nothing, so it can go. An approved document is cancelled instead."""
    _editable(document, actor, request)
    with transaction.atomic():
        record_event(AuditLog.Action.DELETE, actor=actor, target=document, request=request)
        document.delete()
