import apps.hr.models
import django.db.models.deletion
from django.conf import settings
from django.db import migrations, models


class Migration(migrations.Migration):
    """جدول جديد للنسخ السابقة من ملفات الوثائق. لا يمس الجداول القائمة."""

    dependencies = [
        ('hr', '0011_alter_personaldocument_kind'),
        migrations.swappable_dependency(settings.AUTH_USER_MODEL),
    ]

    operations = [
        migrations.CreateModel(
            name='PersonalDocumentVersion',
            fields=[
                ('id', models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name='ID')),
                ('created_at', models.DateTimeField(auto_now_add=True, verbose_name='تاريخ الإنشاء')),
                ('updated_at', models.DateTimeField(auto_now=True, verbose_name='آخر تحديث')),
                ('file', models.FileField(max_length=255, storage=apps.hr.models._hr_storage, upload_to=apps.hr.models.document_upload_to, verbose_name='الملف')),
                ('original_name', models.CharField(blank=True, max_length=255, verbose_name='اسم الملف الأصلي')),
                ('content_type', models.CharField(blank=True, max_length=100, verbose_name='نوع الملف')),
                ('size', models.PositiveBigIntegerField(default=0, verbose_name='الحجم (بايت)')),
                ('uploaded_at', models.DateTimeField(blank=True, null=True, verbose_name='رُفع في')),
                ('verification_status', models.CharField(blank=True, max_length=10, verbose_name='حالته عند الاستبدال')),
                ('document', models.ForeignKey(on_delete=django.db.models.deletion.CASCADE, related_name='versions', to='hr.personaldocument', verbose_name='الوثيقة')),
                ('replaced_by', models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.SET_NULL, related_name='+', to=settings.AUTH_USER_MODEL, verbose_name='استبدله')),
                ('uploaded_by', models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.SET_NULL, related_name='+', to=settings.AUTH_USER_MODEL, verbose_name='رفعه')),
            ],
            options={
                'verbose_name': 'نسخة سابقة من وثيقة',
                'verbose_name_plural': 'النسخ السابقة للوثائق',
                'ordering': ['-created_at'],
            },
        ),
    ]
