import django.db.models.deletion
from django.conf import settings
from django.db import migrations, models


class Migration(migrations.Migration):
    """Step 1 of merging PersonalDetails into Profile: Profile gets gender, marital status,
    nationality and updated_by, and the address and emergency contacts let go of PersonalDetails
    for a moment (plain ids on the same profile_id columns) so 0005 can renumber them."""

    dependencies = [
        ("profile", "0003_move_account_profile"),
        ("geo", "0001_initial"),
        migrations.swappable_dependency(settings.AUTH_USER_MODEL),
    ]

    operations = [
        migrations.AddField(
            model_name="profile",
            name="gender",
            field=models.CharField(blank=True, choices=[("MALE", "ذكر"), ("FEMALE", "أنثى")], max_length=10,
                                   verbose_name="الجنس"),
        ),
        migrations.AddField(
            model_name="profile",
            name="marital_status",
            field=models.CharField(blank=True, choices=[("SINGLE", "أعزب"), ("MARRIED", "متزوج"), ("DIVORCED", "مطلق"),
                                                        ("WIDOWED", "أرمل")], max_length=10,
                                   verbose_name="الحالة الاجتماعية"),
        ),
        migrations.AddField(
            model_name="profile",
            name="nationality",
            field=models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.PROTECT, related_name="+",
                                    to="geo.country", verbose_name="الجنسية"),
        ),
        migrations.AddField(
            model_name="profile",
            name="updated_by",
            field=models.ForeignKey(blank=True, null=True, on_delete=django.db.models.deletion.SET_NULL, related_name="+",
                                    to=settings.AUTH_USER_MODEL, verbose_name="آخر من عدّل"),
        ),
        migrations.AlterField(
            model_name="profileaddress",
            name="profile",
            field=models.BigIntegerField(db_column="profile_id", primary_key=True, serialize=False, verbose_name="الملف"),
        ),
        migrations.AlterField(
            model_name="emergencycontact",
            name="profile",
            field=models.BigIntegerField(db_column="profile_id", db_index=True, verbose_name="الملف"),
        ),
    ]
