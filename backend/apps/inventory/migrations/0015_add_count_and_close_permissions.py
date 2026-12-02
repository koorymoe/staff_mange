from django.db import migrations

PERMISSIONS = (
    ("inventory.count_stock", "Count stock", "إجراء الجرد وترحيله"),
    ("inventory.close_period", "Close a period", "إغلاق فترة مخزنية"),
)


def add_permissions(apps, schema_editor):
    """الصلاحيات تُسجّل في apps/authorization/codes.py (أمر add_permission_codes)."""



class Migration(migrations.Migration):

    dependencies = [
        ("inventory", "0014_stocktake_and_periods"),
    ]

    operations = [
        migrations.RunPython(add_permissions, migrations.RunPython.noop),
    ]
