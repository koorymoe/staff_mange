import django.db.models.deletion
from django.db import migrations, models


class Migration(migrations.Migration):
    """Step 3: the address and contacts point at Profile again (a real foreign key), and
    PersonalDetails, now empty of anything the system needs, is removed."""

    dependencies = [
        ("profile", "0005_copy_personal_details"),
    ]

    operations = [
        migrations.AlterField(
            model_name="profileaddress",
            name="profile",
            field=models.OneToOneField(on_delete=django.db.models.deletion.CASCADE, primary_key=True,
                                       related_name="address", serialize=False, to="profile.profile",
                                       verbose_name="الملف"),
        ),
        migrations.AlterField(
            model_name="emergencycontact",
            name="profile",
            field=models.ForeignKey(on_delete=django.db.models.deletion.CASCADE, related_name="emergency_contacts",
                                    to="profile.profile", verbose_name="الملف"),
        ),
        migrations.DeleteModel(name="PersonalDetails"),
    ]
