from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction
from django.utils.text import slugify

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.commendations.models import CommendationIssuer

# --- الجهات المانحة لكتب الشكر: نفس الجهات الحكومية والأكاديمية في قائمة الأرشيف (بلا الشركات والمصارف) ---
# افتراضياً عرض فقط؛ لا يغيّر جهة موجودة بنفس الاسم أو الرمز.

# نسخة من قائمة الأرشيف (لا يستورد تطبيقٌ الأرشيفَ: قاعدة استقلال الأرشيف)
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

KINDS = {"MINISTRY", "GOVERNMENT", "REGULATOR", "UNIVERSITY", "ACADEMIC"}
CODES = {"جهاز الإشراف والتقويم العلمي": "supervision-and-scientific-evaluation"}


class Command(BaseCommand):
    help = "يُدخل الجهات المانحة لكتب الشكر. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true")
        parser.add_argument("--actor")

    def handle(self, *args, confirm, actor, **options):
        names = set(CommendationIssuer.objects.values_list("name_ar", flat=True))
        codes = set(CommendationIssuer.objects.values_list("code", flat=True))
        add = []
        for name_ar, name_en, kind in PARTIES:
            code = CODES.get(name_ar) or slugify(name_en)[:50]
            if kind in KINDS and name_ar not in names and code not in codes:
                add.append((code, name_ar, name_en))
                self.stdout.write(f"{code}: {name_ar}")
        self.stdout.write(f"المجموع: {len(add)} جديدة.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for code, name_ar, name_en in add:
                row = CommendationIssuer.objects.create(code=code, name_ar=name_ar, name_en=name_en)
                record_event(AuditLog.Action.CREATE, actor=manager, target=row, changes={"event": "commendation_issuer", "source": "load_commendation_issuers"})
        self.stdout.write(self.style.SUCCESS(f"تمت إضافة {len(add)} جهة."))
