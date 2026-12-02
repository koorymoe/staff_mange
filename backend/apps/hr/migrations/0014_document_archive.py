from django.conf import settings
from django.db import migrations, models
import django.db.models.deletion
import django.db.models.manager


class Migration(migrations.Migration):

    dependencies = [
        ("hr", "0013_academic_development"),
        migrations.swappable_dependency(settings.AUTH_USER_MODEL),
    ]

    operations = [
        migrations.AlterModelManagers(name="personaldocument", managers=[
            ("objects", django.db.models.manager.Manager()), ("all_objects", django.db.models.manager.Manager())]),
        migrations.AlterModelOptions(
            name="personaldocument",
            options={"base_manager_name": "all_objects", "ordering": ["kind", "-pk"], "verbose_name": "وثيقة شخصية",
                     "verbose_name_plural": "الوثائق الشخصية"},
        ),
        migrations.AddField(model_name="personaldocument", name="archived_at",
                            field=models.DateTimeField(blank=True, db_index=True, null=True, verbose_name="تاريخ الأرشفة")),
        migrations.AddField(model_name="personaldocument", name="archived_by",
                            field=models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.SET_NULL,
                                                    related_name="+", to=settings.AUTH_USER_MODEL, verbose_name="أرشفها")),
        migrations.AddField(model_name="personaldocument", name="archive_reason",
                            field=models.CharField(blank=True, max_length=500, verbose_name="سبب الأرشفة")),
    ]
