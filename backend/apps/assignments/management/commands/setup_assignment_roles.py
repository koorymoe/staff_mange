"""أدوار المهام (التكليفات) الجاهزة بصلاحياتها. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor.

آمن للتكرار: الدور الموجود تُضاف له الصلاحيات الناقصة فقط؛ لا يُسحب شيء ولا يُسند الدور لأحد.
استلام المهام وتنفيذها والمهام الشخصية لا تحتاج صلاحية: كل شخص يرى ما يخصه.
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.assignments import codes as T
from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission

ROLES = (
    ("assignments-assigner", "Task assigner", "مكلِّف بالمهام",
     "يكلّف موظفي نطاقه بمهام ويتابعها، ويرى «مهام وحدتي» بنطاقه. مناسب لرؤساء الشعب والوحدات.", (T.VIEW, T.CREATE)),
    ("assignments-head", "Tasks officer", "مسؤول المهام",
     "كل عمل المكلِّف، ومعه إلغاء التكليفات وتقارير المهام. مناسب للمعاونين ومدير المكتب.", (T.VIEW, T.CREATE, T.CANCEL, T.VIEW_REPORTS)),
    ("assignments-admin", "Tasks settings admin", "مدير إعدادات المهام",
     "يدير أنواع المهام وقوالبها والتقارير.", (T.MANAGE_TYPES, T.VIEW_REPORTS, T.VIEW)),
)

class Command(BaseCommand):
    help = "ينشئ أدوار المهام ويربطها بصلاحياتها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        permissions = {row.code: row for row in Permission.objects.filter(code__startswith="assignments.")}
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
                services.set_role_template(actor=manager, role=role, is_template=True, section="assignments")
        self.stdout.write(self.style.SUCCESS("تمت تهيئة أدوار المهام. أسندها للأشخاص من «مركز الصلاحيات»."))
