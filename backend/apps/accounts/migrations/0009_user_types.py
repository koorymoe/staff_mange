import django.db.models.deletion
from django.db import migrations, models


def copy_user_type_to_assignments(apps, schema_editor):
    User = apps.get_model("accounts", "User")
    UserTypeAssignment = apps.get_model("accounts", "UserTypeAssignment")
    UserTypeAssignment.objects.bulk_create(
        UserTypeAssignment(user_id=user_id, user_type_id=user_type_id)
        for user_id, user_type_id in User.objects.filter(user_type__isnull=False).values_list("id", "user_type_id")
    )


def restore_user_type_from_assignments(apps, schema_editor):
    # Going back to a single type keeps each account's earliest assignment
    User = apps.get_model("accounts", "User")
    UserTypeAssignment = apps.get_model("accounts", "UserTypeAssignment")
    first_type = {}
    for user_id, user_type_id in UserTypeAssignment.objects.order_by("created_at", "id").values_list(
        "user_id", "user_type_id"
    ):
        first_type.setdefault(user_id, user_type_id)
    for user_id, user_type_id in first_type.items():
        User.objects.filter(pk=user_id).update(user_type_id=user_type_id)


class Migration(migrations.Migration):

    dependencies = [
        ("accounts", "0008_user_email_verified"),
    ]

    operations = [
        # Frees the "users" reverse name for the new many-to-many relation
        migrations.AlterField(
            model_name="user",
            name="user_type",
            field=models.ForeignKey(
                blank=True,
                null=True,
                on_delete=django.db.models.deletion.PROTECT,
                related_name="+",
                to="accounts.usertype",
                verbose_name="نوع المستخدم",
            ),
        ),
        migrations.CreateModel(
            name="UserTypeAssignment",
            fields=[
                ("id", models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name="ID")),
                ("created_at", models.DateTimeField(auto_now_add=True, verbose_name="تاريخ الإنشاء")),
                ("updated_at", models.DateTimeField(auto_now=True, verbose_name="آخر تحديث")),
                (
                    "user",
                    models.ForeignKey(
                        on_delete=django.db.models.deletion.CASCADE,
                        related_name="user_type_assignments",
                        to="accounts.user",
                        verbose_name="الحساب",
                    ),
                ),
                (
                    "user_type",
                    models.ForeignKey(
                        on_delete=django.db.models.deletion.PROTECT,
                        related_name="assignments",
                        to="accounts.usertype",
                        verbose_name="نوع المستخدم",
                    ),
                ),
            ],
            options={
                "verbose_name": "إسناد نوع مستخدم",
                "verbose_name_plural": "إسنادات أنواع المستخدمين",
                "constraints": [
                    models.UniqueConstraint(fields=("user", "user_type"), name="unique_user_type_per_account")
                ],
            },
        ),
        migrations.AddField(
            model_name="user",
            name="user_types",
            field=models.ManyToManyField(
                blank=True,
                related_name="users",
                through="accounts.UserTypeAssignment",
                to="accounts.usertype",
                verbose_name="أنواع المستخدم",
            ),
        ),
        migrations.RunPython(copy_user_type_to_assignments, restore_user_type_from_assignments),
        migrations.RemoveField(
            model_name="user",
            name="user_type",
        ),
    ]
