"""دور الدعم التقني الجاهز بصلاحياته. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor (مدير عام فعّال).

آمن للتكرار: الدور الموجود لا يُعدَّل اسمه، وتُضاف له الصلاحيات الناقصة فقط؛ لا يُسحب شيء ولا يُسند الدور لأحد.
يُسند من «مركز الصلاحيات» بنطاق «الكلية» ليرى كل البلاغات. تقديم البلاغ لا يحتاج دوراً: لكل موظف.
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.support import codes as C
from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission

ROLES = (
    ("support-team", "Support team", "فريق الدعم التقني",
     "يرى بلاغات الموظفين ويرد عليها ويغيّر حالتها، ويُشعَر بكل بلاغ جديد. يُسند بنطاق «الكلية».",
     (C.VIEW_TICKET, C.MANAGE_TICKET)),
    ("support-viewer", "Support viewer", "مطّلع على بلاغات الدعم",
     "يرى بلاغات الموظفين وردودها دون الرد عليها. يُسند بنطاق «الكلية».", (C.VIEW_TICKET,)),
)


class Command(BaseCommand):
    help = "ينشئ أدوار الدعم التقني الجاهزة ويربطها بصلاحياتها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        permissions = {row.code: row for row in Permission.objects.filter(code__startswith="support.")}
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
                services.set_role_template(actor=manager, role=role, is_template=True, section="support")
        self.stdout.write(self.style.SUCCESS("تمت تهيئة أدوار الدعم التقني. أسندها للأشخاص من «مركز الصلاحيات»."))
