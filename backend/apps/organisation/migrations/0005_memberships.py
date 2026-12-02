import django.db.models.deletion
from django.db import migrations, models


class Migration(migrations.Migration):

    dependencies = [
        ("accounts", "0010_phone_login_code"),
        ("organisation", "0004_unit_settings"),
    ]

    operations = [
        migrations.CreateModel(
            name="MembershipType",
            fields=[
                ("id", models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name="ID")),
                ("created_at", models.DateTimeField(auto_now_add=True, verbose_name="تاريخ الإنشاء")),
                ("updated_at", models.DateTimeField(auto_now=True, verbose_name="آخر تحديث")),
                ("code", models.SlugField(unique=True)),
                ("name_en", models.CharField(max_length=100)),
                ("name_ar", models.CharField(blank=True, max_length=100, null=True)),
                ("is_primary", models.BooleanField(default=False, help_text="A primary membership: a person holds at most one in force at any time, across all units.")),
                ("allows_multiple", models.BooleanField(default=True, help_text="A person may hold several of this type at once, in different units.")),
                ("is_active", models.BooleanField(default=True)),
            ],
            options={"ordering": ["name_en"]},
        ),
        migrations.CreateModel(
            name="UnitMembership",
            fields=[
                ("id", models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name="ID")),
                ("created_at", models.DateTimeField(auto_now_add=True, verbose_name="تاريخ الإنشاء")),
                ("updated_at", models.DateTimeField(auto_now=True, verbose_name="آخر تحديث")),
                ("start_date", models.DateField()),
                ("end_date", models.DateField(blank=True, help_text="Inclusive. Empty: open-ended.", null=True)),
                ("note", models.TextField(blank=True)),
                ("is_active", models.BooleanField(default=True, editable=False, help_text="False: cancelled (recorded in error).")),
                ("cancelled_at", models.DateTimeField(blank=True, editable=False, null=True)),
                ("cancellation_reason", models.TextField(blank=True, editable=False)),
                ("membership_type", models.ForeignKey(on_delete=django.db.models.deletion.PROTECT, related_name="memberships", to="organisation.membershiptype")),
                ("organisation_unit", models.ForeignKey(on_delete=django.db.models.deletion.PROTECT, related_name="memberships", to="organisation.organisationunit")),
                ("profile", models.ForeignKey(on_delete=django.db.models.deletion.PROTECT, related_name="unit_memberships", to="accounts.profile")),
            ],
            options={
                "ordering": ["-start_date", "pk"],
                "indexes": [models.Index(fields=["profile", "is_active"], name="unit_membership_person_idx")],
                "constraints": [
                    models.CheckConstraint(
                        condition=models.Q(("end_date__isnull", True), ("end_date__gte", models.F("start_date")), _connector="OR"),
                        name="unit_membership_end_not_before_start",
                    ),
                    models.CheckConstraint(
                        condition=models.Q(
                            models.Q(("cancelled_at__isnull", True), ("is_active", True)),
                            models.Q(("cancelled_at__isnull", False), ("is_active", False)),
                            _connector="OR",
                        ),
                        name="unit_membership_cancellation_consistent",
                    ),
                    models.UniqueConstraint(
                        condition=models.Q(("end_date__isnull", True), ("is_active", True)),
                        fields=("profile", "organisation_unit", "membership_type"),
                        name="unique_open_membership_per_person_unit_type",
                    ),
                ],
            },
        ),
    ]
