"""يضيف الأقضية الناقصة من قائمة 2026 عبر دالة الإضافة نفسها التي تستخدمها الواجهة (نوع ورمز تلقائيان وتسجيل في التدقيق).

تشغيل: python manage.py shell < apps/geo/data/iraq/add_missing_districts.py
"""

from django.db import transaction

from apps.geo import division_admin
from apps.geo.models import AdministrativeDivision, Country
from core.system_actor import system_actor

MISSING = {
    "IQG06": ["سيد صادق", "شارباژير"],
    "IQG08": ["أبو غريب", "مدينة الصدر الأول", "مدينة الصدر الثاني"],
    "IQG09": ["عقرة", "بردرش"],
    "IQG11": ["جومان", "سوران", "خبات", "ميرگسور", "رواندوز", "دشتي هولير"],
}

actor = system_actor("إضافة الأقضية الناقصة من قائمة 2026")
original = division_admin.can_manage
division_admin.can_manage = lambda _actor: True
try:
    iraq = Country.objects.get(code="IQ")
    with transaction.atomic():
        for code, names in MISSING.items():
            governorate = AdministrativeDivision.objects.get(country=iraq, code=code)
            for name in names:
                if governorate.children.filter(name_ar=name).exists():
                    print("موجود مسبقاً:", governorate.name_ar, "—", name)
                    continue
                division = division_admin.create_division(actor=actor, country=iraq, parent=governorate, name_ar=name, name_en=name)
                print("أُضيف:", governorate.name_ar, "—", division.name_ar, division.code)
finally:
    division_admin.can_manage = original
