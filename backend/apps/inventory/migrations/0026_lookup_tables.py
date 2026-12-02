"""Turn four lists that were fixed in code into tables the admin edits.

The existing rows keep their values: each old code (e.g. "FIXED", "PIECE") becomes a row in its new table,
and every category, item, location and attribute is pointed at that row before the old column goes.
"""

import django.db.models.deletion
from django.db import migrations, models

import apps.inventory.models.lookups

# The lists as they were in choices.py, so nothing already stored loses its name.
STARTING_ROWS = {
    "UnitOfMeasure": [
        ("PIECE", "قطعة"), ("SET", "طقم"), ("KG", "كغم"), ("LITER", "لتر"), ("METER", "متر"), ("ROLL", "لفة"),
    ],
    "CategoryType": [("CONSUMABLE", "مستهلكة"), ("FIXED", "ثابتة")],
    "LocationType": [
        ("ROOM", "غرفة"), ("SHELF", "رف"), ("BIN", "درج"), ("HALL", "قاعة"), ("LAB", "مختبر"), ("OFFICE", "مكتب"),
    ],
    "AttributeValueType": [("TEXT", "نص"), ("NUMBER", "رقم"), ("CHOICE", "اختيار من قائمة")],
}

# (model holding the field, old column, new table)
MOVES = [
    ("Item", "unit", "UnitOfMeasure"),
    ("Category", "kind", "CategoryType"),
    ("Location", "kind", "LocationType"),
    ("CategoryAttribute", "value_type", "AttributeValueType"),
]


def seed_and_copy(apps, schema_editor):
    for table, rows in STARTING_ROWS.items():
        Lookup = apps.get_model("inventory", table)
        for code, name_ar in rows:
            Lookup.objects.get_or_create(code=code, defaults={"name_ar": name_ar, "is_approved": True})
    for model_name, old, table in MOVES:
        Model = apps.get_model("inventory", model_name)
        Lookup = apps.get_model("inventory", table)
        for row in Model.objects.all():
            code = getattr(row, old) or "UNKNOWN"
            # A value outside the old list (typed in by hand) still gets its own row rather than being dropped.
            lookup, _ = Lookup.objects.get_or_create(code=code, defaults={"name_ar": code, "is_approved": True})
            setattr(row, f"{old}_ref", lookup)
            row.save(update_fields=[f"{old}_ref"])


def copy_back(apps, schema_editor):
    """Undo: write each row's code back into the old text column."""
    for model_name, old, _ in MOVES:
        Model = apps.get_model("inventory", model_name)
        for row in Model.objects.select_related(f"{old}_ref"):
            setattr(row, old, getattr(row, f"{old}_ref").code)
            row.save(update_fields=[old])


def old_column(model_name, old, table, *, nullable):
    """The old text column. Made nullable before it is dropped, so undoing the drop can re-add it empty."""
    choices = STARTING_ROWS[table]
    default = {"default": "PIECE"} if model_name == "Item" else {}
    return migrations.AlterField(
        model_name=model_name.lower(),
        name=old,
        field=models.CharField(max_length=16, choices=choices, null=nullable, **default),
    )


def lookup_table(name, verbose_name, verbose_name_plural):
    return migrations.CreateModel(
        name=name,
        fields=[
            ("id", models.BigAutoField(auto_created=True, primary_key=True, serialize=False, verbose_name="ID")),
            ("created_at", models.DateTimeField(auto_now_add=True, verbose_name="تاريخ الإنشاء")),
            ("updated_at", models.DateTimeField(auto_now=True, verbose_name="آخر تحديث")),
            ("code", models.CharField(max_length=20, unique=True, verbose_name="الرمز")),
            ("name_ar", models.CharField(max_length=100, unique=True, verbose_name="الاسم")),
            ("is_active", models.BooleanField(default=True, verbose_name="فعال")),
            ("is_approved", models.BooleanField(default=False, verbose_name="معتمد")),
        ],
        options={
            "verbose_name": verbose_name,
            "verbose_name_plural": verbose_name_plural,
            "ordering": ["code"],
            "abstract": False,
        },
    )


def temporary_link(model_name, old, table):
    return migrations.AddField(
        model_name=model_name.lower(),
        name=f"{old}_ref",
        field=models.ForeignKey(
            null=True, on_delete=django.db.models.deletion.PROTECT, related_name="+", to=f"inventory.{table.lower()}"
        ),
    )


class Migration(migrations.Migration):

    dependencies = [
        ("inventory", "0025_item_is_approved_location_is_approved_and_more"),
    ]

    operations = [
        lookup_table("UnitOfMeasure", "وحدة قياس", "وحدات القياس"),
        lookup_table("CategoryType", "نوع فئة", "أنواع الفئات"),
        lookup_table("LocationType", "نوع موقع", "أنواع المواقع"),
        lookup_table("AttributeValueType", "نوع قيمة", "أنواع قيم الخصائص"),
        *[temporary_link(*move) for move in MOVES],
        *[old_column(*move, nullable=True) for move in MOVES],
        migrations.RunPython(seed_and_copy, copy_back),
        *[migrations.RemoveField(model_name=model.lower(), name=old) for model, old, _ in MOVES],
        *[
            migrations.RenameField(model_name=model.lower(), old_name=f"{old}_ref", new_name=old)
            for model, old, _ in MOVES
        ],
        migrations.AlterField(
            model_name="item",
            name="unit",
            field=models.ForeignKey(
                default=apps.inventory.models.lookups.default_unit,
                on_delete=django.db.models.deletion.PROTECT,
                related_name="items",
                to="inventory.unitofmeasure",
                verbose_name="وحدة القياس",
            ),
        ),
        migrations.AlterField(
            model_name="category",
            name="kind",
            field=models.ForeignKey(
                on_delete=django.db.models.deletion.PROTECT,
                related_name="categories",
                to="inventory.categorytype",
                verbose_name="النوع",
            ),
        ),
        migrations.AlterField(
            model_name="location",
            name="kind",
            field=models.ForeignKey(
                on_delete=django.db.models.deletion.PROTECT,
                related_name="locations",
                to="inventory.locationtype",
                verbose_name="نوع الموقع",
            ),
        ),
        migrations.AlterField(
            model_name="categoryattribute",
            name="value_type",
            field=models.ForeignKey(
                on_delete=django.db.models.deletion.PROTECT,
                related_name="attributes",
                to="inventory.attributevaluetype",
                verbose_name="نوع القيمة",
            ),
        ),
    ]
