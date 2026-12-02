"""نماذج المخزن والمشتريات الجاهزة بصلاحياتها. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor (مدير عام فعّال).

كل دور يُعلَّم «نموذجًا جاهزًا» بقسمه، فيظهر في قائمة النماذج عند إضافة موظف، ويتعدل بعدها من الواجهة.
آمن للتكرار: الدور الموجود لا يُعدَّل اسمه، وتُضاف له الصلاحيات الناقصة فقط؛ لا يُسحب شيء ولا يُسند الدور لأحد.

الفصل بين الواجبات: من يُنشئ المستند (موظف المخزن) لا يعتمده، والمعتمد (مسؤول المخازن) لا يُنشئ.
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission
from apps.inventory import codes as I
from apps.procurement import codes as P

CLERK = (I.VIEW_STOCK, I.CREATE_DOCUMENT, I.COUNT_STOCK)
# Receiving needs seeing the order first: an order the user may not view is "not found" before receive is checked.
KEEPER = (*CLERK, P.VIEW_ORDER, P.RECEIVE_ORDER)
HEAD = (I.VIEW_STOCK, I.APPROVE_DOCUMENT, I.CANCEL_DOCUMENT, I.MANAGE_CATALOGUE, I.CLOSE_PERIOD, I.REOPEN_PERIOD)
PURCHASING = (P.VIEW_ORDER, P.REVIEW_REQUEST, P.APPROVE_ORDER, P.CANCEL_ORDER)
REQUESTER = (P.REQUEST_PURCHASE,)
VIEWER = (I.VIEW_STOCK, P.VIEW_ORDER)

# (الرمز، الاسم بالإنگليزي، الاسم بالعربي، الوصف، القسم، الصلاحيات)
ROLES = (
    ("inventory-clerk", "Warehouse clerk", "موظف مخزن",
     "يعرض الأرصدة، ويُنشئ مسودات المستندات، ويجري الجرد. لا يعتمد. يُسند بنطاق وحدة المخزن.", "inventory", CLERK),
    ("inventory-keeper", "Storekeeper", "أمين المخزن",
     "عمل موظف المخزن، ومعه استلام مواد أوامر الشراء. يُسند بنطاق وحدة المخزن.", "inventory", KEEPER),
    ("inventory-head", "Stores manager", "مسؤول المخازن",
     "يعتمد المستندات ويلغيها، ويدير الفئات والمواد، ويغلق الفترات ويفتحها. لا يُنشئ المستندات. يُسند بنطاق الوحدة وما تحتها.",
     "inventory", HEAD),
    ("procurement-officer", "Purchasing officer", "موظف مشتريات",
     "يعرض أوامر الشراء، ويراجع الطلبات ويحولها لأوامر، ويعتمد الأوامر ويلغيها. يُسند بنطاق الوحدة وما تحتها.",
     "procurement", PURCHASING),
    ("procurement-requester", "Materials requester", "طالب مواد",
     "يقدّم طلب شراء. يُسند بنطاق يغطي وحدة المخزن الذي يطلب منه (الوحدة أو الكلية)، لا بنطاق الموظف نفسه.", "procurement", REQUESTER),
    ("inventory-viewer", "Stores overview", "اطلاع المخزن",
     "يعرض الأرصدة وأوامر الشراء فقط (للعميد ومن بمستواه). يُسند بنطاق الكلية.", "inventory", VIEWER),
)


class Command(BaseCommand):
    help = "ينشئ نماذج المخزن والمشتريات الجاهزة ويربطها بصلاحياتها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        wanted_codes = {code for *_rest, wanted in ROLES for code in wanted}
        permissions = {row.code: row for row in Permission.objects.filter(code__in=wanted_codes, is_active=True)}
        missing = sorted(wanted_codes - set(permissions))
        if missing:
            raise CommandError("صلاحيات غير موجودة في القاعدة (شغّل add_permission_codes أولاً): " + "، ".join(missing))
        plan = []
        for code, name_en, name_ar, description, section, wanted in ROLES:
            role = Role.objects.filter(code=code).first()
            have = set(RolePermission.objects.filter(role=role).values_list("permission__code", flat=True)) if role else set()
            add = [item for item in dict.fromkeys(wanted) if item not in have]
            plan.append((code, name_en, name_ar, description, section, role, add))
            state = "موجود" if role else "جديد"
            self.stdout.write(f"{name_ar} ({code}) — {state}؛ صلاحيات تُضاف: {len(add)}" + (f": {', '.join(add)}" if add else ""))
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك> للتنفيذ."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for code, name_en, name_ar, description, section, role, add in plan:
                if role is None:
                    role = services.create_role(actor=manager, code=code, name_en=name_en, name_ar=name_ar, description=description)
                for item in add:
                    services.grant_role_permission(actor=manager, role=role, permission=permissions[item])
                services.set_role_template(actor=manager, role=role, is_template=True, section=section)
        self.stdout.write(self.style.SUCCESS("تمت تهيئة نماذج المخزن والمشتريات. أسندها للأشخاص من «مركز الصلاحيات»."))
