"""حذف حسابات التجربة نهائياً — بالأسماء فقط، وبعد العرض.

الافتراضي «عرض فقط»: يطبع ما سيُحذف لكل حساب ولا يكتب شيئاً. الحذف الفعلي يحتاج --confirm و --actor (مدير عام فعّال).
يرفض: الحساب المفعّل، والمدير العام/الطاقم، وأي حساب يرتبط بسجل خارج قائمة «بيانات التجربة» أدناه
(كتب الأرشيف، الطلبات، التكليفات بالمناصب، الأدوار…)؛ عندها يسمّي ما يمنعه ولا يحذف شيئاً.
كل الحسابات المطلوبة تُحذف معاً في معاملة واحدة أو لا يُحذف أيها، وتُسجَّل العملية في سجل التدقيق.
"""

import collections

from django.contrib.admin.utils import NestedObjects
from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import DatabaseError, transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event

# ما يُعدّ من بيانات الحساب التجريبي نفسه ويُحذف معه. أي نموذج آخر يمنع الحذف.
DISPOSABLE = {
    "accounts.User", "profile.Profile", "accounts.UserTypeAssignment", "accounts.User_user_permissions",
    "accounts.User_groups", "accounts.PolicyAcceptance",
    # بيانات الشخص نفسه: رقم هاتفه ورموز دخوله وانتسابه للوحدات
    "accounts.PhoneNumber", "accounts.EmailLoginCode", "accounts.PhoneLoginCode", "organisation.UnitMembership",
    "profile.ProfileAddress", "profile.EmergencyContact",
    "contact_types.ContactMethod",
    "hr.PersonalRecord", "hr.Qualification", "hr.PersonalDocument", "hr.RecordChangeRequest",
    "notifications.NotificationDelivery",
    "activities.ActivityParticipant", "assignments.AssignmentMember",
    # إسناد الدور لحساب التجربة نفسه (لا الدور): يُحذف معه، والدور يبقى في الفهرس.
    "authorization.RoleAssignment",
}


def _plan(user):
    """(كل ما سيُحذف بترتيب الاكتشاف، وعدّاد الأنواع، وما يمنع الحذف)."""
    roots, index, counts, blockers = [user], 0, collections.Counter(), collections.Counter()
    while index < len(roots):
        collector = NestedObjects(using="default")
        collector.collect([roots[index]])
        index += 1
        for model, objects in collector.data.items():
            label = model._meta.label
            for _item in objects:
                counts[label] += 1
            if label not in DISPOSABLE:
                blockers[label] += len(objects)
        for item in collector.protected:
            label = type(item)._meta.label
            if label not in DISPOSABLE:
                blockers[label] += 1
            elif item not in roots:
                roots.append(item)
    return roots, counts, blockers


class Command(BaseCommand):
    help = "يحذف حسابات تجربة بعينها نهائياً مع بياناتها التجريبية. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("usernames", nargs="+", help="أسماء المستخدمين المراد حذفهم")
        parser.add_argument("--confirm", action="store_true", help="نفّذ الحذف فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم مستخدم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, usernames, confirm, actor, **options):
        User = get_user_model()
        users = list(User.objects.filter(username__in=usernames))
        missing = sorted(set(usernames) - {user.username for user in users})
        if missing:
            raise CommandError(f"لا يوجد: {', '.join(missing)}")
        refused, plans = [], {}
        for user in users:
            if user.is_active:
                refused.append(f"{user.username}: الحساب مفعّل — عطّله أولاً.")
                continue
            if user.is_superuser or user.is_staff:
                refused.append(f"{user.username}: حساب مدير/طاقم لا يُحذف بهذا الأمر.")
                continue
            try:
                roots, counts, blockers = _plan(user)
            except DatabaseError as error:
                raise CommandError(f"تعذّر فحص {user.username}: جدول ناقص في قاعدة البيانات ({str(error).splitlines()[0]}). "
                                   "طبّق الـ migrations الناقصة أولاً (showmigrations).") from error
            if blockers:
                refused.append(f"{user.username}: مرتبط بسجلات حقيقية تمنع حذفه: "
                               + ", ".join(f"{label} ×{n}" for label, n in sorted(blockers.items())))
                continue
            plans[user] = roots
            self.stdout.write(f"{user.username}: سيُحذف " + ", ".join(f"{label} ×{n}" for label, n in sorted(counts.items())))
        for line in refused:
            self.stdout.write(self.style.ERROR(f"مرفوض — {line}"))
        if refused:
            raise CommandError("لم يُحذف شيء. أزل الحسابات المرفوضة من القائمة أو عالج ما يمنعها.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُحذف شيء. أعد الأمر مع --confirm --actor <مديرك> للتنفيذ."))
            return
        manager = User.objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        from apps.accounts.models.user import allow_test_account_purge

        with transaction.atomic(), allow_test_account_purge(user.pk for user in plans):
            for user, roots in plans.items():
                # الأعمق أولاً: ما يحمي غيره يُحذف قبل ما يحميه، فلا يعترض PROTECT.
                for item in reversed(roots):
                    item.delete()
            record_event(AuditLog.Action.DELETE, actor=manager, target=manager,
                         changes={"event": "test_accounts_purged", "usernames": sorted(user.username for user in plans)})
        self.stdout.write(self.style.SUCCESS(f"حُذف {len(plans)} حساب تجريبي نهائياً."))
