"""يُدخل دليل التحويلات الداخلية من الورقة المعتمدة. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor.

آمن للتكرار: الرقم الموجود باسم فارغ يُكمَّل اسمه، والرقم الموجود باسم مختلف لا يُغيَّر (يُعرض للمراجعة).
الأرقام غير المخصصة في الورقة لا تُضاف؛ تُضاف لاحقاً من «جداول الحسابات ← التحويلات» حين تُخصَّص.
التهجئة صُحّحت إملائياً فقط (شعبت ← شعبة، شون ← شؤون، وحده ← وحدة)؛ الأسماء كما في الورقة.
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.accounts.models import Extension
from apps.audit.models import AuditLog
from apps.audit.services import record_event

NAMED = (
    ("1100", "السيد العميد"),
    ("1005", "مكتب العميد"),
    ("1001", "أمانة مجلس الكلية"),
    ("1010", "معاون العميد الإداري"),
    ("1012", "مكتب معاون العميد الإداري"),
    ("1020", "معاون العميد للشؤون العلمية"),
    ("1025", "مكتب معاون العميد للشؤون العلمية"),
    ("1002", "وحدة البريد المركزي والقلم السري"),
    ("1003", "وحدة الترقيات العلمية"),
    ("1004", "وحدة المجلة العلمية"),
    ("1013", "شعبة الشؤون المالية"),
    ("1014", "شعبة الشؤون الهندسية"),
    ("1015", "شعبة الموارد الهندسية"),  # كما في الورقة؛ راجِعيه (ربما «الموارد البشرية»)
    ("1056", "شعبة شؤون الديوان"),
    ("1017", "شعبة تقنيات المعلومات"),
    ("1045", "قسم إدارة المشاريع"),
    ("1044", "قسم الوسائط المتعددة والإعلام الرقمي"),
    ("1043", "قسم التحليلات"),
    ("1042", "قسم الهندسة المدني"),
    ("1022", "شعبة الإعلام والاتصال الحكومي"),
    ("1021", "شعبة التصاريح الأمنية"),
    ("1024", "شعبة المتابعة"),
    ("1026", "شعبة التسجيل وشؤون الطلبة"),
    ("1027", "شعبة الشؤون العلمية"),
    ("1028", "شعبة الدراسات والتخطيط والإحصاء"),
    ("1029", "شعبة التعليم المستمر"),
    ("1031", "شعبة الأنشطة الطلابية"),
    ("1032", "شعبة المكتب"),
    ("1033", "شعبة الضمان والجودة والتقدم"),
    ("1030", "وحدة العلاقات"),
    ("1062", "الخدمية"),
    ("1006", "المطبخ"),
    ("1000", "الاستعلامات"),
)

# أرقام مدرجة في الورقة بلا اسم (غير مخصصة بعد)
UNNAMED = ("1007", "1008", "1009", "1016", "1018", "1019", "1034", "1035", "1036", "1037", "1038", "1039", "1040",
           "1041", "1046", "1047", "1048", "1049", "1050", "1051", "1052", "1053", "1054", "1055", "1057", "1058",
           "1059", "1060", "1061")


class Command(BaseCommand):
    help = "يُدخل دليل التحويلات الداخلية من الورقة. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        existing = {row.extension_number: row for row in Extension.objects.all()}
        plan, conflicts = [], []
        for order, (number, name) in enumerate(NAMED, start=1):
            row = existing.get(number)
            if row is None:
                plan.append(("add", number, name, order))
            elif not row.name:
                plan.append(("name", number, name, order))
            elif row.name != name:
                conflicts.append(f"{number}: في النظام «{row.name}» وفي الورقة «{name}» — لم يُغيَّر")
        for action, number, name, _order in plan:
            self.stdout.write(f"{'إضافة' if action == 'add' else 'تسمية'} {number} {name or '(غير مخصص)'}")
        for line in conflicts:
            self.stdout.write(self.style.WARNING(line))
        self.stdout.write(f"المجموع: {len(plan)} تغيير، {len(conflicts)} للمراجعة.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for action, number, name, order in plan:
                if action == "add":
                    row = Extension.objects.create(extension_number=number, name=name, sort_order=order)
                    record_event(AuditLog.Action.CREATE, actor=manager, target=row, changes={"extension_number": number, "name": name})
                else:
                    row = Extension.objects.get(extension_number=number)
                    row.name, row.sort_order = name, order
                    row.save(update_fields=["name", "sort_order", "updated_at"])
                    record_event(AuditLog.Action.UPDATE, actor=manager, target=row, changes={"name": name})
        self.stdout.write(self.style.SUCCESS("تم إدخال دليل التحويلات."))
