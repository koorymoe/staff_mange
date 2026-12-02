from django.db import migrations
from django.utils import timezone

POLICIES = [
    (
        "acceptable-use",
        "سياسة الاستخدام المقبول والاحترام المتبادل",
        "أتعهد باستخدام النظام الجامعي بطريقة مسؤولة ومحترمة، والالتزام بالأنظمة والتعليمات المعتمدة في الجامعة، "
        "وعدم استخدام الحساب أو النظام بطريقة تسيء إلى الآخرين أو تعطل الخدمات أو تؤثر في بيئة العمل والتعليم.",
    ),
    (
        "no-abuse",
        "سياسة عدم الإساءة",
        "أتعهد بعدم استخدام النظام للإساءة أو التشهير أو التهديد أو التنمر أو نشر أي محتوى مسيء أو مهين "
        "بحق أي شخص أو جهة داخل الجامعة.",
    ),
    (
        "no-disturbance",
        "سياسة عدم الإزعاج",
        "أتعهد بعدم استخدام النظام لإرسال رسائل أو طلبات أو محتوى غير ضروري أو متكرر بطريقة تؤدي إلى إزعاج "
        "المستخدمين الآخرين أو تعطيل أعمالهم أو التأثير في أداء النظام.",
    ),
    (
        "privacy",
        "سياسة احترام الخصوصية",
        "أتعهد باحترام خصوصية الآخرين وعدم الاطلاع على المعلومات أو الملفات أو البيانات التي لا أملك صلاحية "
        "الوصول إليها، وعدم نسخها أو مشاركتها أو استخدامها خارج الغرض المسموح به.",
    ),
    (
        "account-confidentiality",
        "سياسة سرية الحساب",
        "أتعهد بالمحافظة على سرية اسم المستخدم وكلمة المرور ووسائل الدخول الخاصة بحسابي، وعدم مشاركتها مع أي "
        "شخص آخر، وأتحمل مسؤولية الإجراءات التي يتم تنفيذها من خلال حسابي وفقًا للأنظمة والتعليمات المعتمدة.",
    ),
    (
        "responsible-use",
        "سياسة الاستخدام المسؤول",
        "أتعهد باستخدام الصلاحيات الممنوحة لي ضمن حدود مسؤوليتي الوظيفية أو الأكاديمية، وعدم محاولة تجاوز "
        "الصلاحيات أو الوصول إلى وظائف أو بيانات غير مصرح لي باستخدامها.",
    ),
    (
        "content",
        "سياسة المحتوى",
        "أتعهد بعدم استخدام النظام لإنشاء أو رفع أو نشر أي محتوى مخالف للقوانين أو الأنظمة أو التعليمات الجامعية "
        "أو يتضمن إساءة أو تهديدًا أو تحريضًا أو انتهاكًا لحقوق الآخرين.",
    ),
    (
        "reporting",
        "سياسة الإبلاغ",
        "أتعهد بإبلاغ الجهة المختصة عند اكتشاف أي استخدام غير مصرح به لحسابي أو أي مشكلة أمنية أو سلوك قد يؤثر "
        "في سلامة النظام أو بيانات المستخدمين.",
    ),
]

OPERATORS = [("zain-iraq", "Zain Iraq"), ("asiacell", "Asiacell"), ("korek", "Korek")]


def seed(apps, schema_editor):
    Policy = apps.get_model("accounts", "Policy")
    PhoneCountry = apps.get_model("accounts", "PhoneCountry")
    PhoneOperator = apps.get_model("accounts", "PhoneOperator")

    now = timezone.now()
    for code, title, content in POLICIES:
        Policy.objects.get_or_create(
            code=code,
            version=1,
            defaults={"title": title, "content": content, "is_required": True, "published_at": now},
        )

    iraq, _ = PhoneCountry.objects.get_or_create(
        code="IQ",
        defaults={
            "name": "العراق",
            "calling_code": "964",
            "trunk_prefix": "0",
            "min_length": 10,
            "max_length": 10,
            "is_default": True,
        },
    )
    for code, name in OPERATORS:
        PhoneOperator.objects.get_or_create(country=iraq, code=code, defaults={"name": name})


def unseed(apps, schema_editor):
    apps.get_model("accounts", "PhoneOperator").objects.filter(
        country__code="IQ", code__in=[code for code, _ in OPERATORS]
    ).delete()
    apps.get_model("accounts", "PhoneCountry").objects.filter(code="IQ").delete()
    apps.get_model("accounts", "Policy").objects.filter(
        code__in=[code for code, _, _ in POLICIES], version=1
    ).delete()


class Migration(migrations.Migration):
    dependencies = [
        ("accounts", "0002_account_foundation"),
    ]

    operations = [
        migrations.RunPython(seed, unseed),
    ]
