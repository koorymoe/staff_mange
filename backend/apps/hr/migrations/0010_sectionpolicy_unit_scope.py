import django.db.models.deletion
from django.db import migrations, models


class Migration(migrations.Migration):

    dependencies = [
        ('hr', '0009_alter_sectionpolicy_section'),
        ('organisation', '0005_memberships'),
    ]

    operations = [
        migrations.AlterField(
            model_name='sectionpolicy',
            name='section',
            field=models.CharField(help_text='اسم القسم، أو field:<قسم>.<حقل> لاستثناء حقل.', max_length=80, verbose_name='القسم'),
        ),
        migrations.AddField(
            model_name='sectionpolicy',
            name='organisation_unit',
            field=models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.CASCADE, related_name='+', to='organisation.organisationunit', verbose_name='الوحدة'),
        ),
        migrations.AddField(
            model_name='sectionpolicy',
            name='include_children',
            field=models.BooleanField(default=True, verbose_name='تشمل الوحدات التابعة'),
        ),
        migrations.AddConstraint(
            model_name='sectionpolicy',
            constraint=models.UniqueConstraint(condition=models.Q(('organisation_unit__isnull', True)), fields=('section',), name='hr_policy_one_college_rule'),
        ),
        migrations.AddConstraint(
            model_name='sectionpolicy',
            constraint=models.UniqueConstraint(fields=('section', 'organisation_unit'), name='hr_policy_one_rule_per_unit'),
        ),
    ]
