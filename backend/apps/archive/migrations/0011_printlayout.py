import django.db.models.deletion
from django.conf import settings
from django.db import migrations, models


class Migration(migrations.Migration):

    dependencies = [
        ("archive", "0010_templates_body"),
        migrations.swappable_dependency(settings.AUTH_USER_MODEL),
    ]

    operations = [
        migrations.CreateModel(
            name="PrintLayout",
            fields=[
                ("id", models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name="ID")),
                ("created_at", models.DateTimeField(auto_now_add=True, verbose_name="تاريخ الإنشاء")),
                ("updated_at", models.DateTimeField(auto_now=True, verbose_name="آخر تحديث")),
                ("name", models.CharField(max_length=100, unique=True, verbose_name="اسم القالب")),
                ("is_default", models.BooleanField(default=False, verbose_name="الافتراضي")),
                ("config", models.JSONField(default=dict, verbose_name="الإعدادات")),
                ("updated_by", models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.SET_NULL, related_name="+",
                                                 to=settings.AUTH_USER_MODEL, verbose_name="آخر من عدّل")),
            ],
            options={
                "verbose_name": "قالب ورقة الطباعة",
                "verbose_name_plural": "قوالب ورقة الطباعة",
                "ordering": ["-is_default", "name"],
                "constraints": [models.UniqueConstraint(condition=models.Q(("is_default", True)), fields=("is_default",),
                                                        name="archive_print_layout_one_default")],
            },
        ),
    ]
