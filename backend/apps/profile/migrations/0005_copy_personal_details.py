from django.db import migrations
from django.db.models import F

FIELDS = ("gender", "marital_status", "nationality_id", "updated_by_id")


def copy(apps, schema_editor):
    """Each PersonalDetails row goes to the Profile of the same account (matched by user, never by id:
    the two tables number people differently), then the address and contacts take that Profile's id."""
    PersonalDetails = apps.get_model("profile", "PersonalDetails")
    Profile = apps.get_model("profile", "Profile")
    ProfileAddress = apps.get_model("profile", "ProfileAddress")
    EmergencyContact = apps.get_model("profile", "EmergencyContact")

    new_id = {}
    for details in PersonalDetails.objects.all():
        profile, _ = Profile.objects.get_or_create(user_id=details.user_id)
        Profile.objects.filter(pk=profile.pk).update(**{field: getattr(details, field) for field in FIELDS})
        new_id[details.pk] = profile.pk

    # The address id is its primary key: go through negative ids first so no two rows ever share one.
    for old, new in new_id.items():
        ProfileAddress.objects.filter(profile=old).update(profile=-new)
        EmergencyContact.objects.filter(profile=old).update(profile=-new)
    ProfileAddress.objects.filter(profile__lt=0).update(profile=-F("profile"))
    EmergencyContact.objects.filter(profile__lt=0).update(profile=-F("profile"))


class Migration(migrations.Migration):
    dependencies = [
        ("profile", "0004_profile_personal_fields"),
    ]

    operations = [
        migrations.RunPython(copy, migrations.RunPython.noop),
    ]
