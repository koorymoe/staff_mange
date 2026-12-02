from django.db import migrations

PERMISSIONS = (
    ("inventory.view_stock", "View stock", "عرض الأرصدة والمستندات"),
    ("inventory.manage_catalogue", "Manage catalogue", "إدارة الفئات والمواد"),
    ("inventory.approve_document", "Approve a stock document", "اعتماد مستند مخزني"),
    ("inventory.cancel_document", "Cancel a stock document", "إلغاء مستند مخزني بمستند عكسي"),
)


def add_permissions(apps, schema_editor):
    """الصلاحيات تُسجّل في apps/authorization/codes.py (أمر add_permission_codes)."""



class Migration(migrations.Migration):

    dependencies = [
        ("authorization", "0001_initial"),
        ("inventory", "0008_documentsequence"),
    ]

    operations = [
        migrations.RunPython(add_permissions, migrations.RunPython.noop),
    ]
