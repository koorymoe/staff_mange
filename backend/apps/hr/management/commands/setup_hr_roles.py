"""أدوار الموارد البشرية (الملف الشخصي والوثائق والتعليم) الجاهزة بصلاحياتها. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor.

آمن للتكرار: الدور الموجود تُضاف له الصلاحيات الناقصة فقط؛ لا يُسحب شيء ولا يُسند الدور لأحد.
كل الصلاحيات تعمل بنطاق الإسناد (الكلية كلها أو وحدة وما تحتها)؛ «مدير سياسة الملف» يحتاج نطاقاً عاماً.
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.authorization import services
from apps.authorization.models import Permission, Role, RolePermission
from apps.hr import codes as H

MANAGE_POLICY = "hr.manage_profile_policy"
ACADEMIC = ("hr.change_qualifications", "hr.change_teaching", "hr.change_research", "hr.change_training", "hr.change_supervision")

ROLES = (
    ("hr-viewer", "Staff records viewer", "مطّلع على ملفات الموظفين",
     "يقرأ ملفات موظفي نطاقه ووثائقهم وتعليمهم وتقاريرهم، بلا تعديل. مناسب للمدراء ورؤساء الأقسام.", (H.VIEW_RECORD,)),
    ("hr-documents", "Documents officer", "موظف الوثائق",
     "يرفع وثائق موظفي نطاقه ويوثّقها أو يرفضها ويؤرشفها (لا يوثّق ما رفعه بنفسه).", (H.VIEW_RECORD, "hr.change_documents")),
    ("hr-academic", "Academic records officer", "موظف الشهادات والتطوير الأكاديمي",
     "يسجّل الشهادات والخبرة التدريسية والبحوث والدورات والإشراف لموظفي نطاقه.", (H.VIEW_RECORD, *ACADEMIC)),
    ("hr-clerk", "HR records clerk", "موظف الموارد البشرية",
     "يعدّل كل أقسام ملفات موظفي نطاقه (البيانات والوظيفية والوثائق والتعليم)؛ تعديل ملف قائم يذهب للموافقة.",
     (H.VIEW_RECORD, H.CHANGE_RECORD)),
    ("hr-approver", "Record changes approver", "معتمد تعديلات الملفات",
     "يوافق على طلبات تعديل الملفات أو يرفضها (لا يعتمد ما طلبه بنفسه).", (H.VIEW_RECORD, H.APPROVE_RECORD)),
    ("hr-policy", "Profile policy admin", "مدير سياسة الملف الشخصي",
     "يحدد ما يراه الموظف وما يعدّله بنفسه في كل قسم. يُسند بنطاق عام.", (MANAGE_POLICY,)),
)

class Command(BaseCommand):
    help = "ينشئ أدوار الموارد البشرية ويربطها بصلاحياتها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        permissions = {row.code: row for row in Permission.objects.filter(code__startswith="hr.")}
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
                services.set_role_template(actor=manager, role=role, is_template=True, section="hr")
        self.stdout.write(self.style.SUCCESS("تمت تهيئة أدوار الموارد البشرية. أسندها للأشخاص من «مركز الصلاحيات»."))
