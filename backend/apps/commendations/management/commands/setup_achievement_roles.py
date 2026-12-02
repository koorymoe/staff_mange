"""أدوار كتب الشكر والتقدير والنشاطات الجاهزة بصلاحياتها. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor.

آمن للتكرار: الدور الموجود تُضاف له الصلاحيات الناقصة فقط؛ لا يُسحب شيء ولا يُسند الدور لأحد.
اعتماد كتاب الشكر لا يحتاج صلاحية هنا: يتم في مسار «تدقيق واعتماد كتب الشكر» بحسب المناصب.
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.activities import codes as A
from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission
from apps.commendations import codes as C

ROLES = (
    ("commendations-clerk", "Commendations clerk", "مسجّل كتب الشكر والتقدير",
     "يسجّل كتب الشكر ويرفق وثائقها ويرسلها للتدقيق، ويرى كتب نطاقه.", (C.VIEW, C.REGISTER, C.VIEW_ATTACHMENT, C.ACKNOWLEDGE)),
    ("commendations-head", "Commendations officer", "مسؤول كتب الشكر والتقدير",
     "كل عمل المسجّل، ومعه إلغاء الكتب وتقاريرها.", (C.VIEW, C.REGISTER, C.VIEW_ATTACHMENT, C.ACKNOWLEDGE, C.CANCEL, C.VIEW_REPORTS)),
    ("activities-clerk", "Activities clerk", "مسجّل النشاطات",
     "يسجّل النشاطات الوظيفية ومشاركيها ومرفقاتها، ويرى نشاطات نطاقه.", (A.VIEW, A.REGISTER)),
    ("activities-head", "Activities officer", "مسؤول النشاطات",
     "كل عمل المسجّل، ومعه الإلغاء والتقارير وإدارة أنواع النشاط.", (A.VIEW, A.REGISTER, A.CANCEL, A.VIEW_REPORTS, A.MANAGE_TYPES)),
    ("achievements-viewer", "Achievements viewer", "مطّلع على الشكر والنشاطات",
     "قراءة كتب الشكر والنشاطات وتقاريرهما بلا تسجيل ولا تعديل (مثل المدير أو رئيس القسم).",
     (C.VIEW, C.VIEW_ATTACHMENT, C.VIEW_REPORTS, A.VIEW, A.VIEW_REPORTS)),
)

class Command(BaseCommand):
    help = "ينشئ أدوار كتب الشكر والنشاطات ويربطها بصلاحياتها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        permissions = {row.code: row for row in Permission.objects.filter(code__regex=r"^(commendations|activities)\.")}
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
                services.set_role_template(actor=manager, role=role, is_template=True, section="activities" if code.startswith("activities-") else "commendations")
        self.stdout.write(self.style.SUCCESS("تمت تهيئة أدوار الشكر والنشاطات. أسندها للأشخاص من «مركز الصلاحيات»."))
