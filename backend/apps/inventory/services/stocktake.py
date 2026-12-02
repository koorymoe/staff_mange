from decimal import Decimal

from django.core.exceptions import ValidationError
from django.db import transaction
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine

from .. import codes
from ..models import Item, StockCount, StockDocument, Warehouse
from ..models.choices import CountScope, CountState, DocumentType
from . import balances
from .documents import approve_document


def in_scope(items, scope):
    """Only the items a count of this type covers: by the type of their category (consumable or fixed)."""
    if scope == CountScope.ALL:
        return items
    return items.filter(category__kind__code=scope)


def check_in_scope(count, items):
    """A consumable count takes no fixed item, and the other way round."""
    if count.scope == CountScope.ALL:
        return
    wrong = [item.name_ar for item in items if item.category.kind.code != count.scope]
    if wrong:
        raise ValidationError(f"مواد خارج نوع هذا الجرد ({count.get_scope_display()}): {'، '.join(wrong)}.")


def fill_lines(count, items=None):
    """Write one line per item with what the system holds now. Without items: every item of the count's type
    the warehouse ever had."""
    if items is None:
        items = Item.objects.filter(moves__warehouse=count.warehouse, moves__holder__isnull=True).distinct()
        items = in_scope(items, count.scope)
    else:
        check_in_scope(count, items)
    for item in items:
        count.lines.get_or_create(item=item, defaults={"system_quantity": balances.on_hand(item, count.warehouse)})


def overlapping_scopes(scope):
    """A comprehensive count covers both types, so it clashes with either; a typed one clashes with its own type
    and with a comprehensive one."""
    return list(CountScope.values) if scope == CountScope.ALL else [scope, CountScope.ALL]


def check_annual(warehouse, year, scope):
    """An annual count is done once a year per warehouse and per type."""
    done = StockCount.objects.filter(
        warehouse=warehouse, is_annual=True, year=year, scope__in=overlapping_scopes(scope)
    ).first()
    if done:
        raise ValidationError(
            f"يوجد جرد سنوي لسنة {year} في «{warehouse.name_ar}» ({done.get_scope_display()}، {done.get_state_display()})."
            " أكمل ذلك الجرد بدل فتح جرد جديد."
        )


def start_count(
    *, warehouse, actor, date=None, items=None, notes="", scope=CountScope.ALL, is_annual=False, request=None
):
    """Open a count: snapshot the system quantities so the counters only fill in what they find.
    scope limits it to consumable or fixed materials; is_annual makes it this year's count for that type."""
    engine.require(actor, codes.COUNT_STOCK, warehouse, request=request)
    date = date or timezone.localdate()
    with transaction.atomic():
        year = None
        if is_annual:
            # Lock the warehouse so two people opening this year's count at once cannot both get through.
            Warehouse.objects.select_for_update().get(pk=warehouse.pk)
            year = date.year
            check_annual(warehouse, year, scope)
        count = StockCount.objects.create(
            warehouse=warehouse, date=date, notes=notes, scope=scope, is_annual=is_annual, year=year, created_by=actor
        )
        fill_lines(count, items)
        record_event(AuditLog.Action.CREATE, actor=actor, target=count, request=request)
        return count


def record_counts(*, count, counts, actor, request=None):
    """Save what was found on the shelves. counts is {item_id: quantity}; an item not listed yet gets a line."""
    engine.require(actor, codes.COUNT_STOCK, count.warehouse, request=request)
    with transaction.atomic():
        count = StockCount.objects.select_for_update().get(pk=count.pk)
        if count.state != CountState.DRAFT:
            raise ValidationError("الجرد مرحّل ولا يمكن تعديله.")
        items = Item.objects.select_related("category__kind").in_bulk(counts.keys())
        for item_id, quantity in counts.items():
            if item_id not in items:
                raise ValidationError(f"لا توجد مادة بالمعرّف {item_id}.")
            quantity = Decimal(str(quantity))
            if quantity < 0:
                raise ValidationError(f"«{items[item_id].name_ar}»: لا يجوز أن تكون الكمية سالبة.")
            fill_lines(count, [items[item_id]])
            count.lines.filter(item_id=item_id).update(counted_quantity=quantity)
        return count


def post_count(*, count, actor, request=None):
    """Close the count: one adjustment document carries every difference, approved in the same transaction."""
    with transaction.atomic():
        count = StockCount.objects.select_for_update().get(pk=count.pk)
        if count.state != CountState.DRAFT:
            raise ValidationError("الجرد مرحّل مسبقًا.")
        engine.require(actor, codes.COUNT_STOCK, count.warehouse, request=request, lock=True)

        lines = list(count.lines.select_related("item"))
        if not lines:
            raise ValidationError("لا يحتوي الجرد على مواد.")
        missing = [line.item.name_ar for line in lines if line.counted_quantity is None]
        if missing:
            raise ValidationError(f"مواد لم تُجرد بعد: {'، '.join(missing)}.")
        list(Item.objects.select_for_update().filter(pk__in={line.item_id for line in lines}).order_by("pk"))
        for line in lines:
            if balances.on_hand(line.item, count.warehouse) != line.system_quantity:
                raise ValidationError(
                    f"«{line.item.name_ar}» تحركت بعد بدء الجرد، لذا لن يكون الفرق صحيحًا. ابدأ جردًا جديدًا."
                )

        changed = [line for line in lines if line.difference]
        if changed:
            adjustment = StockDocument.objects.create(
                doc_type=DocumentType.ADJUSTMENT,
                date=count.date,
                warehouse=count.warehouse,
                notes=f"تسوية {count}",
                created_by=actor,
            )
            for line in changed:
                adjustment.lines.create(
                    item=line.item,
                    quantity=abs(line.difference),
                    is_decrease=line.difference < 0,
                    batch_number=line.batch_number,
                    expiry_date=line.expiry_date,
                    serial_numbers=line.serial_numbers,
                    notes=line.notes,
                )
            count.adjustment = approve_document(document=adjustment, actor=actor, request=request)

        count.state = CountState.POSTED
        count.posted_by = actor
        count.posted_at = timezone.now()
        count.save(update_fields=["state", "adjustment", "posted_by", "posted_at", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE,
            actor=actor,
            target=count,
            request=request,
            changes={"operation": "post", "adjustment": count.adjustment.number if count.adjustment else None},
        )
        return count


def annual_status(warehouses, year):
    """For each warehouse: where this year's consumable and fixed counts stand ("POSTED", "DRAFT" or None).
    A comprehensive annual count answers for both types."""
    counts = StockCount.objects.filter(warehouse__in=warehouses, is_annual=True, year=year)
    found = {}
    for count in counts:
        types = [CountScope.CONSUMABLE, CountScope.FIXED] if count.scope == CountScope.ALL else [count.scope]
        for kind in types:
            found[(count.warehouse_id, kind)] = count
    rows = []
    for warehouse in warehouses.order_by("code"):
        row = {"warehouse": warehouse.pk, "warehouse_name": warehouse.name_ar}
        for kind in (CountScope.CONSUMABLE, CountScope.FIXED):
            count = found.get((warehouse.pk, kind))
            row[kind.lower()] = {"count": count.pk, "state": count.state} if count else None
        rows.append(row)
    return rows
