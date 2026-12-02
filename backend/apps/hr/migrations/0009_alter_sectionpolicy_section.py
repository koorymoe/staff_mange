from django.db import migrations, models


class Migration(migrations.Migration):

    dependencies = [
        ('hr', '0008_sectionpolicy'),
    ]

    operations = [
        migrations.AlterField(
            model_name='sectionpolicy',
            name='section',
            field=models.CharField(help_text='اسم القسم، أو field:<قسم>.<حقل> لاستثناء حقل.', max_length=80, unique=True, verbose_name='القسم'),
        ),
    ]
