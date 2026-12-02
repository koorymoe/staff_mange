from django.db import migrations, models


class Migration(migrations.Migration):

    dependencies = [
        ("organisation", "0003_organisationunit_sort_order"),
    ]

    operations = [
        migrations.AddField(
            model_name="organisationunit",
            name="requires_head",
            field=models.BooleanField(
                default=False, help_text="The unit is expected to have a head (a leadership position someone holds). Never blocks saving."
            ),
        ),
        migrations.AddField(
            model_name="organisationunit",
            name="requires_official_email",
            field=models.BooleanField(
                default=False, help_text="The unit is expected to have its own official email address. Never blocks saving."
            ),
        ),
        migrations.AddField(
            model_name="organisationunit",
            name="official_email",
            field=models.EmailField(blank=True, help_text="The unit's own official email address, when it has one.", max_length=254),
        ),
    ]
