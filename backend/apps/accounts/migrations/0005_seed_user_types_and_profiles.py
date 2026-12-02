from django.db import migrations

USER_TYPES = [
    ("student", "طالب"),
    ("teaching_staff", "تدريسي"),
    ("employee", "موظف"),
    ("other", "أخرى"),
]


def seed_user_types(apps, schema_editor):
    UserType = apps.get_model("accounts", "UserType")
    for code, name in USER_TYPES:
        UserType.objects.get_or_create(code=code, defaults={"name": name})


def unseed_user_types(apps, schema_editor):
    apps.get_model("accounts", "UserType").objects.filter(
        code__in=[code for code, _ in USER_TYPES], users__isnull=True
    ).delete()


def create_missing_profiles(apps, schema_editor):
    User = apps.get_model("accounts", "User")
    Profile = apps.get_model("accounts", "Profile")
    Profile.objects.bulk_create(Profile(user=user) for user in User.objects.filter(profile__isnull=True))


class Migration(migrations.Migration):
    dependencies = [
        ("accounts", "0004_user_type"),
    ]

    operations = [
        migrations.RunPython(seed_user_types, unseed_user_types),
        migrations.RunPython(create_missing_profiles, migrations.RunPython.noop),
    ]
