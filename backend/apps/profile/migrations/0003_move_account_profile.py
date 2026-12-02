
import django.db.models.deletion
from django.conf import settings
from django.db import migrations, models


def move_content_type(apps, schema_editor):
    # سجلات التدقيق والصلاحيات تشير إلى نوع المحتوى برقمه؛ نغيّر اسم تطبيقه فقط فيبقى الرقم نفسه
    ContentType = apps.get_model("contenttypes", "ContentType")
    ContentType.objects.filter(app_label="accounts", model="profile").update(app_label="profile")


def restore_content_type(apps, schema_editor):
    ContentType = apps.get_model("contenttypes", "ContentType")
    ContentType.objects.filter(app_label="profile", model="profile").update(app_label="accounts")


class Migration(migrations.Migration):
    """Moves the account Profile class into this app without touching the database: the table
    accounts_profile keeps its name, rows and ids, so every foreign key to it stays valid.
    accounts.0011 removes the class from accounts the same way, once every app points here."""

    dependencies = [
        ("profile", "0002_rename_profile_personaldetails"),
        ("accounts", "0010_phone_login_code"),
        ("contenttypes", "0002_remove_content_type_name"),
        migrations.swappable_dependency(settings.AUTH_USER_MODEL),
    ]

    operations = [
        migrations.SeparateDatabaseAndState(
            state_operations=[
                migrations.CreateModel(
            name="Profile",
            fields=[
                (
                    "id",
                    models.BigAutoField(
                        auto_created=True,
                        primary_key=True,
                        serialize=False,
                        verbose_name="ID",
                    ),
                ),
                (
                    "created_at",
                    models.DateTimeField(
                        auto_now_add=True, verbose_name="تاريخ الإنشاء"
                    ),
                ),
                (
                    "updated_at",
                    models.DateTimeField(auto_now=True, verbose_name="آخر تحديث"),
                ),
                (
                    "first_name",
                    models.CharField(
                        blank=True, max_length=100, verbose_name="الاسم الأول"
                    ),
                ),
                (
                    "middle_name",
                    models.CharField(
                        blank=True, max_length=100, verbose_name="الاسم الأوسط"
                    ),
                ),
                (
                    "last_name",
                    models.CharField(blank=True, max_length=100, verbose_name="اللقب"),
                ),
                (
                    "display_name",
                    models.CharField(
                        blank=True, max_length=150, verbose_name="الاسم المعروض"
                    ),
                ),
                (
                    "user",
                    models.OneToOneField(
                        on_delete=django.db.models.deletion.PROTECT,
                        related_name="profile",
                        to=settings.AUTH_USER_MODEL,
                        verbose_name="الحساب",
                    ),
                ),
            ],
            options={
                "verbose_name": "ملف شخصي",
                "verbose_name_plural": "الملفات الشخصية",
                "db_table": "accounts_profile",
            },
        ),
            ],
            database_operations=[],
        ),
        migrations.RunPython(move_content_type, restore_content_type),
    ]
