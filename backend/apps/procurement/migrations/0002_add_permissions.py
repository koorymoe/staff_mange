from django.db import migrations

PERMISSIONS = (
    ("procurement.view_order", "View purchase orders", "عرض أوامر الشراء"),
    ("procurement.approve_order", "Approve a purchase order", "اعتماد أمر شراء"),
    ("procurement.receive_order", "Receive a purchase order", "استلام مواد أمر شراء"),
    ("procurement.cancel_order", "Cancel or close a purchase order", "إلغاء أو غلق أمر شراء"),
)


def add_permissions(apps, schema_editor):
    """الصلاحيات تُسجّل في apps/authorization/codes.py (أمر add_permission_codes)."""



class Migration(migrations.Migration):

    dependencies = [
        ("authorization", "0001_initial"),
        ("procurement", "0001_initial"),
    ]

    operations = [
        migrations.RunPython(add_permissions, migrations.RunPython.noop),
    ]
