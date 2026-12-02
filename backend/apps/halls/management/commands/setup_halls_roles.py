"""أدوار حجز القاعات الجاهزة بصلاحياتها. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor (مدير عام فعّال).

آمن للتكرار: الدور الموجود لا يُعدَّل اسمه، وتُضاف له الصلاحيات الناقصة فقط؛ لا يُسحب شيء ولا يُسند الدور لأحد.
الإسناد للأشخاص ونطاقه (الكلية كلها أو وحدة) يتم من «مركز الصلاحيات» في الواجهة.
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.halls import codes as C
from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission

# صلاحيات المعاملة (workflow.start …) نطاقها «ذاتي» دائماً، فلا تجتمع في دور واحد مع حجز القاعة (نطاقه وحدة القاعة):
# الحاجز يحتاج معه دور «مقدّم الطلبات» بنطاق ذاتي.
BOOKER = (C.BOOK_HALL, C.VIEW_BOOKING)
MANAGER = (C.MANAGE_HALL, C.VIEW_BOOKING, C.VIEW_REPORTS)

ROLES = (
    ("hall-booker", "Hall booker", "حاجز القاعات",
     "يحجز القاعات التي يغطيها نطاقه (يُسند بنطاق وحدة أو وحدة وما تحتها، لا «ذاتي») ويرى جدولها. يحتاج معه دور «مقدّم الطلبات» بنطاق ذاتي ليقدّم الطلب. الموافقة حسب مسار القاعة.", BOOKER),
    ("hall-manager", "Halls manager", "مدير القاعات",
     "يضيف القاعات ويعدّلها ويختار مسار الموافقة لكل قاعة، ويرى جدول حجوزاتها وتقاريرها.", MANAGER),
)


class Command(BaseCommand):
    help = "ينشئ أدوار حجز القاعات الجاهزة ويربطها بصلاحياتها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        permissions = {row.code: row for row in Permission.objects.filter(code__startswith="halls.")}
        missing = sorted({code for *_rest, wanted in ROLES for code in wanted} - set(permissions))
        if missing:
            raise CommandError("صلاحيات غير موجودة في القاعدة (شغّل add_permission_codes أولاً): " + "، ".join(missing))
        plan = []
        for code, name_en, name_ar, description, wanted in ROLES:
            role = Role.objects.filter(code=code).first()
            have = set(RolePermission.objects.filter(role=role).values_list("permission__code", flat=True)) if role else set()
            add = [item for item in dict.fromkeys(wanted) if item not in have]
            plan.append((code, name_en, name_ar, description, role, add))
            state = "موجود" if role else "جديد"
            self.stdout.write(f"{name_ar} ({code}) — {state}؛ صلاحيات تُضاف: {len(add)}"
                              + (f": {', '.join(add)}" if add else ""))
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك> للتنفيذ."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for code, name_en, name_ar, description, role, add in plan:
                if role is None:
                    role = services.create_role(actor=manager, code=code, name_en=name_en, name_ar=name_ar, description=description)
                for item in add:
                    services.grant_role_permission(actor=manager, role=role, permission=permissions[item])
                # نموذج جاهز تحت قسمه في قائمة «اختر الدور» بمركز الصلاحيات.
                services.set_role_template(actor=manager, role=role, is_template=True, section="halls")
        self.stdout.write(self.style.SUCCESS("تمت تهيئة أدوار حجز القاعات. أسندها للأشخاص من «مركز الصلاحيات»."))
