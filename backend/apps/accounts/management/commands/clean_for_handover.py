"""تنظيف النظام قبل التسليم: حذف بيانات التجربة نهائياً، وإبقاء الإعدادات والمراجع وحساب المدير.

الافتراضي «عرض فقط»: يطبع ما سيُحذف ولا يكتب شيئاً. التنفيذ يحتاج --confirm و--keep <اسم المدير العام>.
كل شيء في معاملة واحدة: إن تعذّر جزء لا يُحذف شيء. خذ نسخة احتياطية قبل التنفيذ.

يُحذف:
  - كل الحسابات عدا الحساب المُبقى (مع ملفاتها وأدوارها المسندة ورموز دخولها وقبولها للسياسات).
  - البيانات الفعلية: كتب الأرشيف وأحداثها وإحالاتها ومرفقاتها (ويُصفَّر عدّاد الترقيم)، والمهام، والنشاطات،
    وكتب الشكر، والتبليغات، ومستندات وحدة document القديمة، ومعاملات المسارات.
  - الأدوار التجريبية المسمّاة في TEST_ROLES.
  - سجل التدقيق كله (TRUNCATE)، ثم تُسجَّل حركة واحدة بالتنظيف.
يبقى: الهيكل التنظيمي والمناصب، والجغرافيا والمؤسسات، والصلاحيات والأدوار، والمسارات المنشورة، وكل الأنواع والقوالب
والإعدادات، وسياسات الاستخدام، وبيانات الحساب المُبقى نفسه.
"""

import collections

from django.apps import apps
from django.contrib.admin.utils import NestedObjects
from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import connection, transaction
from django.db.models import FileField

TEST_ROLES = ("ASBAT-PRESIDENCY-TEST", "trial-unit-mover", "unit-head-view")
# بيانات فعلية تُحذف كلها (النموذج الجذر؛ ما يتبعه يُحذف معه)
RECORDS = ("notifications.Notification", "archive.ArchiveLetter", "archive.NumberingSequence", "assignments.Assignment",
           "assignments.AssignmentRecurrence", "activities.Activity", "commendations.Commendation", "document.Document",
           "workflow.WorkflowInstance", "accounts.EmailLoginCode", "accounts.PhoneLoginCode")


# ما يجوز حذفه تبعاً إن منع حذف حساب أو سجل تجربة. غيره (هيكل، مؤسسات، أنواع، قوالب، إعدادات…) يوقف الأمر.
DISPOSABLE_APPS = {"notifications", "token_blacklist"}
DISPOSABLE = {
    "accounts.User", "profile.Profile", "accounts.UserTypeAssignment", "accounts.PolicyAcceptance", "accounts.PhoneNumber",
    "accounts.EmailLoginCode", "accounts.PhoneLoginCode", "accounts.User_groups", "accounts.User_user_permissions",
    "profile.ProfileAddress", "profile.EmergencyContact", "contact_types.ContactMethod",
    "hr.PersonalRecord", "hr.Qualification", "hr.PersonalDocument", "hr.PersonalDocumentVersion", "hr.RecordChangeRequest",
    "hr.TeachingExperience", "hr.Publication", "hr.TrainingCourse", "hr.Supervision",
    "archive.ArchiveLetter", "archive.ArchiveEvent", "archive.ArchiveReferral", "archive.ArchiveFile", "archive.LetterAccess",
    "archive.LetterLink", "archive.Disposal", "archive.Tracking", "archive.NumberingSequence",
    "assignments.Assignment", "assignments.AssignmentMember", "assignments.AssignmentEvent", "assignments.AssignmentAttachment",
    "assignments.AssignmentApproval", "assignments.AssignmentLink", "assignments.AssignmentRecurrence",
    "activities.Activity", "activities.ActivityParticipant", "activities.ActivityAttachment",
    "commendations.Commendation", "commendations.CommendationRecipient",
    "document.Document", "authorization.RoleAssignment", "authorization.RolePermission", "authorization.PositionRole",
    "authorization.Role", "organisation.UnitMembership",
}


def _disposable(item):
    label = item._meta.label
    return label in DISPOSABLE or item._meta.app_label in DISPOSABLE_APPS or label.startswith("workflow.Workflow") and label not in (
        "workflow.WorkflowDefinition", "workflow.WorkflowStep", "workflow.WorkflowTransition")


def _model(label):
    try:
        return apps.get_model(label)
    except LookupError:
        return None


def _collect(objects):
    """يتتبّع كل ما سيُحذف، ومنه المحميّ التابع لبيانات التجربة (يُحذف قبله)، كما سيحدث فعلاً عند التنفيذ.
    يعيد (عدّاد الأنواع، وما يمنع الحذف من غير بيانات التجربة، وأسماء الملفات على القرص)."""
    queue, seen = list(objects), set()
    counts, blocked, files = collections.Counter(), [], []
    while queue:
        batch = [item for item in queue if (item._meta.label, item.pk) not in seen]
        queue = []
        if not batch:
            break
        groups = collections.defaultdict(list)
        for item in batch:
            groups[type(item)].append(item)
        collectors = []
        for rows in groups.values():
            collector = NestedObjects(using="default")
            collector.collect(rows)
            collectors.append(collector)
        for model, rows in [pair for collector in collectors for pair in collector.data.items()]:
            fields = [field for field in model._meta.concrete_fields if isinstance(field, FileField)]
            for row in rows:
                key = (model._meta.label, row.pk)
                if key in seen:
                    continue
                seen.add(key)
                counts[model._meta.label] += 1
                if not _disposable(row):
                    blocked.append(row)
                for field in fields:
                    value = getattr(row, field.attname, None)
                    if value:
                        files.append((field.storage, str(value)))
        for item in [obj for collector in collectors for obj in collector.protected]:
            if (item._meta.label, item.pk) in seen:
                continue
            if _disposable(item):
                queue.append(item)
            else:
                blocked.append(item)
    return counts, blocked, files


class Command(BaseCommand):
    help = "ينظّف النظام من بيانات التجربة قبل التسليم ويُبقي حساب المدير والإعدادات. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--keep", required=True, help="اسم المدير العام الذي يبقى (الحساب الوحيد)")
        parser.add_argument("--confirm", action="store_true", help="نفّذ الحذف فعلاً (بدونه: عرض فقط)")

    def handle(self, *args, keep, confirm, **options):
        User = get_user_model()
        keeper = User.objects.filter(username=keep, is_active=True, is_superuser=True).first()
        if keeper is None:
            raise CommandError("--keep يجب أن يكون مديراً عاماً فعّالاً.")
        AuditLog = apps.get_model("audit.AuditLog")
        Role = apps.get_model("authorization.Role")

        plan = []  # (عنوان، كائنات)
        for label in RECORDS:
            model = _model(label)
            if model is not None:
                manager = getattr(model, "all_objects", model._base_manager)
                plan.append((label, list(manager.all())))
        plan.append(("authorization.Role (تجريبية)", list(Role.objects.filter(code__in=TEST_ROLES))))
        plan.append(("accounts.User", list(User.objects.exclude(pk=keeper.pk))))

        total, blocked, files = collections.Counter(), [], []
        for _title, objects in plan:
            if not objects:
                continue
            counts, stops, found = _collect(objects)
            total.update(counts)
            files += found
            blocked += stops
        self.stdout.write(f"الحساب الباقي: {keeper.get_username()}")
        self.stdout.write(f"الحسابات التي ستُحذف: {', '.join(user.get_username() for user in plan[-1][1]) or '—'}")
        for label, count in sorted(total.items()):
            self.stdout.write(f"  سيُحذف {label}: {count}")
        self.stdout.write(f"  سجل التدقيق يُفرَّغ: {AuditLog.objects.count()} حركة")
        self.stdout.write(f"  ملفات على القرص تُحذف: {len(files)}")
        if blocked:
            names = sorted({item if isinstance(item, str) else f"{item._meta.label} #{item.pk}" for item in blocked})
            self.stdout.write(self.style.ERROR("يمنع التنظيف (إعدادات أو بيانات حقيقية مرتبطة بحسابات/سجلات التجربة):"))
            for name in names[:40]:
                self.stdout.write(f"  - {name}")
            raise CommandError("لم يُحذف شيء. عالج ما سبق (انقل ملكيته أو أخبرني) ثم أعد الأمر.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُحذف شيء. خذ نسخة احتياطية ثم أعد الأمر مع --confirm."))
            return

        with transaction.atomic():
            with connection.cursor() as cursor:
                cursor.execute("SET CONSTRAINTS ALL IMMEDIATE")
                cursor.execute("TRUNCATE TABLE audit_auditlog")
            from apps.accounts.models.user import allow_test_account_purge

            doomed = [user.pk for user in plan[-1][1]]
            # حماية الحسابات تسمح بحذف المعطّل فقط: تُعطَّل أولاً داخل المعاملة نفسها.
            User.objects.filter(pk__in=doomed).update(is_active=False)
            with allow_test_account_purge(doomed):
                for _title, objects in plan:
                    for item in objects:
                        fresh = type(item)._base_manager.filter(pk=item.pk).first()
                        if fresh is not None:
                            _delete(fresh)
            from apps.audit.services import record_event

            record_event(AuditLog.Action.DELETE, actor=keeper, target=keeper,
                         changes={"event": "system_cleaned_for_handover", "deleted": dict(total)})
            transaction.on_commit(lambda: _remove_files(files))
        self.stdout.write(self.style.SUCCESS("تم التنظيف. النظام جاهز للتسليم."))


def _delete(item):
    """يحذف الكائن وما يتبعه؛ المحميّ يُحذف أولاً إن كان ضمن بيانات التجربة، وإلا يفشل الأمر كله."""
    from django.db.models import ProtectedError, RestrictedError

    for _attempt in range(20):
        try:
            item.delete()
            return
        except (ProtectedError, RestrictedError) as error:
            blockers = list(getattr(error, "protected_objects", None) or getattr(error, "restricted_objects", None) or [])
            if not blockers:
                raise
            for blocker in blockers:
                if not _disposable(blocker):
                    raise CommandError(f"يمنع الحذف سجل غير تجريبي: {blocker._meta.label} #{blocker.pk}") from error
                _delete(blocker)
    raise CommandError(f"تعذّر حذف {item!r}.")


def _remove_files(files):
    for storage, name in files:
        try:
            storage.delete(name)
        except Exception:  # noqa: BLE001 — ملف مفقود أصلاً لا يوقف التنظيف
            pass
