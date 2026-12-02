from django.db import migrations, models


class Migration(migrations.Migration):
    """أنواع وثائق جديدة (هوية الأحوال المدنية، صورة شخصية، أمر التعيين). تغيير خيارات فقط؛ لا يمس الجدول."""

    dependencies = [
        ('hr', '0010_sectionpolicy_unit_scope'),
    ]

    operations = [
        migrations.AlterField(
            model_name='personaldocument',
            name='kind',
            field=models.CharField(choices=[('national_id', 'البطاقة الوطنية'), ('civil_id', 'هوية الأحوال المدنية'), ('residence_card', 'بطاقة السكن'), ('passport', 'جواز السفر'), ('nationality_certificate', 'شهادة الجنسية'), ('graduation_confirmation', 'تأييد التخرج'), ('graduation_certificate', 'وثيقة التخرج'), ('transcript', 'كشف الدرجات'), ('personal_photo', 'صورة شخصية'), ('appointment_order', 'أمر التعيين'), ('other', 'أخرى')], max_length=30, verbose_name='نوع الوثيقة'),
        ),
    ]
