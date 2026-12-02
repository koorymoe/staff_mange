import datetime
from decimal import Decimal

from django.core.exceptions import ValidationError
from django.db.models import Sum
from django.utils import timezone

from ..models import Batch, StockMove
from ..models.choices import DocumentType, TrackingMode

# Movements that may take an expired lot: moving it aside, writing it off or correcting a count.
# Anything that hands stock to people for use (issue, loan, consume) skips or refuses expired lots.
EXPIRED_ALLOWED = {
    DocumentType.STOCK_TRANSFER, DocumentType.WRITE_OFF, DocumentType.ADJUSTMENT,
    DocumentType.RETURN, DocumentType.CUSTODY_TRANSFER,
}


def is_tracked(item):
    return item.category.tracking == TrackingMode.BATCH


def _filters(item, pool):
    """Ledger filter for a pool of stock: a warehouse's shelves, or what one person holds."""
    filters = {"item": item, "holder": pool["holder"], "is_damaged": pool["is_damaged"]}
    if pool["holder"] is None:
        filters["warehouse"] = pool["warehouse"]
    return filters


def balance(batch, pool):
    total = StockMove.objects.filter(batch=batch, **_filters(batch.item, pool)).aggregate(t=Sum("quantity"))["t"]
    return total or Decimal("0")


def incoming(line):
    """The lot a quantity comes in on: named on the line, created the first time it is seen."""
    if not line.batch_number.strip():
        raise ValidationError(f"«{line.item.name_ar}» متتبَّعة بالدفعة، لذا يجب إدخال رقم الدفعة.")
    batch, created = Batch.objects.get_or_create(
        item=line.item, batch_number=line.batch_number.strip(), defaults={"expiry_date": line.expiry_date}
    )
    if not created and line.expiry_date and batch.expiry_date != line.expiry_date:
        raise ValidationError(
            f"«{line.item.name_ar}» الدفعة {batch.batch_number} مسجّلة بتاريخ انتهاء {batch.expiry_date}، وليس {line.expiry_date}."
        )
    return batch


def take(document, line, pool, quantity):
    """Split an outgoing quantity across lots: the named one, or the earliest to expire first (FEFO)."""
    name = line.item.name_ar
    today = timezone.localdate()
    allow_expired = document.doc_type in EXPIRED_ALLOWED
    rows = (
        StockMove.objects.filter(batch__isnull=False, **_filters(line.item, pool))
        .values("batch")
        .annotate(total=Sum("quantity"))
        .filter(total__gt=0)
    )
    available = {row["batch"]: row["total"] for row in rows}
    lots = Batch.objects.filter(pk__in=available)

    if line.batch_number.strip():
        lot = lots.filter(batch_number=line.batch_number.strip()).first()
        if lot is None or available[lot.pk] < quantity:
            have = available[lot.pk] if lot else 0
            raise ValidationError(f"«{name}» الدفعة {line.batch_number}: المتوفر {have} والمطلوب {quantity}.")
        if lot.expiry_date and lot.expiry_date < today and not allow_expired:
            raise ValidationError(f"«{name}» الدفعة {lot.batch_number} منتهية بتاريخ {lot.expiry_date}، لذا لا يمكن صرفها.")
        return [(lot, quantity)]

    usable = [lot for lot in lots if allow_expired or not lot.expiry_date or lot.expiry_date >= today]
    usable.sort(key=lambda lot: (lot.expiry_date is None, lot.expiry_date or today, lot.batch_number))
    parts, left = [], quantity
    for lot in usable:
        if left <= 0:
            break
        part = min(left, available[lot.pk])
        parts.append((lot, part))
        left -= part
    if left > 0:
        raise ValidationError(f"«{name}»: الدفعات الصالحة لا تكفي، والنقص {left}.")
    return parts


def check_untracked(line):
    if not is_tracked(line.item) and (line.batch_number.strip() or line.expiry_date):
        raise ValidationError(f"«{line.item.name_ar}» غير متتبَّعة بالدفعة، لذا يجب حذف رقم الدفعة من سطرها.")


def expiring(warehouses, days):
    """Lots with stock on the shelves of these warehouses that expire within `days` (or already have)."""
    limit = timezone.localdate() + datetime.timedelta(days=days)
    rows = (
        StockMove.objects.filter(
            warehouse__in=warehouses, holder__isnull=True, batch__expiry_date__lte=limit
        )
        .values("batch", "warehouse", "is_damaged")
        .annotate(total=Sum("quantity"))
        .filter(total__gt=0)
        .order_by("batch__expiry_date")
    )
    lots = Batch.objects.select_related("item").in_bulk({row["batch"] for row in rows})
    today = timezone.localdate()
    return [
        {
            "batch": row["batch"],
            "item": lots[row["batch"]].item_id,
            "item_name": lots[row["batch"]].item.name_ar,
            "batch_number": lots[row["batch"]].batch_number,
            "expiry_date": lots[row["batch"]].expiry_date,
            "expired": lots[row["batch"]].expiry_date < today,
            "warehouse": row["warehouse"],
            "is_damaged": row["is_damaged"],
            "quantity": row["total"],
        }
        for row in rows
    ]
