"""أدوار الأرشيف الجاهزة بصلاحياتها. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor (مدير عام فعّال).

آمن للتكرار: الدور الموجود لا يُعدَّل اسمه، وتُضاف له الصلاحيات الناقصة فقط؛ لا يُسحب شيء ولا يُسند الدور لأحد.
الإسناد للأشخاص ونطاقه (الكلية كلها أو وحدة) يتم من «مركز الصلاحيات» في الواجهة.
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.archive import codes as C
from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission

READER = (C.VIEW_LETTER, C.DOWNLOAD_FILE, C.PRINT_LETTER)
CLERK = (*READER, C.REGISTER_INCOMING, C.REGISTER_OUTGOING, C.CHANGE_LETTER, C.ADD_FILE, C.REPLACE_FILE, C.LINK_LETTERS,
         C.REFER_LETTER, C.USE_STATION)
HEAD = (*CLERK, C.ENTER_MANUAL_NUMBER, C.APPROVE_OUTGOING, C.ARCHIVE_LETTER, C.RESTORE_LETTER, C.RESTRICT_LETTER,
        C.ESCALATE_REFERRAL, C.VIEW_REPORTS, C.VIEW_CONFIDENTIAL)

ROLES = (
    ("archive-reader", "Archive reader", "مطّلع على الأرشيف",
     "يقرأ الكتب المسموحة له وينزّل مرفقاتها ويطبعها. لا يسجّل ولا يعدّل.", READER),
    ("archive-clerk", "Incoming/outgoing clerk", "موظف الصادرة والواردة",
     "يسجّل الوارد والصادر، ويرفق ويمسح ضوئياً، ويعدّل البيانات، ويربط الكتب، ويحيلها ويتابعها.", CLERK),
    ("archive-head", "Archive head", "مسؤول الأرشيف",
     "كل عمل الموظف، ومعه: الرقم اليدوي، واعتماد الصادر، والأرشفة والاسترجاع، وتقييد الاطلاع، والتصعيد، والمؤشرات، والكتب السرية.", HEAD),
    ("archive-secret", "Top-secret reader (add-on)", "مطّلع على السري جداً (إضافي)",
     "يُضاف فوق دور آخر لمن يحق له الاطلاع على السري والسري جداً.", (C.VIEW_CONFIDENTIAL, C.VIEW_SECRET)),
    ("archive-records", "Records officer", "مسؤول الحفظ والإتلاف",
     "الأرشفة والاسترجاع، والتجميد القانوني، والإتلاف النظامي بعد انتهاء مدة الحفظ.",
     (C.VIEW_LETTER, C.ARCHIVE_LETTER, C.RESTORE_LETTER, C.HOLD_LETTER, C.DISPOSE_LETTER)),
    ("archive-admin", "Archive settings admin", "مدير إعدادات الأرشيف",
     "يدير إعدادات الأرشيف (الأنواع والتصنيفات والترقيم والقوالب وتصميم الورقة) والجهات الخارجية ومحطات المسح والمؤشرات.",
     (C.MANAGE_SETTINGS, C.MANAGE_PARTIES, C.MANAGE_STATIONS, C.VIEW_REPORTS)),
)


class Command(BaseCommand):
    help = "ينشئ أدوار الأرشيف الجاهزة ويربطها بصلاحياتها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        permissions = {row.code: row for row in Permission.objects.filter(code__startswith="archive.")}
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
                services.set_role_template(actor=manager, role=role, is_template=True, section="archive")
        self.stdout.write(self.style.SUCCESS("تمت تهيئة أدوار الأرشيف. أسندها للأشخاص من «مركز الصلاحيات»."))
