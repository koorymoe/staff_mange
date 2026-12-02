from django.db import migrations

PERMISSIONS = (
    ("procurement.request_purchase", "Submit a purchase request", "تقديم طلب شراء"),
    ("procurement.review_request", "Review a purchase request", "مراجعة طلب شراء وتحويله إلى أمر شراء"),
)


def add_permissions(apps, schema_editor):
    """الصلاحيات تُسجّل في apps/authorization/codes.py (أمر add_permission_codes)."""



class Migration(migrations.Migration):

    dependencies = [
        ("authorization", "0001_initial"),
        ("procurement", "0004_purchase_requests"),
    ]

    operations = [
        migrations.RunPython(add_permissions, migrations.RunPython.noop),
    ]
