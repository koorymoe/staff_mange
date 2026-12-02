import datetime

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.leaves.models import LeaveType, UsagePolicy

# --- متابعة الرصيد الأولية: الاعتيادية (للموظف وللتدريسي) = كامل الاستحقاق السنوي المعتمد خلال كل سنة ---
# الدراسية والمرضية والاضطرارية لا تحتاج متابعة. كل شيء قابل للتعديل لاحقاً من «إعدادات الإجازات ← متابعة الرصيد».

POLICIES = (("ANNUAL", "متابعة الإجازة الاعتيادية"), ("ACAD_ANNUAL", "متابعة الإجازة الاعتيادية للتدريسي"))


class Command(BaseCommand):
    help = "يُدخل سياسات متابعة الرصيد الأولية. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true")
        parser.add_argument("--actor")
        parser.add_argument("--starts-on", default=f"{datetime.date.today().year}-01-01", help="بداية الفترات (افتراضياً 1/1 من هذه السنة)")

    def handle(self, *args, confirm, actor, starts_on, **options):
        start = datetime.date.fromisoformat(starts_on)
        plan = []
        for code, name in POLICIES:
            kind = LeaveType.objects.filter(code=code).first()
            if kind is None:
                self.stdout.write(self.style.WARNING(f"{code}: النوع غير موجود — شغّل load_leave_types أولاً."))
            elif UsagePolicy.objects.filter(leave_type=kind).exists():
                self.stdout.write(f"{code}: له متابعة مسبقاً — لم تُغيَّر.")
            else:
                plan.append((kind, name))
                self.stdout.write(f"{code}: {name} — 100% من الاستحقاق السنوي كل سنة، من {start}")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for kind, name in plan:
                row = UsagePolicy.objects.create(leave_type=kind, name=name, period_count=1, period_unit=UsagePolicy.Unit.YEAR,
                                                 min_basis=UsagePolicy.Basis.ENTITLEMENT, min_usage=100, starts_on=start,
                                                 notify_employee=True, created_by=manager)
                record_event(AuditLog.Action.CREATE, actor=manager, target=row, changes={"event": "leave_usage_policy", "source": "load_usage_policies"})
        self.stdout.write(self.style.SUCCESS(f"تمت إضافة {len(plan)} متابعة."))
