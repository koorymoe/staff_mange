from decimal import Decimal

from django.db.models import Sum

from ..models import StockMove

ZERO = Decimal("0")


def on_hand(item, warehouse):
    """What sits in the warehouse and can be issued: intact stock, not held by anyone."""
    total = StockMove.objects.filter(
        item=item, warehouse=warehouse, holder__isnull=True, is_damaged=False
    ).aggregate(total=Sum("quantity"))["total"]
    return total or ZERO


def damaged(item, warehouse):
    """Damaged stock waiting in the warehouse to be written off."""
    total = StockMove.objects.filter(
        item=item, warehouse=warehouse, holder__isnull=True, is_damaged=True
    ).aggregate(total=Sum("quantity"))["total"]
    return total or ZERO


def custody_of(profile, item=None, warehouses=None):
    """What a person holds. With an item: that item's quantity. Without: {item_id: quantity} of what is held.
    With warehouses: only custody issued from those warehouses."""
    moves = StockMove.objects.filter(holder=profile)
    if warehouses is not None:
        moves = moves.filter(warehouse__in=warehouses)
    if item is not None:
        return moves.filter(item=item).aggregate(total=Sum("quantity"))["total"] or ZERO
    rows = moves.values("item_id").annotate(total=Sum("quantity"))
    return {row["item_id"]: row["total"] for row in rows if row["total"]}


def total_stock(item):
    """Intact stock of the item across every warehouse, used to keep the average cost."""
    total = StockMove.objects.filter(item=item, holder__isnull=True, is_damaged=False).aggregate(
        total=Sum("quantity")
    )["total"]
    return total or ZERO
