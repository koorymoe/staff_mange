from ..models import Category, DocumentSequence, Item
from ..models.choices import DocumentType

PREFIXES = {
    DocumentType.OPENING: "OPN",
    DocumentType.RECEIPT: "IN",
    DocumentType.ISSUE: "OUT",
    DocumentType.CONSUME: "CNS",
    DocumentType.CUSTODY_TRANSFER: "CTR",
    DocumentType.STOCK_TRANSFER: "STR",
    DocumentType.RETURN: "RET",
    DocumentType.LOAN: "LON",
    DocumentType.ADJUSTMENT: "ADJ",
    DocumentType.WRITE_OFF: "WOF",
}


def next_number(doc_type, year):
    """Hand out the next number for this type and year. Must run inside transaction.atomic()."""
    sequence, _ = DocumentSequence.objects.select_for_update().get_or_create(doc_type=doc_type, year=year)
    sequence.last_number += 1
    sequence.save(update_fields=["last_number", "updated_at"])
    return f"{PREFIXES[doc_type]}/{year}/{sequence.last_number:04d}"


def next_item_code(category):
    """Hand out the next item code inside this category. Must run inside transaction.atomic()."""
    category = Category.objects.select_for_update().get(pk=category.pk)
    while True:
        category.last_item_number += 1
        code = f"{category.code}-{category.last_item_number:03d}"
        # Items entered by hand before codes were automatic may already hold the next number: skip past them.
        if not Item.objects.filter(code=code).exists():
            break
    category.save(update_fields=["last_item_number", "updated_at"])
    return code
