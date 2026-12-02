import django.core.validators
from django.db import migrations, models


class Migration(migrations.Migration):

    dependencies = [("hr", "0014_document_archive")]

    operations = [
        migrations.AddField(model_name="personalrecord", name="job_title",
                            field=models.CharField(blank=True, max_length=150, verbose_name="العنوان الوظيفي")),
        migrations.AddField(model_name="personalrecord", name="employment_type",
                            field=models.CharField(blank=True, choices=[("permanent", "ملاك دائم"), ("contract", "عقد"), ("daily", "أجر يومي"),
                                                                        ("external", "محاضر خارجي")], max_length=20, verbose_name="نوع التعيين")),
        migrations.AddField(model_name="personalrecord", name="appointment_date",
                            field=models.DateField(blank=True, null=True, verbose_name="تاريخ التعيين")),
        migrations.AddField(model_name="personalrecord", name="job_grade",
                            field=models.PositiveSmallIntegerField(blank=True, null=True, validators=[
                                django.core.validators.MinValueValidator(1), django.core.validators.MaxValueValidator(10)],
                                verbose_name="الدرجة الوظيفية")),
        migrations.AddField(model_name="personalrecord", name="grade_step",
                            field=models.PositiveSmallIntegerField(blank=True, null=True, validators=[
                                django.core.validators.MinValueValidator(1), django.core.validators.MaxValueValidator(11)],
                                verbose_name="المرحلة")),
    ]
