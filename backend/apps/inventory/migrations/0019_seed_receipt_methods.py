from django.db import migrations

# A starting list only. The university edits, adds or retires methods from the admin; no code reads these codes.
METHODS = (
    ("PURCHASE", "شراء", True, True),
    ("DONATION", "هبة أو تبرع", True, False),
    ("GOV_TRANSFER", "تحويل من جهة حكومية", True, True),
    ("PROJECT", "استلام من مشروع أو مقاول", True, True),
    ("FOUND", "زيادة أو مواد غير مسجلة", False, False),
)


def seed_methods(apps, schema_editor):
    ReceiptMethod = apps.get_model("inventory", "ReceiptMethod")
    for code, name_ar, requires_supplier, requires_reference in METHODS:
        ReceiptMethod.objects.get_or_create(
            code=code,
            defaults={
                "name_ar": name_ar,
                "requires_supplier": requires_supplier,
                "requires_reference": requires_reference,
            },
        )


class Migration(migrations.Migration):

    dependencies = [
        ("inventory", "0018_receipt_methods_and_suppliers"),
    ]

    operations = [
        migrations.RunPython(seed_methods, migrations.RunPython.noop),
    ]
