import hashlib

from django.db.models import Q, Sum

from ..models import Item, StockMove
from . import balances

ZERO = balances.ZERO


def warehouse_balance(warehouse):
    """Every item the warehouse holds: intact quantity, damaged quantity and value at average cost."""
    rows = (
        StockMove.objects.filter(warehouse=warehouse, holder__isnull=True)
        .values("item_id", "item__code", "item__name_ar", "item__average_cost")
        .annotate(
            on_hand=Sum("quantity", filter=Q(is_damaged=False)),
            damaged=Sum("quantity", filter=Q(is_damaged=True)),
        )
        .order_by("item__code")
    )
    result = []
    for row in rows:
        on_hand, damaged = row["on_hand"] or ZERO, row["damaged"] or ZERO
        if not on_hand and not damaged:
            continue
        result.append({
            "item": row["item_id"],
            "code": row["item__code"],
            "name": row["item__name_ar"],
            "on_hand": on_hand,
            "damaged": damaged,
            "average_cost": row["item__average_cost"],
            "value": on_hand * row["item__average_cost"],
        })
    return result


def location_balance(warehouse):
    """رصيد كل مادة في كل موقع من مواقع المخزن (السليم والتالف)؛ الحركات بلا موقع تُجمع تحت «بلا موقع»."""
    rows = (
        StockMove.objects.filter(warehouse=warehouse, holder__isnull=True)
        .values("location_id", "location__name", "item_id", "item__code", "item__name_ar")
        .annotate(
            on_hand=Sum("quantity", filter=Q(is_damaged=False)),
            damaged=Sum("quantity", filter=Q(is_damaged=True)),
        )
        .order_by("location__name", "item__code")
    )
    result = []
    for row in rows:
        on_hand, damaged = row["on_hand"] or ZERO, row["damaged"] or ZERO
        if not on_hand and not damaged:
            continue
        result.append({
            "location": row["location_id"],
            "location_name": row["location__name"] or "بلا موقع",
            "item": row["item_id"],
            "code": row["item__code"],
            "name": row["item__name_ar"],
            "on_hand": on_hand,
            "damaged": damaged,
        })
    return result


def item_card(item, warehouse, date_from=None, date_to=None):
    """The item's moves in and out of the warehouse, oldest first, with the balance after each one."""
    moves = StockMove.objects.filter(item=item, warehouse=warehouse, holder__isnull=True, is_damaged=False)
    opening = ZERO
    if date_from:
        opening = moves.filter(date__lt=date_from).aggregate(total=Sum("quantity"))["total"] or ZERO
        moves = moves.filter(date__gte=date_from)
    if date_to:
        moves = moves.filter(date__lte=date_to)
    running = opening
    rows = []
    for move in moves.select_related("document").order_by("date", "id"):
        running += move.quantity
        rows.append({
            "date": move.date,
            "document": move.document.number,
            "doc_type": move.document.get_doc_type_display(),
            "quantity_in": move.quantity if move.quantity > 0 else ZERO,
            "quantity_out": -move.quantity if move.quantity < 0 else ZERO,
            "balance": running,
        })
    return {"opening": opening, "moves": rows, "closing": running}


def reorder_list(warehouses):
    """Active items with a reorder level whose stock across the given warehouses is at or below it."""
    warehouses = list(warehouses)
    result = []
    if not warehouses:
        # No warehouse in view: we know nothing about stock, so nothing is reported as short.
        return result
    for item in Item.objects.filter(is_active=True, reorder_level__gt=0).order_by("code"):
        stock = sum((balances.on_hand(item, warehouse) for warehouse in warehouses), ZERO)
        if stock <= item.reorder_level:
            result.append({
                "item": item.id,
                "code": item.code,
                "name": item.name_ar,
                "stock": stock,
                "reorder_level": item.reorder_level,
                "shortage": item.reorder_level - stock,
                # Up to the maximum when one is set, otherwise just back to the reorder level.
                "suggested_order": (item.max_level if item.max_level is not None else item.reorder_level) - stock,
            })
    return result


def journal(warehouse, date_from, date_to):
    """Every move of the warehouse between two dates, oldest first, for the printed archive.

    The fingerprint is a SHA-256 of the moves themselves. It is printed on the paper copy; printing the same
    period again later must give the same fingerprint, so a different one means a record of that period
    was changed or removed after the paper was signed."""
    moves = (
        StockMove.objects.filter(warehouse=warehouse, date__gte=date_from, date__lte=date_to)
        .select_related("document", "item", "holder", "batch")
        .order_by("date", "id")
    )
    rows, digest = [], hashlib.sha256()
    total_in = total_out = value_in = value_out = ZERO
    for move in moves:
        value = move.quantity * move.unit_cost
        if move.quantity > 0:
            total_in, value_in = total_in + move.quantity, value_in + value
        else:
            total_out, value_out = total_out - move.quantity, value_out - value
        rows.append({
            "id": move.id,
            "date": move.date,
            "document": move.document.number,
            "document_id": move.document_id,
            "doc_type": move.document.get_doc_type_display(),
            "item_code": move.item.code,
            "item_name": move.item.name_ar,
            "holder": str(move.holder) if move.holder else None,
            "batch": move.batch.batch_number if move.batch else None,
            "is_damaged": move.is_damaged,
            "quantity": move.quantity,
            "unit_cost": move.unit_cost,
            "value": value,
        })
        digest.update(
            "|".join(str(part) for part in (
                move.id, move.date, move.document.number, move.item.code, move.quantity,
                move.holder_id or "", move.batch_id or "", int(move.is_damaged), move.unit_cost,
            )).encode() + b"\n"
        )
    fingerprint = digest.hexdigest().upper()
    return {
        "moves": rows,
        "count": len(rows),
        "total_in": total_in,
        "total_out": total_out,
        "value_in": value_in,
        "value_out": value_out,
        # Grouped in fours so it can be read aloud and compared by eye against the paper.
        "fingerprint": " ".join(fingerprint[i:i + 4] for i in range(0, 32, 4)),
    }
