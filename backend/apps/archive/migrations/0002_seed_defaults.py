from django.db import migrations

LEVELS = [
    {"code": "normal", "name_ar": "عادي", "name_en": "Normal", "rank": 1, "required_code": ""},
    {"code": "confidential", "name_ar": "سري", "name_en": "Confidential", "rank": 2,
     "required_code": "archive.view_confidential"},
    {"code": "secret", "name_ar": "سري جداً", "name_en": "Top secret", "rank": 3,
     "required_code": "archive.view_secret"},
]

POLICIES = [
    {"direction": "IN", "prefix": "IN"},
    {"direction": "OUT", "prefix": "OUT"},
]


def seed(apps, schema_editor):
    level = apps.get_model("archive", "ConfidentialityLevel")
    policy = apps.get_model("archive", "NumberingPolicy")
    for row in LEVELS:
        level.objects.get_or_create(code=row["code"], defaults=row)
    for row in POLICIES:
        if not policy.objects.filter(direction=row["direction"]).exists():
            policy.objects.create(
                direction=row["direction"], version=1, parts=["PREFIX", "YEAR", "SEQUENCE"], prefix=row["prefix"],
                separator="-", padding=4, start_at=1, reset="YEARLY", year_source="REGISTRATION",
                entry_mode="AUTO", is_current=True,
            )


class Migration(migrations.Migration):

    dependencies = [("archive", "0001_initial")]

    operations = [migrations.RunPython(seed, migrations.RunPython.noop)]
