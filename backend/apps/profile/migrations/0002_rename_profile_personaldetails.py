from django.db import migrations


class Migration(migrations.Migration):
    """Frees the name Profile in this app: the account Profile moves here next, and this one
    (gender, marital status, nationality) keeps its rows under PersonalDetails until they are merged in."""

    dependencies = [
        ("profile", "0001_initial"),
    ]

    operations = [
        migrations.RenameModel("Profile", "PersonalDetails"),
    ]
