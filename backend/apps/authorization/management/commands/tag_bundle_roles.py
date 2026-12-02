"""يعلّم أدوار الباقات الجاهزة (bundle-*) المنشأة من الواجهة «نموذجًا» تحت قسم صلاحياتها، مثل leaves.

للأدوار التي أُنشئت قبل أن تفعل الواجهة ذلك بنفسها. الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor.
آمن للتكرار، ولا يمنح ولا يسحب أي صلاحية.
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.authorization import services
from apps.authorization.models import Role, RolePermission


def section_of(role):
    """القسم = أول جزء من رموز صلاحيات الدور، إن اتفقت كلها عليه؛ وإلا لا قسم."""
    prefixes = {code.split(".")[0] for code in RolePermission.objects.filter(role=role).values_list("permission__code", flat=True)}
    return prefixes.pop() if len(prefixes) == 1 else ""


class Command(BaseCommand):
    help = "يعلّم أدوار الباقات (bundle-*) نماذج تحت قسم صلاحياتها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        plan = []
        for role in Role.objects.filter(code__startswith="bundle-").order_by("code"):
            section = section_of(role)
            if not section:
                self.stdout.write(f"{role.code} — صلاحياته من أكثر من قسم أو بلا صلاحيات؛ يُترك كما هو.")
                continue
            if role.is_template and role.section == section:
                continue
            plan.append((role, section))
            self.stdout.write(f"{role.name_ar or role.code} ({role.code}) ← قسم {section}")
        if not plan:
            self.stdout.write("لا شيء يحتاج تعديلاً.")
            return
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك> للتنفيذ."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for role, section in plan:
                services.set_role_template(actor=manager, role=role, is_template=True, section=section)
        self.stdout.write(self.style.SUCCESS(f"عُلّم {len(plan)} دور نموذجاً تحت قسمه."))
