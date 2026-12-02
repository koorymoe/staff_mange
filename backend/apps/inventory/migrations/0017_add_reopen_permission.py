from django.db import migrations


def add_permission(apps, schema_editor):
    """الصلاحيات تُسجّل في apps/authorization/codes.py (أمر add_permission_codes)."""



class Migration(migrations.Migration):

    dependencies = [
        ("inventory", "0016_period_reopen"),
    ]

    operations = [
        migrations.RunPython(add_permission, migrations.RunPython.noop),
    ]
