from django.db import migrations, models


class Migration(migrations.Migration):

    dependencies = [("archive", "0004_archive_record")]

    operations = [
        migrations.RemoveConstraint(model_name="attachmentpolicy", name="archive_attachment_policy_bytes_positive"),
        migrations.RemoveConstraint(model_name="attachmentpolicy", name="archive_attachment_policy_pages_positive"),
        migrations.AddField(
            model_name="attachmentpolicy",
            name="key",
            field=models.CharField(default="default", editable=False, max_length=16, unique=True),
        ),
        migrations.AlterField(
            model_name="attachmentpolicy",
            name="max_file_bytes",
            field=models.PositiveBigIntegerField(verbose_name="أقصى حجم للملف (بايت)"),
        ),
        migrations.AlterField(
            model_name="attachmentpolicy",
            name="max_pages",
            field=models.PositiveIntegerField(help_text="الصورة تُحسب صفحة واحدة.", verbose_name="أقصى عدد صفحات PDF"),
        ),
        migrations.AddConstraint(
            model_name="attachmentpolicy",
            constraint=models.CheckConstraint(condition=models.Q(("key", "default")),
                                              name="archive_attachment_policy_single_row"),
        ),
        migrations.AddConstraint(
            model_name="attachmentpolicy",
            constraint=models.CheckConstraint(condition=models.Q(("max_file_bytes__gte", 1)),
                                              name="archive_attachment_policy_bytes_positive"),
        ),
        migrations.AddConstraint(
            model_name="attachmentpolicy",
            constraint=models.CheckConstraint(condition=models.Q(("max_pages__gte", 1)),
                                              name="archive_attachment_policy_pages_positive"),
        ),
    ]
