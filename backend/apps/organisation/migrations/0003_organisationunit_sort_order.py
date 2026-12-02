from django.db import migrations, models


def number_siblings(apps, schema_editor):
    # يحفظ العرض الحالي: كل إخوة يُرقَّمون بترتيب إدخالهم 10، 20، 30…
    Unit = apps.get_model("organisation", "OrganisationUnit")
    groups = {}
    for unit in Unit.objects.order_by("pk").only("pk", "structure_version_id", "parent_id"):
        siblings = groups.setdefault((unit.structure_version_id, unit.parent_id), [])
        siblings.append(unit.pk)
    for siblings in groups.values():
        for position, pk in enumerate(siblings, start=1):
            Unit.objects.filter(pk=pk).update(sort_order=position * 10)


class Migration(migrations.Migration):

    dependencies = [
        ("organisation", "0002_position_allows_multiple_holders_positionassignment"),
    ]

    operations = [
        migrations.AddField(
            model_name="organisationunit",
            name="sort_order",
            field=models.IntegerField(
                default=0, help_text="Display order among sibling units — carries no authorization meaning."
            ),
        ),
        migrations.RunPython(number_siblings, migrations.RunPython.noop),
    ]
