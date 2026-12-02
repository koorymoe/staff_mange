"""أقسام الصلاحيات: القسم هو أول جزء من رمز الصلاحية (inventory.view_stock ← inventory).

تُستعمل لعرض الصلاحيات شجرةً حسب القسم بدل قائمة مسطحة، ولتحديد قسم النموذج الجاهز.
"""

SECTION_LABELS = {
    "accounts": "الحسابات",
    "activities": "النشاطات الوظيفية",
    "archive": "الأرشفة الإلكترونية",
    "assignments": "التكليفات",
    "commendations": "كتب الشكر والتقدير",
    "contact_types": "وسائل الاتصال",
    "correspondence": "المراسلات",
    "document": "الوثائق",
    "halls": "حجز القاعات",
    "hr": "الموارد البشرية",
    "institution": "المؤسسات",
    "inventory": "المخزن",
    "leaves": "الإجازات",
    "notifications": "التبليغات",
    "organisation": "الهيكل التنظيمي",
    "procurement": "المشتريات",
    "requests": "الطلبات الإدارية",
    "support": "الدعم التقني",
    "system": "إعدادات النظام",
    "workflow": "مسارات العمل",
}


def section_of(code):
    return code.split(".", 1)[0]


def section_label(section):
    return SECTION_LABELS.get(section, section)


def grouped(permissions):
    """[(القسم، اسمه العربي، صلاحياته)] مرتبة حسب القسم."""
    sections = {}
    for permission in permissions:
        sections.setdefault(section_of(permission.code), []).append(permission)
    return [(key, section_label(key), rows) for key, rows in sorted(sections.items())]
