import re

from django.core.exceptions import ValidationError

from ..models import SerialMovement, SerialUnit
from ..models.choices import DocumentType, ItemCondition, SerialStatus, TrackingMode

S = SerialStatus
# Kinds that bring a piece into existence (or back, for one that was voided or reported missing).
REVIVABLE = {S.VOID, S.MISSING}


def is_tracked(item):
    return item.category.tracking == TrackingMode.SERIAL


def parse(text):
    """Serial numbers written one per line or separated by commas."""
    return [number for number in (part.strip() for part in re.split(r"[\n,،]+", text or "")) if number]


def _where(document, line):
    """(expected state, new state) for a piece on this line. Expected None means a new piece.
    A state is (status, warehouse_id, holder_id, is_damaged); None inside it means any value."""
    kind, store = document.doc_type, document.warehouse_id
    in_store = (S.IN_STOCK, store, None, False)
    damaged = line.condition == ItemCondition.DAMAGED
    if kind in {DocumentType.RECEIPT, DocumentType.OPENING} or (kind == DocumentType.ADJUSTMENT and not line.is_decrease):
        if kind == DocumentType.OPENING and line.holder_id:
            return None, (S.WITH_HOLDER, store, line.holder_id, False)
        return None, in_store
    if kind in {DocumentType.ISSUE, DocumentType.LOAN}:
        return in_store, (S.WITH_HOLDER, store, line.holder_id, False)
    if kind == DocumentType.CONSUME:
        return in_store, (S.CONSUMED, store, None, False)
    if kind == DocumentType.STOCK_TRANSFER:
        return in_store, (S.IN_STOCK, document.to_warehouse_id, None, False)
    if kind == DocumentType.CUSTODY_TRANSFER:
        return (S.WITH_HOLDER, None, line.holder_id, None), (S.WITH_HOLDER, None, line.to_holder_id, False)
    if kind == DocumentType.RETURN:
        return (S.WITH_HOLDER, None, line.holder_id, None), (S.IN_STOCK, store, None, damaged)
    if kind == DocumentType.ADJUSTMENT:
        return in_store, (S.MISSING, store, None, False)
    if kind == DocumentType.WRITE_OFF:
        return (S.IN_STOCK, store, None, damaged), (S.WRITTEN_OFF, store, None, damaged)
    raise ValidationError(f"«{document.get_doc_type_display()}» لا يدعم الأرقام التسلسلية.")


def _matches(state, expected):
    return all(want is None or have == want for have, want in zip(state, expected))


def plan(document, line):
    """Check the line's serial numbers before anything is written. Returns [(piece or None, number, new state)]."""
    numbers = parse(line.serial_numbers)
    if not is_tracked(line.item):
        if numbers:
            raise ValidationError(f"«{line.item.name_ar}» غير متتبَّعة برقم تسلسلي، لذا يجب حذف الأرقام من سطرها.")
        return []
    name = line.item.name_ar
    if line.quantity != line.quantity.to_integral_value():
        raise ValidationError(f"«{name}» متتبَّعة برقم تسلسلي، لذا يجب أن تكون الكمية عددًا صحيحًا.")
    if len(numbers) != line.quantity:
        raise ValidationError(f"«{name}»: الكمية {line.quantity:g} بينما عدد الأرقام التسلسلية {len(numbers)}.")
    if len(set(numbers)) != len(numbers):
        raise ValidationError(f"«{name}»: يوجد رقم مكرر في الأرقام التسلسلية.")

    expected, target = _where(document, line)
    pieces = {
        piece.serial_number: piece
        for piece in SerialUnit.objects.select_for_update().filter(item=line.item, serial_number__in=numbers)
    }
    steps = []
    for number in numbers:
        piece = pieces.get(number)
        if expected is None:
            if piece is not None and piece.status not in REVIVABLE:
                raise ValidationError(f"«{name}» رقم {number} مسجّل مسبقًا ({piece.get_status_display()}).")
        elif piece is None:
            raise ValidationError(f"«{name}» رقم {number} غير مسجّل في النظام.")
        elif not _matches(piece.state(), expected):
            raise ValidationError(f"«{name}» رقم {number} ليس في المكان الصحيح: حالته الآن {piece.get_status_display()}.")
        steps.append((piece, number, target))
    return steps


def apply(line, steps):
    """Move the pieces and keep a record of where each one was, for cancellation."""
    for piece, number, (status, warehouse_id, holder_id, is_damaged) in steps:
        before = piece.state() if piece else ("", None, None, False)
        if piece is None:
            piece = SerialUnit(item=line.item, serial_number=number)
        piece.status = status
        piece.warehouse_id = warehouse_id or piece.warehouse_id
        piece.holder_id = holder_id
        piece.is_damaged = is_damaged
        piece.save()
        SerialMovement.objects.create(
            serial=piece,
            line=line,
            before_status=before[0],
            before_warehouse_id=before[1],
            before_holder_id=before[2],
            before_damaged=before[3],
            after_status=piece.status,
            after_warehouse_id=piece.warehouse_id,
            after_holder_id=piece.holder_id,
            after_damaged=piece.is_damaged,
        )


def reverse(document):
    """Put every piece the document moved back where it was. Refused when a piece has moved since."""
    movements = list(
        SerialMovement.objects.select_related("serial").filter(line__document=document, reversed=False).order_by("-id")
    )
    for movement in movements:
        piece = SerialUnit.objects.select_for_update().get(pk=movement.serial_id)
        later = piece.movements.filter(id__gt=movement.id, reversed=False).exists()
        if later or piece.state() != (
            movement.after_status, movement.after_warehouse_id, movement.after_holder_id, movement.after_damaged
        ):
            raise ValidationError(
                f"لا يمكن الإلغاء: تحركت القطعة {piece} بعد هذا المستند. صحّح المستندات اللاحقة أولًا."
            )
        if movement.before_status:
            piece.status = movement.before_status
            piece.warehouse_id = movement.before_warehouse_id
            piece.holder_id = movement.before_holder_id
            piece.is_damaged = movement.before_damaged
        else:
            piece.status = S.VOID
            piece.holder_id = None
            piece.is_damaged = False
        piece.save()
        movement.reversed = True
        movement.save(update_fields=["reversed", "updated_at"])
