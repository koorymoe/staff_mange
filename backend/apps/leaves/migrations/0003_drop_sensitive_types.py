from django.db import migrations, models


def clear(apps, schema_editor):
    apps.get_model("leaves", "LeaveType").objects.filter(sensitive=True).update(sensitive=False)


class Migration(migrations.Migration):
    """إلغاء مفهوم «النوع الحساس»: كل الأنواع تظهر بأسمائها، والتفاصيل اختيارية."""

    dependencies = [("leaves", "0002_year_close")]

    operations = [
        migrations.RunPython(clear, migrations.RunPython.noop),
        migrations.AlterField(model_name="leavetype", name="sensitive",
                              field=models.BooleanField(default=False, editable=False, verbose_name="تفاصيله حساسة (ملغى)")),
    ]
