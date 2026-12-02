"""فحص جاهزية تشغيل الإجازات — للقراءة فقط.

يعمل داخل معاملة يُفرض التراجع عنها في النهاية (set_rollback)، فلا يكتب شيئاً ولو حاول كود مستدعى ذلك.
لا ينشئ رموزاً ولا أدواراً ولا منحاً. المخرج تقرير نصي، وكود خروج 1 إن وُجد مانع تشغيل.
"""

import datetime

from django.core.management.base import BaseCommand
from django.db import connection, transaction
from django.utils import timezone

CODES_NEEDED = ("workflow.start", "workflow.act", "workflow.view", "workflow.reassign_task", "workflow.cancel_instance")


class Command(BaseCommand):
    help = "Read-only readiness report for the leave system (no writes; exits 1 when something blocks operation)."

    def handle(self, *args, **options):
        self.blockers, self.warnings = [], []
        with transaction.atomic():
            try:
                self._report()
            finally:
                transaction.set_rollback(True)
        self.stdout.write("")
        self.stdout.write(f"موانع التشغيل: {len(self.blockers)} | تنبيهات: {len(self.warnings)}")
        if self.blockers:
            raise SystemExit(1)

    def block(self, text):
        self.blockers.append(text)
        self.stdout.write(f"  ✗ {text}")

    def warn(self, text):
        self.warnings.append(text)
        self.stdout.write(f"  ! {text}")

    def ok(self, text):
        self.stdout.write(f"  ✓ {text}")

    def _report(self):
        from apps.authorization.models import Permission

        from apps.leaves import codes

        self.stdout.write("1) جداول الإجازات")
        tables = set(connection.introspection.table_names())
        if not {"leaves_leavetype", "leaves_yearclose"} <= tables:
            self.block("جداول الإجازات غير منشأة: راجع التهجيرات leaves 0001/0002 ثم طبّقها (بموافقة).")
            return
        self.ok("الجداول موجودة")

        self.stdout.write("2) رموز الصلاحيات في الفهرس")
        present = dict(Permission.objects.filter(code__in=CODES_NEEDED + codes.LEAVE_CODES).values_list("code", "is_active"))
        for code in CODES_NEEDED + codes.LEAVE_CODES:
            if code not in present:
                self.block(f"{code}: غير موجود في الفهرس (add_permission_codes).")
            elif not present[code]:
                self.block(f"{code}: معطّل في الفهرس.")
        self._grants()
        self._calendar_and_types()
        self._people()

    def _holders(self, code):
        from apps.leaves.reach import candidates

        return [user for user in candidates(code) if not user.is_superuser]

    def _grants(self):
        from apps.leaves import codes

        self.stdout.write("3) المنح الفعلية (بالأدوار المباشرة أو أدوار المناصب؛ superuser لا يُحسب)")
        for code in CODES_NEEDED + codes.LEAVE_CODES:
            holders = self._holders(code)
            line = f"{code}: {len(holders)} حامل"
            if not holders and code in ("workflow.start", "workflow.act"):
                self.block(line + " — المسار الاعتيادي لا يعمل.")
            elif not holders:
                self.warn(line)
            else:
                self.ok(line)
        both = {user.pk for user in self._holders(codes.MANAGE_RULES)} & {user.pk for user in self._holders(codes.APPROVE_RULES)}
        if both:
            self.warn(f"{len(both)} مستخدم يجمع صياغة القواعد واعتمادها (فصل المهام يمنعه من اعتماد ما صاغه، لكن راجع الإسناد).")
        sensitive = self._holders(codes.VIEW_SENSITIVE)
        self.stdout.write(f"  · حمَلة الاطلاع الحساس: {len(sensitive)} (يُفضَّل أضيق مجموعة)")

    def _calendar_and_types(self):
        from apps.leaves import services
        from apps.leaves.models import Holiday, LeaveRule, LeaveType, RuleKey, WorkWeek

        self.stdout.write("4) التقويم والأنواع والقواعد")
        today = timezone.localdate()
        if not WorkWeek.objects.filter(effective_from__lte=today).exists():
            self.warn("لا أسبوع عمل معتمد: الأنواع التي تستبعد العطلة الأسبوعية لا تُحتسب.")
        if not Holiday.objects.filter(is_active=True, date__year=today.year).exists():
            self.warn(f"لا عطل رسمية مسجلة لسنة {today.year}.")
        kinds = list(LeaveType.objects.filter(is_active=True))
        if not kinds:
            self.block("لا أنواع إجازات مفعّلة.")
        for kind in kinds:
            if services.definition_for(kind) is None:
                self.block(f"النوع «{kind.code}»: لا مسار موافقة منشور ({kind.workflow_code or 'بلا رمز'}).")
            if not kind.user_types.exists():
                self.warn(f"النوع «{kind.code}»: لا فئات مشمولة.")
            if kind.has_balance and not LeaveRule.objects.filter(leave_type=kind, key=RuleKey.ANNUAL_ENTITLEMENT,
                                                                 status=LeaveRule.Status.APPROVED).exists():
                self.warn(f"النوع «{kind.code}»: لا قاعدة استحقاق سنوي معتمدة (يُدخل الرصيد افتتاحياً فقط).")

    def _people(self):
        from django.contrib.auth import get_user_model

        from apps.leaves.models import LeaveProfile
        from apps.organisation.models import Position, UnitMembership
        from apps.organisation.services import seat_holders

        self.stdout.write("5) الموظفون والوحدات والمناصب")
        today = timezone.localdate()
        users = get_user_model().objects.filter(is_active=True).count()
        profiles = LeaveProfile.objects.exclude(user_type=None).exclude(service_start=None).count()
        self.stdout.write(f"  · ملفات إجازة مكتملة: {profiles} من {users} حساب فعّال")
        members = UnitMembership.objects.filter(is_active=True, start_date__lte=today).exclude(end_date__lt=today).count()
        if not members:
            self.block("لا انتماءات فعّالة للوحدات: لا يستطيع أحد اختيار وحدة الطلب.")
        vacant = [position for position in Position.objects.filter(is_leadership=True, is_active=True).select_related("unit")
                  if position.unit is not None and not seat_holders(position, position.unit)]
        total = Position.objects.filter(is_leadership=True, is_active=True).count()
        if vacant:
            self.warn(f"مناصب قيادية شاغرة: {len(vacant)} من {total} — طلبات مسار رئيس الوحدة فيها تُرفض عند التقديم.")
        self.stdout.write(f"  · فُحص في {datetime.datetime.now():%Y-%m-%d %H:%M} (لم يُكتب شيء)")
