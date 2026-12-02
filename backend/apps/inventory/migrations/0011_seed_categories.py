from django.db import migrations

CONSUMABLE, FIXED = "CONSUMABLE", "FIXED"

CATEGORIES = (
    ("13401", "الأثاث", FIXED),
    ("13402", "الأجهزة الكهربائية والإلكترونية العامة", FIXED),
    ("13403", "أجهزة الحاسوب وتقنية المعلومات", FIXED),
    ("13404", "الأجهزة والمعدات المكتبية", FIXED),
    ("13405", "القرطاسية والمستلزمات المكتبية", CONSUMABLE),
    ("13406", "الأجهزة والمعدات العلمية والمختبرية", FIXED),
    ("13407", "المستلزمات الطبية والإسعافات الأولية", CONSUMABLE),
    ("13408", "مواد التنظيف والنظافة العامة", CONSUMABLE),
    ("13409", "المواد الإنشائية ومواد الصيانة العامة", CONSUMABLE),
    ("13410", "قطع الغيار والمستلزمات الميكانيكية", CONSUMABLE),
    ("13411", "أجهزة التبريد والتكييف", FIXED),
    ("13412", "المعدات والأدوات الرياضية", FIXED),
    ("13413", "المواد الغذائية ومستلزمات المقصف", CONSUMABLE),
    ("13414", "الكتب والمصادر والمراجع", FIXED),
    ("13415", "مستلزمات الطباعة والنشر", CONSUMABLE),
    ("13416", "أجهزة الأمن والسلامة ومكافحة الحريق", FIXED),
    ("13417", "وسائط النقل وقطع غيارها", CONSUMABLE),
    ("13418", "المستلزمات الزراعية وتنسيق الحدائق", CONSUMABLE),
    ("13419", "الأجهزة السمعية والبصرية والتعليمية", FIXED),
    ("13420", "مواد وأدوات متنوعة", CONSUMABLE),
)


def seed_categories(apps, schema_editor):
    Category = apps.get_model("inventory", "Category")
    for code, name_ar, kind in CATEGORIES:
        Category.objects.get_or_create(code=code, defaults={"name_ar": name_ar, "kind": kind})


class Migration(migrations.Migration):

    dependencies = [
        ("inventory", "0010_alter_stockdocumentline_quantity"),
    ]

    operations = [
        migrations.RunPython(seed_categories, migrations.RunPython.noop),
    ]
