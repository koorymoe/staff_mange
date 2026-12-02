import django.db.models.deletion
from django.conf import settings
from django.db import migrations, models


class Migration(migrations.Migration):

    dependencies = [
        ('hr', '0007_personaldocument_issuing_institution_and_more'),
        migrations.swappable_dependency(settings.AUTH_USER_MODEL),
    ]

    operations = [
        migrations.CreateModel(
            name='SectionPolicy',
            fields=[
                ('id', models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name='ID')),
                ('created_at', models.DateTimeField(auto_now_add=True, verbose_name='تاريخ الإنشاء')),
                ('updated_at', models.DateTimeField(auto_now=True, verbose_name='آخر تحديث')),
                ('section', models.CharField(max_length=30, unique=True, verbose_name='القسم')),
                ('self_mode', models.CharField(choices=[('hidden', 'مخفي عنه'), ('view', 'يرى فقط'), ('request', 'يعدّل بموافقة الموارد البشرية'), ('direct', 'يعدّل مباشرة')], max_length=10, verbose_name='ما يفعله الموظف بملفه')),
                ('updated_by', models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.SET_NULL, related_name='+', to=settings.AUTH_USER_MODEL, verbose_name='آخر من عدّل')),
            ],
            options={
                'verbose_name': 'سياسة قسم في الملف',
                'verbose_name_plural': 'سياسات أقسام الملف',
                'ordering': ['section'],
            },
        ),
    ]
