from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.accounts.models import UserType
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.leaves.models import LeaveType

# --- أنواع الإجازات الأولية. افتراضياً عرض فقط؛ لا يغيّر نوعاً موجوداً بنفس الرمز ---
# «حسب السياسة» في القائمة = لا (لا خصم ولا مستند) حتى يحدّدها مسؤول الإجازات وفق التعليمات النافذة.
# لا تُنشأ أرصدة ولا قواعد ولا مسارات موافقة: النوع لا يُقدَّم حتى يُربط بمسار ويُحدَّد رصيده بقاعدة معتمدة.

E, T, S = "employee", "teaching_staff", "student"

# (الرمز، العربي، الإنكليزي، نصف يوم، يخصم من الرصيد، مستند مطلوب، الفئات)
TYPES = (
    ("ANNUAL", "إجازة اعتيادية", "Annual Leave", True, True, False, (E,)),
    ("SICK", "إجازة مرضية", "Sick Leave", False, False, True, (E,)),
    ("EMERGENCY", "إجازة اضطرارية", "Emergency Leave", True, False, False, (E,)),
    ("UNPAID", "إجازة بدون راتب", "Unpaid Leave", False, False, True, (E, T)),
    ("MATERNITY", "إجازة أمومة", "Maternity Leave", False, False, True, (E, T)),
    ("PATERNITY", "إجازة أبوة", "Paternity Leave", False, False, False, (E, T)),
    ("MARRIAGE", "إجازة زواج", "Marriage Leave", False, False, True, (E, T)),
    ("BEREAVEMENT", "إجازة وفاة", "Bereavement Leave", False, False, True, (E, T)),
    ("HAJJ", "إجازة حج", "Hajj Leave", False, False, True, (E, T)),
    ("STUDY", "إجازة دراسية", "Study Leave", False, False, True, (E,)),
    ("ACCOMPANY", "إجازة مرافقة مريض", "Patient Accompaniment Leave", False, False, True, (E, T)),
    ("SPECIAL", "إجازة خاصة", "Special Leave", False, False, False, ()),  # لم تُحدَّد فئاتها في القائمة
    ("ACAD_ANNUAL", "إجازة اعتيادية للتدريسي", "Academic Annual Leave", True, True, False, (T,)),
    ("ACAD_SICK", "إجازة مرضية للتدريسي", "Academic Sick Leave", False, False, True, (T,)),
    ("RESEARCH_LEAVE", "إجازة بحث علمي", "Scientific Research Leave", False, False, True, (T,)),
    ("SABBATICAL", "إجازة تفرغ علمي", "Scientific Sabbatical Leave", False, False, True, (T,)),
    ("ACAD_STUDY", "إجازة دراسية", "Study Leave", False, False, True, (T,)),
    ("ACAD_EMERGENCY", "إجازة اضطرارية", "Academic Emergency Leave", True, False, False, (T,)),
    ("STU_SICK", "إجازة مرضية", "Student Sick Leave", False, False, True, (S,)),
    ("STU_EMERGENCY", "إجازة اضطرارية", "Student Emergency Leave", True, False, False, (S,)),
    ("STU_BEREAVEMENT", "إجازة وفاة", "Student Bereavement Leave", False, False, True, (S,)),
    ("STU_SPECIAL", "إجازة خاصة", "Student Special Leave", False, False, False, (S,)),
    ("STU_MATERNITY", "إجازة أمومة", "Student Maternity Leave", False, False, True, (S,)),
)


class Command(BaseCommand):
    help = "يُدخل أنواع الإجازات الأولية. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        groups = {row.code: row for row in UserType.objects.filter(code__in=(E, T, S))}
        missing = {E, T, S} - set(groups)
        if missing:
            raise CommandError(f"فئات غير موجودة: {', '.join(sorted(missing))}")
        existing = set(LeaveType.objects.values_list("code", flat=True))
        add = [row for row in TYPES if row[0] not in existing]
        for code, name_ar, _, half, deducts, document, kinds in add:
            flags = [word for word, on in (("نصف يوم", half), ("يخصم", deducts), ("مستند", document)) if on]
            who = "، ".join(groups[kind].name for kind in kinds) or "بلا فئة"
            self.stdout.write(f"{code}: {name_ar} — {who}" + (f" [{'، '.join(flags)}]" if flags else ""))
        self.stdout.write(f"المجموع: {len(add)} جديد؛ {len(TYPES) - len(add)} موجود مسبقاً لم يُغيَّر.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        start = (LeaveType.objects.order_by("-sort_order").values_list("sort_order", flat=True).first() or 0) + 10
        with transaction.atomic():
            for index, (code, name_ar, name_en, half, deducts, document, kinds) in enumerate(add):
                kind = LeaveType(code=code, name_ar=name_ar, name_en=name_en, unit=LeaveType.Unit.DAY, allows_half_day=half,
                                 has_balance=deducts, deducts=deducts, requires_document=document, sort_order=start + index * 10)
                kind.full_clean(exclude=["user_types"])
                kind.save()
                kind.user_types.set([groups[name] for name in kinds])
                record_event(AuditLog.Action.CREATE, actor=manager, target=kind, changes={
                    "event": "leave_type", "source": "load_leave_types", "code": code, "user_types": [groups[name].pk for name in kinds]})
        self.stdout.write(self.style.SUCCESS(f"تمت إضافة {len(add)} نوع إجازة."))
