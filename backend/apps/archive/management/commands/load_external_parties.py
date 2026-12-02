from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.archive.models import ExternalParty
from apps.archive.services.catalogs import save_catalog_row

# --- الجهات الخارجية الأولية لمراسلات الأرشيف. افتراضياً عرض فقط؛ لا يغيّر جهة موجودة بنفس الاسم ---

PARTIES = (
    # الوزارات والجهات الحكومية
    ("وزارة التعليم العالي والبحث العلمي", "Ministry of Higher Education and Scientific Research", "MINISTRY"),
    ("وزارة التربية", "Ministry of Education", "MINISTRY"),
    ("وزارة المالية", "Ministry of Finance", "MINISTRY"),
    ("وزارة التخطيط", "Ministry of Planning", "MINISTRY"),
    ("وزارة العمل والشؤون الاجتماعية", "Ministry of Labour and Social Affairs", "MINISTRY"),
    ("الأمانة العامة لمجلس الوزراء", "General Secretariat of the Council of Ministers", "GOVERNMENT"),
    ("ديوان الرقابة المالية الاتحادي", "Federal Board of Supreme Audit", "REGULATOR"),
    ("هيئة النزاهة الاتحادية", "Federal Commission of Integrity", "REGULATOR"),
    ("ديوان الوقف الشيعي", "Shia Endowment Diwan", "GOVERNMENT"),
    # الجامعات والمؤسسات الأكاديمية
    ("جامعة بغداد", "University of Baghdad", "UNIVERSITY"),
    ("الجامعة المستنصرية", "Al-Mustansiriya University", "UNIVERSITY"),
    ("جامعة بابل", "University of Babylon", "UNIVERSITY"),
    ("جامعة كربلاء", "University of Karbala", "UNIVERSITY"),
    ("جامعة الكوفة", "University of Kufa", "UNIVERSITY"),
    ("جامعة القادسية", "University of Al-Qadisiyah", "UNIVERSITY"),
    ("جامعة واسط", "University of Wasit", "UNIVERSITY"),
    ("جامعة الفرات الأوسط التقنية", "Al-Furat Al-Awsat Technical University", "UNIVERSITY"),
    ("جهاز الإشراف والتقويم العلمي", "", "ACADEMIC"),  # الاسم الإنكليزي لم يُعطَ في القائمة
    # الجهات المحلية في كربلاء
    ("ديوان محافظة كربلاء المقدسة", "Karbala Governorate", "GOVERNMENT"),
    ("مديرية تربية كربلاء", "Karbala Education Directorate", "GOVERNMENT"),
    ("مديرية بلدية كربلاء", "Karbala Municipality Directorate", "GOVERNMENT"),
    ("دائرة صحة كربلاء", "Karbala Health Directorate", "GOVERNMENT"),
    ("قيادة شرطة كربلاء", "Karbala Police Command", "GOVERNMENT"),
    ("غرفة تجارة كربلاء", "Karbala Chamber of Commerce", "OTHER"),
    # شركات ومصارف
    ("شركة زين العراق", "Zain Iraq", "COMPANY"),
    ("شركة آسياسيل", "Asiacell", "COMPANY"),
    ("شركة كورك تيليكوم", "Korek Telecom", "COMPANY"),
    ("المصرف العراقي للتجارة", "Trade Bank of Iraq", "BANK"),
    ("مصرف الرافدين", "Rafidain Bank", "BANK"),
)


class Command(BaseCommand):
    help = "يُدخل الجهات الخارجية الأولية. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        existing = set(ExternalParty.objects.values_list("name_ar", flat=True))
        add = [row for row in PARTIES if row[0] not in existing]
        labels = dict(ExternalParty.Kind.choices)
        for name_ar, name_en, kind in add:
            self.stdout.write(f"جهة: {name_ar} — {labels[kind]}" + (f" ({name_en})" if name_en else ""))
        self.stdout.write(f"المجموع: {len(add)} جديدة؛ {len(PARTIES) - len(add)} موجودة مسبقاً لم تُغيَّر.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for name_ar, name_en, kind in add:
                save_catalog_row(actor=manager, catalog_name="parties", name_ar=name_ar, name_en=name_en, kind=kind)
        self.stdout.write(self.style.SUCCESS(f"تمت إضافة {len(add)} جهة."))
