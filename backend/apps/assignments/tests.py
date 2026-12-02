import datetime
import shutil
import tempfile

from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, override_settings
from django.utils import timezone
from rest_framework.test import APIClient

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.organisation import memberships
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation.models import MembershipType
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit
from core.system_actor import system_actor

from . import services
from .codes import ASSIGNMENT_CODES, CANCEL, CREATE, MANAGE_TYPES, VIEW, VIEW_REPORTS
from .models import Assignment, AssignmentEvent, AssignmentType

SETUP = system_actor("assignments test setup")
D = datetime.date
PDF = b"%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n"
API = "/api/assignments/"
S = Assignment.Status


def pdf(name="report.pdf", extra=b""):
    return SimpleUploadedFile(name, PDF + extra, content_type="application/pdf")


class World:
    """كلية ← (المالية، التقنيات). المدير يكلِّف بنطاق المالية؛ alice وbob في المالية؛ carol في التقنيات."""

    def make_world(self):
        root = tempfile.mkdtemp(prefix="assignments-tests-")
        self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        media = override_settings(MEDIA_ROOT=root)
        media.enable()
        self.addCleanup(media.disable)

        self.root_user = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        version = make_structure_version(make_organisation())
        kind = make_unit_type()
        self.college = unit(version, kind, "college", "College", "الكلية")
        self.finance = unit(version, kind, "finance", "Finance", "المالية", self.college)
        self.it = unit(version, kind, "it", "IT", "التقنيات", self.college)
        staff_type = UserType.objects.get_or_create(code="employee", defaults={"name": "موظف"})[0]
        make = lambda name: create_account(username=name, user_types=[staff_type], actor=SETUP)  # noqa: E731
        self.manager, self.alice, self.bob, self.carol, self.outsider = (
            make(name) for name in ("manager", "alice", "bob", "carol", "outsider"))
        self.since = D(2020, 1, 1)
        primary = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True, allows_multiple=False)
        for person in (self.manager, self.alice, self.bob):
            memberships.add_membership(actor=SETUP, profile=person.profile, organisation_unit=self.finance,
                                       membership_type=primary, start_date=self.since)
        memberships.add_membership(actor=SETUP, profile=self.carol.profile, organisation_unit=self.it,
                                   membership_type=primary, start_date=self.since)
        self.codes = {entry.code: authorization_services.create_permission(actor=SETUP, code=entry.code, name_en=entry.name_en)
                      for entry in BUSINESS_CODES if entry.code in ASSIGNMENT_CODES}
        self.grant(self.manager, self.role("manager", [CREATE, VIEW]), "UNIT", organisation_unit=self.finance)
        self.report = AssignmentType.objects.create(code="report", name_ar="إعداد تقرير", requires_review=True)
        self.errand = AssignmentType.objects.create(code="errand", name_ar="مهمة سريعة", requires_review=False)

    def role(self, code, names):
        role = authorization_services.create_role(actor=SETUP, code=code, name_en=code)
        for name in names:
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes[name])
        return role

    def grant(self, account, role, scope_type, **anchor):
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope, valid_from=self.since)

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def assign(self, assignees=None, actor=None, watchers=(), **extra):
        values = {"assignment_type": self.report, "title": "إعداد تقرير الربع الثالث", "unit": self.finance,
                  "due_date": timezone.localdate() + datetime.timedelta(days=5), **extra}
        return services.create(actor=actor or self.manager, values=values,
                               assignees=[user.pk for user in (assignees or [self.alice])], watchers=[user.pk for user in watchers])


class CreateTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def test_assigning_staff_in_scope_with_watchers_records_an_event_and_audit(self):
        item = self.assign([self.alice, self.bob], watchers=[self.bob])
        roles = dict(item.members.values_list("user_id", "role"))
        self.assertEqual(roles, {self.alice.pk: "ASSIGNEE", self.bob.pk: "ASSIGNEE"})
        self.assertEqual(list(item.events.values_list("kind", flat=True)), ["CREATED"])
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.CREATE, target_object_id=item.pk,
                                                target_content_type__model="assignment").exists())
        self.assertEqual(item.status, S.NEW)

    def test_out_of_scope_staff_or_unit_are_refused_and_audited(self):
        before = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).count()
        with self.assertRaises(PermissionDenied):
            self.assign([self.carol])
        with self.assertRaises(PermissionDenied):
            self.assign([self.alice], unit=self.it)
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).count(), before + 2)
        self.assertFalse(Assignment.objects.exists())

    def test_anyone_can_give_themselves_a_personal_task_in_their_own_unit_only(self):
        item = self.assign([self.carol], actor=self.carol, unit=self.it)
        self.assertEqual(item.created_by.user, self.carol)
        with self.assertRaises(PermissionDenied):
            self.assign([self.carol], actor=self.carol, unit=self.finance)
        with self.assertRaises(PermissionDenied):
            self.assign([self.alice], actor=self.carol, unit=self.it)

    def test_due_date_cannot_precede_the_start_and_assignees_are_required(self):
        with self.assertRaises(ValidationError):
            self.assign(start_date=D(2026, 5, 10), due_date=D(2026, 5, 9))
        with self.assertRaises(ValidationError):
            services.create(actor=self.manager, values={"title": "x", "unit": self.finance}, assignees=[])


class LifecycleTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.item = self.assign([self.alice])

    def test_start_progress_submit_return_and_approve_in_order(self):
        with self.assertRaises(PermissionDenied):
            services.start(actor=self.bob, assignment=self.item)
        services.start(actor=self.alice, assignment=self.item)
        services.progress(actor=self.alice, assignment=self.item, percent=60, note="أُنجزت الجداول")
        services.submit(actor=self.alice, assignment=self.item, note="جاهز")
        self.item.refresh_from_db()
        self.assertEqual((self.item.status, self.item.progress), (S.IN_REVIEW, 100))
        with self.assertRaises(PermissionDenied):
            services.approve(actor=self.alice, assignment=self.item)
        with self.assertRaises(ValidationError):
            services.send_back(actor=self.manager, assignment=self.item, note=" ")
        services.send_back(actor=self.manager, assignment=self.item, note="أضف الملخص")
        self.item.refresh_from_db()
        self.assertEqual(self.item.status, S.RETURNED)
        self.assertIsNotNone(self.item.submitted_at)  # تاريخ التسليم السابق محفوظ
        services.submit(actor=self.alice, assignment=self.item, note="أُنجز المطلوب")
        services.approve(actor=self.manager, assignment=self.item, note="ممتاز")
        self.item.refresh_from_db()
        self.assertEqual(self.item.status, S.DONE)
        self.assertIsNotNone(self.item.completed_at)
        self.assertEqual(list(self.item.events.values_list("kind", flat=True)),
                         ["CREATED", "STARTED", "PROGRESS", "SUBMITTED", "RETURNED", "SUBMITTED", "APPROVED"])
        with self.assertRaises(ValidationError):
            services.update(actor=self.manager, assignment=self.item, values={"title": "x"})

    def test_a_type_without_review_is_done_on_submission(self):
        item = self.assign([self.alice], assignment_type=self.errand)
        services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
        item.refresh_from_db()
        self.assertEqual(item.status, S.DONE)

    def test_a_named_reviewer_alone_approves(self):
        item = self.assign([self.alice], reviewer=self.bob)
        services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
        with self.assertRaises(PermissionDenied):
            services.approve(actor=self.manager, assignment=item)
        services.approve(actor=self.bob, assignment=item)
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.DONE)

    def test_cancel_needs_a_reason_and_the_creator_or_permission(self):
        with self.assertRaises(PermissionDenied):
            services.cancel(actor=self.alice, assignment=self.item, reason="خطأ")
        with self.assertRaises(ValidationError):
            services.cancel(actor=self.manager, assignment=self.item, reason=" ")
        services.cancel(actor=self.manager, assignment=self.item, reason="أُلغي الاجتماع")
        self.item.refresh_from_db()
        self.assertEqual((self.item.status, self.item.cancel_reason), (S.CANCELLED, "أُلغي الاجتماع"))
        with self.assertRaises(ValidationError):
            services.start(actor=self.alice, assignment=self.item)

    def test_edits_are_logged_with_old_and_new_values(self):
        new_due = self.item.due_date + datetime.timedelta(days=3)
        services.update(actor=self.manager, assignment=self.item, values={"due_date": new_due, "priority": "HIGH"})
        event = self.item.events.get(kind=AssignmentEvent.Kind.EDITED)
        self.assertEqual(event.data["changes"]["due_date"], {"old": str(self.item.due_date), "new": str(new_due)})
        self.assertEqual(event.data["changes"]["priority"], {"old": "NORMAL", "new": "HIGH"})


class SubtaskTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.parent = self.assign([self.alice])

    def child(self, actor, **extra):
        return services.create(actor=actor, values={"title": "جزء", "unit": self.finance, **extra}, assignees=[self.alice.pk],
                               parent=self.parent)

    def test_subtasks_block_submission_and_follow_a_cancelled_parent(self):
        child = self.child(self.alice)
        self.assertEqual((child.parent_id, child.unit_id), (self.parent.pk, self.finance.pk))
        with self.assertRaises(ValidationError):
            services.submit(actor=self.alice, assignment=self.parent, note="أُنجز المطلوب")
        with self.assertRaises(ValidationError):
            services.create(actor=self.manager, values={"title": "عميق", "unit": self.finance}, assignees=[self.alice.pk], parent=child)
        services.cancel(actor=self.manager, assignment=self.parent, reason="لم يعد مطلوباً")
        self.assertEqual(Assignment.objects.get(pk=child.pk).status, S.CANCELLED)

    def test_only_the_creator_or_an_assignee_adds_subtasks(self):
        with self.assertRaises(PermissionDenied):
            self.child(self.bob)


class ApiTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.item = self.assign([self.alice], watchers=[self.bob])
        self.late = self.assign([self.alice], title="متأخرة", due_date=timezone.localdate() - datetime.timedelta(days=1))
        self.theirs = self.assign([self.carol], actor=self.root_user, unit=self.it, title="للتقنيات")

    def ids(self, account, **params):
        return sorted(row["id"] for row in self.client_for(account).get(API, params).json()["results"])

    def test_each_box_lists_the_right_assignments(self):
        self.assertEqual(self.ids(self.alice, box="mine"), sorted([self.item.pk, self.late.pk]))
        self.assertEqual(self.ids(self.manager, box="outgoing"), sorted([self.item.pk, self.late.pk]))
        self.assertEqual(self.ids(self.bob, box="watching"), [self.item.pk])
        self.assertEqual(self.ids(self.manager, box="unit"), sorted([self.item.pk, self.late.pk]))
        self.assertEqual(self.client_for(self.alice).get(API, {"box": "unit"}).status_code, 403)
        self.assertEqual(self.ids(self.alice, box="mine", overdue="true"), [self.late.pk])
        services.submit(actor=self.alice, assignment=self.item, note="أُنجز المطلوب")
        self.assertEqual(self.ids(self.manager, box="review"), [self.item.pk])

    def test_details_are_for_those_involved_or_in_scope_only(self):
        self.assertEqual(self.client_for(self.bob).get(f"{API}{self.item.pk}/").status_code, 200)
        self.assertEqual(self.client_for(self.carol).get(f"{API}{self.item.pk}/").status_code, 404)
        self.assertEqual(self.client_for(self.manager).get(f"{API}{self.theirs.pk}/").status_code, 404)
        data = self.client_for(self.alice).get(f"{API}{self.late.pk}/").json()
        self.assertTrue(data["overdue"])
        self.assertTrue(data["can"]["start"])
        self.assertFalse(data["can"]["edit"])

    def test_actions_comments_and_attachments_through_the_api(self):
        client = self.client_for(self.alice)
        self.assertEqual(client.post(f"{API}{self.item.pk}/start/").json()["status"], S.IN_PROGRESS)
        self.assertEqual(client.post(f"{API}{self.item.pk}/progress/", {"progress": 40}, format="json").json()["progress"], 40)
        self.assertEqual(self.client_for(self.bob).post(f"{API}{self.item.pk}/comment/", {"text": "متابع"}, format="json").status_code, 200)
        self.assertEqual(self.client_for(self.carol).post(f"{API}{self.item.pk}/comment/", {"text": "x"}, format="json").status_code, 404)
        self.assertEqual(client.post(f"{API}{self.item.pk}/attachments/", {"files": [pdf()]}, format="multipart").status_code, 201)
        attachment = self.item.attachments.get()
        url = f"{API}{self.item.pk}/attachments/{attachment.pk}/file/"
        self.assertEqual(self.client_for(self.bob).get(url).status_code, 200)
        self.assertEqual(self.client_for(self.carol).get(url).status_code, 404)
        self.assertEqual(client.post(f"{API}{self.item.pk}/nonsense/").status_code, 404)

    def test_the_dashboard_counts_overdue_review_and_upcoming(self):
        data = self.client_for(self.alice).get(f"{API}dashboard/").json()
        self.assertEqual((data["mine"]["open"], data["mine"]["overdue"], data["mine"]["due_soon"]), (2, 1, 1))
        self.assertFalse(data["can_unit"])
        self.assertEqual([row["id"] for row in data["upcoming"]], [self.late.pk, self.item.pk])

    def test_create_through_the_api_and_reports_need_their_permission(self):
        response = self.client_for(self.manager).post(API, {
            "title": "جرد", "unit": self.finance.pk, "assignees": [self.alice.pk, self.bob.pk], "priority": "URGENT"}, format="json")
        self.assertEqual(response.status_code, 201, response.content)
        self.assertEqual(len(response.json()["assignees"]), 2)
        self.assertEqual(self.client_for(self.manager).get(f"{API}reports/").status_code, 403)
        self.grant(self.manager, self.role("reports", [VIEW_REPORTS]), "UNIT", organisation_unit=self.finance)
        totals = self.client_for(self.manager).get(f"{API}reports/").json()["totals"]
        self.assertEqual((totals["all"], totals["overdue"]), (3, 1))

    def test_types_need_the_global_permission(self):
        self.assertEqual(self.client_for(self.manager).post(f"{API}types/", {"code": "x", "name_ar": "س"}).status_code, 403)
        self.grant(self.manager, self.role("types", [MANAGE_TYPES]), "GLOBAL")
        self.assertEqual(self.client_for(self.manager).post(f"{API}types/", {"code": "x", "name_ar": "س"}).status_code, 201)

    def test_cancel_permission_reaches_other_creators_tasks_in_scope(self):
        self.grant(self.bob, self.role("canceller", [CANCEL]), "UNIT", organisation_unit=self.finance)
        self.assertEqual(self.client_for(self.bob).post(f"{API}{self.item.pk}/cancel/", {"reason": "مكرر"}, format="json").status_code, 200)


class NotificationTests(World, TestCase):
    """إشعارات النظام: تصل لأصحابها دون صلاحية إرسال، بلا بريد، ولا تتكرر، ولا تظهر في «المرسَلة»."""

    def setUp(self):
        self.make_world()

    def inbox(self, account):
        from apps.notifications.services import inbox

        return [row.notification.title for row in inbox(account)]

    def test_each_event_reaches_the_right_people_once_and_never_the_actor(self):
        from apps.notifications.models import Notification, NotificationDelivery

        with self.captureOnCommitCallbacks(execute=True):
            item = self.assign([self.alice], watchers=[self.bob])
        self.assertEqual(self.inbox(self.alice), [f"كُلّفت بمهمة: {item.title}"])
        self.assertEqual(self.inbox(self.manager), [])
        with self.captureOnCommitCallbacks(execute=True):
            services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
        self.assertEqual(self.inbox(self.manager), [f"مهمة بانتظار مراجعتك: {item.title}"])
        with self.captureOnCommitCallbacks(execute=True):
            services.send_back(actor=self.manager, assignment=item, note="أضف الأرقام")
        self.assertIn(f"أُرجعت المهمة للتعديل: {item.title}", self.inbox(self.alice))
        with self.captureOnCommitCallbacks(execute=True):
            services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
            services.approve(actor=self.manager, assignment=item)
        self.assertIn(f"اعتُمدت المهمة منجزة: {item.title}", self.inbox(self.bob))
        self.assertFalse(NotificationDelivery.objects.exclude(email_status=NotificationDelivery.Email.NONE).exists())
        self.assertTrue(all(row.is_system and row.event_key for row in Notification.objects.all()))
        from apps.notifications.services import sent_queryset

        self.assertFalse(sent_queryset(self.root_user).exists())

    def test_nothing_is_sent_when_the_action_fails(self):
        from apps.notifications.models import Notification

        item = self.assign([self.alice])
        with self.captureOnCommitCallbacks(execute=True), self.assertRaises(PermissionDenied):
            services.approve(actor=self.alice, assignment=item)
        self.assertFalse(Notification.objects.filter(title__startswith="اعتُمدت").exists())

    def test_daily_reminders_are_sent_once_and_escalate_to_the_unit_head(self):
        from apps.notifications.models import Notification
        from apps.organisation import services as organisation_services

        from . import notify
        from .models import AssignmentSettings

        position = organisation_services.create_position(code="finance-head", name_en="Head", unit=self.finance, is_leadership=True)
        seated(actor=SETUP, profile=self.carol.profile, position=position, start_date=self.since)
        today = timezone.localdate()
        soon = self.assign([self.alice], title="غداً", due_date=today + datetime.timedelta(days=1))
        due_now = self.assign([self.alice], title="اليوم", due_date=today)
        late = self.assign([self.bob], title="متأخرة", due_date=today - datetime.timedelta(days=1))
        very = self.assign([self.bob], title="متأخرة جداً", due_date=today - datetime.timedelta(days=3))
        # التصعيد معطَّل افتراضياً: لا يصل لرئيس الوحدة شيء.
        self.assertEqual(notify.remind(today), 4)
        self.assertEqual(notify.remind(today), 0)
        self.assertIn(f"تذكير: موعد المهمة بعد 1 يوم: {soon.title}", self.inbox(self.alice))
        self.assertIn(f"اليوم موعد تسليم المهمة: {due_now.title}", self.inbox(self.alice))
        self.assertIn(f"مهمة متأخرة: {late.title}", self.inbox(self.bob))
        self.assertIn(f"مهمة متأخرة: {late.title}", self.inbox(self.manager))
        self.assertEqual(self.inbox(self.carol), [])
        # بعد تفعيله بشروطه: الأولوية العالية فأعلى، بعد 3 أيام.
        AssignmentSettings.objects.create(escalation_enabled=True, escalate_after_days=3, escalation_min_priority="HIGH")
        self.assertEqual(notify.remind(today), 0)
        Assignment.objects.filter(pk=very.pk).update(priority="URGENT")
        self.assertEqual(notify.remind(today), 1)
        escalation = Notification.objects.get(event_key=f"assignment:{very.pk}:escalated:{very.due_date:%Y-%m-%d}")
        self.assertEqual([row.recipient_id for row in escalation.deliveries.all()], [self.carol.pk])

    def test_settings_control_reminders_and_the_creator_notice(self):
        from . import notify
        from .models import AssignmentSettings

        today = timezone.localdate()
        AssignmentSettings.objects.create(reminder_days_before=3, notify_on_due_day=False, notify_creator_when_late=False)
        three = self.assign([self.alice], title="بعد ثلاثة", due_date=today + datetime.timedelta(days=3))
        self.assign([self.alice], title="اليوم", due_date=today)
        late = self.assign([self.alice], title="متأخرة", due_date=today - datetime.timedelta(days=1))
        self.assertEqual(notify.remind(today), 2)
        self.assertIn(f"تذكير: موعد المهمة بعد 3 يوم: {three.title}", self.inbox(self.alice))
        self.assertNotIn(f"مهمة متأخرة: {late.title}", self.inbox(self.manager))

    def test_settings_need_the_global_permission_and_are_audited(self):
        response = self.client_for(self.manager).post(f"{API}settings/", {"escalation_enabled": True}, format="json")
        self.assertEqual(response.status_code, 403)
        self.grant(self.manager, self.role("settings", [MANAGE_TYPES]), "GLOBAL")
        response = self.client_for(self.manager).post(f"{API}settings/", {"escalation_enabled": True, "escalate_after_days": 5}, format="json")
        self.assertEqual((response.status_code, response.json()["escalate_after_days"]), (200, 5))
        self.assertTrue(AuditLog.objects.filter(target_content_type__model="assignmentsettings").exists())


class ReceiptAndExtensionTests(World, TestCase):
    """تأكيد الاستلام، وطلب التمديد وقراره، وتبليغ المسؤول الجديد."""

    def setUp(self):
        self.make_world()
        self.item = self.assign([self.alice])

    def test_the_assignee_confirms_receipt_once_and_again_after_reassignment(self):
        with self.assertRaises(PermissionDenied):
            services.acknowledge(actor=self.bob, assignment=self.item)
        services.acknowledge(actor=self.alice, assignment=self.item)
        self.assertEqual(list(services.acknowledged_ids(self.item)), [self.alice.pk])
        with self.assertRaises(ValidationError):
            services.acknowledge(actor=self.alice, assignment=self.item)
        data = self.client_for(self.alice).get(f"{API}{self.item.pk}/").json()
        self.assertFalse(data["can"]["acknowledge"])
        with self.captureOnCommitCallbacks(execute=True):
            services.update(actor=self.manager, assignment=self.item, values={}, assignees=[self.alice.pk, self.bob.pk])
        from apps.notifications.services import inbox

        self.assertEqual([row.notification.title for row in inbox(self.bob)], [f"أُسندت إليك مهمة: {self.item.title}"])
        self.assertTrue(self.client_for(self.bob).get(f"{API}{self.item.pk}/").json()["can"]["acknowledge"])

    def test_an_extension_is_requested_with_a_reason_and_decided_by_the_assigner(self):
        new_due = self.item.due_date + datetime.timedelta(days=4)
        with self.assertRaises(ValidationError):
            services.request_extension(actor=self.alice, assignment=self.item, due_date=new_due, reason=" ")
        with self.assertRaises(ValidationError):
            services.request_extension(actor=self.alice, assignment=self.item, due_date=self.item.due_date, reason="سبب")
        with self.captureOnCommitCallbacks(execute=True):
            services.request_extension(actor=self.alice, assignment=self.item, due_date=new_due, reason="بانتظار بيانات المالية")
        with self.assertRaises(ValidationError):
            services.request_extension(actor=self.alice, assignment=self.item, due_date=new_due, reason="مرة ثانية")
        with self.assertRaises(PermissionDenied):
            services.decide_extension(actor=self.alice, assignment=self.item, approve=True)
        detail = self.client_for(self.manager).get(f"{API}{self.item.pk}/").json()
        self.assertEqual(detail["pending_extension"]["due_date"], str(new_due))
        self.assertTrue(detail["can"]["decide_extension"])
        with self.captureOnCommitCallbacks(execute=True):
            response = self.client_for(self.manager).post(f"{API}{self.item.pk}/extension-decision/", {"approve": True}, format="json")
        self.assertEqual(response.json()["due_date"], str(new_due))
        self.assertIsNone(response.json()["pending_extension"])
        from apps.notifications.services import inbox

        self.assertTrue(any(row.notification.title.startswith("طلب تمديد") for row in inbox(self.manager)))
        self.assertTrue(any(row.notification.title.startswith("قُبل تمديد") for row in inbox(self.alice)))

    def test_a_rejection_needs_a_reason_and_keeps_the_deadline(self):
        due = self.item.due_date
        services.request_extension(actor=self.alice, assignment=self.item, due_date=due + datetime.timedelta(days=2), reason="ضغط")
        with self.assertRaises(ValidationError):
            services.decide_extension(actor=self.manager, assignment=self.item, approve=False, note="")
        services.decide_extension(actor=self.manager, assignment=self.item, approve=False, note="الموعد ثابت")
        self.item.refresh_from_db()
        self.assertEqual(self.item.due_date, due)
        self.assertIsNone(services.pending_extension(self.item))


class OrganisationalAssignmentTests(World, TestCase):
    """الإسناد حسب الهيكل: إلى وحدة (رئيسها)، أو موظف، أو فريق بمسؤول رئيسي، أو مراحل متتابعة؛ والشخصية نوع مستقل."""

    def setUp(self):
        self.make_world()
        from apps.organisation import services as organisation_services

        position = organisation_services.create_position(code="finance-head", name_en="Head", unit=self.finance, is_leadership=True)
        seated(actor=SETUP, profile=self.bob.profile, position=position, start_date=self.since)

    def create(self, **kwargs):
        values = {"title": "كشف الموظفين", "unit": kwargs.pop("unit", None)}
        values = {key: value for key, value in values.items() if value is not None}
        return services.create(actor=kwargs.pop("actor", self.manager), values=values, **kwargs)

    def test_a_task_to_a_unit_goes_to_its_head_as_lead(self):
        item = self.create(target_unit=self.finance)
        self.assertEqual((item.unit_id, item.target_unit_id, item.kind), (self.finance.pk, self.finance.pk, "ASSIGNED"))
        self.assertEqual(list(item.members.values_list("user_id", "is_lead")), [(self.bob.pk, True)])
        with self.assertRaises(ValidationError):
            self.create(target_unit=self.college, unit=self.finance)  # الكلية بلا رئيس محدد

    def test_a_shared_task_has_one_lead_and_parts_with_their_own_dates(self):
        due = timezone.localdate() + datetime.timedelta(days=3)
        item = self.create(unit=self.finance, team=[
            {"user": self.alice.pk, "part": "جمع البيانات", "due_date": str(due)},
            {"user": self.bob.pk, "lead": True, "part": "الصياغة النهائية"},
        ])
        rows = {row.user_id: (row.is_lead, row.part, row.due_date) for row in item.members.all()}
        self.assertEqual(rows, {self.alice.pk: (False, "جمع البيانات", due), self.bob.pk: (True, "الصياغة النهائية", None)})
        with self.assertRaises(ValidationError):
            self.create(unit=self.finance, team=[{"user": self.alice.pk, "lead": True}, {"user": self.bob.pk, "lead": True}])
        data = self.client_for(self.manager).get(f"{API}{item.pk}/").json()
        self.assertEqual([row["person"]["id"] for row in data["team"]], [self.bob.pk, self.alice.pk])
        self.assertEqual(data["lead"]["id"], self.bob.pk)

    def test_staged_tasks_run_in_order(self):
        item = self.create(unit=self.finance, assignees=[self.alice.pk], stages=[
            {"title": "جمع البيانات", "assignee": self.alice.pk}, {"title": "التدقيق", "assignee": self.bob.pk},
            {"title": "المسودة"},
        ])
        first, second, third = item.subtasks.order_by("stage_order")
        self.assertEqual([row.stage_order for row in (first, second, third)], [1, 2, 3])
        self.assertEqual(third.members.get().user, self.alice)
        with self.assertRaises(ValidationError):
            services.start(actor=self.bob, assignment=second)
        services.submit(actor=self.alice, assignment=first, note="أُنجز المطلوب")
        services.approve(actor=self.manager, assignment=first)
        services.start(actor=self.bob, assignment=second)
        stages = self.client_for(self.manager).get(f"{API}{item.pk}/").json()["subtasks"]
        self.assertEqual([row["locked"] for row in stages], [False, False, True])

    def test_personal_tasks_need_no_approval_and_stay_private(self):
        item = self.create(actor=self.alice, unit=self.finance, assignees=[self.alice.pk])
        self.assertEqual(item.kind, "PERSONAL")
        services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.DONE)
        self.assertEqual(self.client_for(self.manager).get(f"{API}{item.pk}/").status_code, 404)
        self.assertNotIn(item.pk, [row["id"] for row in self.client_for(self.manager).get(API, {"box": "unit", "status": ""}).json()["results"]])

    def test_the_creator_executor_follower_and_approver_are_separate_roles(self):
        item = self.create(unit=self.finance, assignees=[self.alice.pk])
        services.update(actor=self.manager, assignment=item, values={"reviewer": self.bob})
        services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
        with self.assertRaises(PermissionDenied):
            services.approve(actor=self.manager, assignment=item)  # المكلِّف ليس المعتمد هنا
        services.approve(actor=self.bob, assignment=item)
        self.assertEqual(Assignment.objects.get(pk=item.pk).created_by.user, self.manager)

    def test_the_unit_head_preview(self):
        heads = self.client_for(self.manager).get(f"{API}unit-heads/", {"unit": self.finance.pk}).json()["heads"]
        self.assertEqual([row["id"] for row in heads], [self.bob.pk])


class WorkStateTests(World, TestCase):
    """حالات العمل التسع، ومؤشر الوقت المستقل، والتقدم المبلَّغ أو المحسوب من الخطوات."""

    def setUp(self):
        self.make_world()

    def test_a_draft_is_private_until_sent_then_assigned_and_acknowledged(self):
        from apps.notifications.services import inbox

        with self.captureOnCommitCallbacks(execute=True):
            item = services.create(actor=self.manager, values={"title": "مسودة", "unit": self.finance}, assignees=[self.alice.pk], draft=True)
        self.assertEqual((item.status, item.assigned_at), (S.DRAFT, None))
        self.assertEqual(self.client_for(self.alice).get(f"{API}{item.pk}/").status_code, 404)
        self.assertEqual(list(inbox(self.alice)), [])
        self.assertEqual(item.timing, "none")
        with self.captureOnCommitCallbacks(execute=True):
            services.send(actor=self.manager, assignment=item)
        item.refresh_from_db()
        self.assertEqual(item.status, S.NEW)
        self.assertIsNotNone(item.assigned_at)
        self.assertEqual(len(inbox(self.alice)), 1)
        services.acknowledge(actor=self.alice, assignment=item)
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.ACKNOWLEDGED)
        with self.assertRaises(ValidationError):
            services.send(actor=self.manager, assignment=item)

    def test_hold_needs_a_reason_and_resume_returns_to_work(self):
        item = self.assign([self.alice])
        services.start(actor=self.alice, assignment=item)
        with self.assertRaises(ValidationError):
            services.hold(actor=self.alice, assignment=item, reason=" ")
        services.hold(actor=self.alice, assignment=item, reason="بانتظار بيانات من المالية")
        item.refresh_from_db()
        self.assertEqual((item.status, item.hold_reason), (S.ON_HOLD, "بانتظار بيانات من المالية"))
        with self.assertRaises(ValidationError):
            services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
        services.resume(actor=self.alice, assignment=item)
        item.refresh_from_db()
        self.assertEqual((item.status, item.hold_reason), (S.IN_PROGRESS, ""))

    def test_a_returned_task_is_resumed_and_resubmitted(self):
        item = self.assign([self.alice])
        services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
        services.send_back(actor=self.manager, assignment=item, note="ناقص")
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.RETURNED)
        services.progress(actor=self.alice, assignment=item, percent=80)
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.IN_PROGRESS)

    def test_timing_is_separate_from_the_work_state(self):
        today = timezone.localdate()
        cases = {"on_time": today + datetime.timedelta(days=10), "due_soon": today + datetime.timedelta(days=1),
                 "overdue": today - datetime.timedelta(days=1)}
        for expected, due in cases.items():
            item = self.assign([self.alice], due_date=due, title=expected)
            services.start(actor=self.alice, assignment=item)
            self.assertEqual((Assignment.objects.get(pk=item.pk).status, Assignment.objects.get(pk=item.pk).timing),
                             (S.IN_PROGRESS, expected))
        late = self.assign([self.alice], assignment_type=self.errand, due_date=today - datetime.timedelta(days=2), title="متأخر")
        services.submit(actor=self.alice, assignment=late, note="أُنجز المطلوب")
        self.assertEqual(Assignment.objects.get(pk=late.pk).timing, "done_late")
        early = self.assign([self.alice], assignment_type=self.errand, due_date=today + datetime.timedelta(days=2), title="مبكر")
        services.submit(actor=self.alice, assignment=early, note="أُنجز المطلوب")
        self.assertEqual(Assignment.objects.get(pk=early.pk).timing, "done_on_time")

    def test_progress_is_reported_or_counted_from_the_steps(self):
        item = self.assign([self.alice])
        services.progress(actor=self.alice, assignment=item, percent=60)
        data = self.client_for(self.alice).get(f"{API}{item.pk}/").json()
        self.assertEqual((data["progress"], data["progress_source"]), (60, "reported"))
        staged = services.create(actor=self.manager, values={"title": "خطة", "unit": self.finance}, assignees=[self.alice.pk],
                                 stages=[{"title": "أ"}, {"title": "ب"}, {"title": "ج"}, {"title": "د"}])
        first = staged.subtasks.get(stage_order=1)
        services.submit(actor=self.alice, assignment=first, note="أُنجز المطلوب")
        services.approve(actor=self.manager, assignment=first)
        data = self.client_for(self.alice).get(f"{API}{staged.pk}/").json()
        self.assertEqual((data["progress"], data["progress_source"]), (25, "steps"))
        listed = {row["id"]: row["progress"] for row in self.client_for(self.alice).get(API, {"box": "mine"}).json()["results"]}
        self.assertEqual(listed[staged.pk], 25)


class TimeFieldsTests(World, TestCase):
    """الحقول الزمنية: البدء الفعلي، والمدة المتوقعة، والتسليم والإغلاق، والتمديدات بأسبابها، ووقت التوقف وسياسته."""

    def setUp(self):
        self.make_world()

    def test_actual_start_estimate_submission_and_closing_are_recorded(self):
        item = self.assign([self.alice], estimated_hours="6")
        services.start(actor=self.alice, assignment=item)
        first_start = Assignment.objects.get(pk=item.pk).started_at
        services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
        services.send_back(actor=self.manager, assignment=item, note="ناقص")
        services.start(actor=self.alice, assignment=item)
        services.submit(actor=self.alice, assignment=item, note="أُنجز المطلوب")
        services.approve(actor=self.manager, assignment=item)
        times = self.client_for(self.manager).get(f"{API}{item.pk}/").json()["times"]
        self.assertEqual(Assignment.objects.get(pk=item.pk).started_at, first_start)
        self.assertEqual(times["estimated_hours"], 6.0)
        self.assertTrue(times["started_at"] and times["submitted_at"] and times["completed_at"] and times["assigned_at"])

    def test_previous_extensions_keep_their_reasons_and_decisions(self):
        item = self.assign([self.alice])
        due = item.due_date
        services.request_extension(actor=self.alice, assignment=item, due_date=due + datetime.timedelta(days=2), reason="بانتظار البيانات")
        services.decide_extension(actor=self.manager, assignment=item, approve=False, note="الموعد ثابت")
        services.request_extension(actor=self.alice, assignment=item, due_date=due + datetime.timedelta(days=1), reason="يوم واحد")
        services.decide_extension(actor=self.manager, assignment=item, approve=True)
        rows = self.client_for(self.manager).get(f"{API}{item.pk}/").json()["extensions"]
        self.assertEqual([(row["reason"], row["status"]) for row in rows], [("بانتظار البيانات", "REJECTED"), ("يوم واحد", "APPROVED")])
        self.assertEqual(rows[0]["note"], "الموعد ثابت")

    def test_hold_time_is_excluded_from_the_delay_only_when_the_policy_says_so(self):
        today = timezone.localdate()
        item = self.assign([self.alice], due_date=today - datetime.timedelta(days=1))
        services.hold(actor=self.alice, assignment=item, reason="انقطاع النظام")
        Assignment.objects.filter(pk=item.pk).update(held_at=timezone.now() - datetime.timedelta(days=3))
        services.resume(actor=self.alice, assignment=item)
        item.refresh_from_db()
        self.assertGreaterEqual(item.paused_seconds, 3 * 86400)
        self.assertEqual((item.effective_due, item.timing), (item.due_date, "overdue"))
        self.grant(self.manager, self.role("settings", [MANAGE_TYPES]), "GLOBAL")
        services.save_settings(actor=self.manager, values={"exclude_hold_from_delay": True})
        item.refresh_from_db()
        self.assertEqual(item.effective_due, item.due_date + datetime.timedelta(days=3))
        self.assertNotEqual(item.timing, "overdue")
        overdue = [row["id"] for row in self.client_for(self.alice).get(API, {"box": "mine", "overdue": "true"}).json()["results"]]
        self.assertNotIn(item.pk, overdue)


class ReviewFlowTests(World, TestCase):
    """تسليم الإنجاز بملخص ومستند، وقرارات المراجع الثلاثة، وبقاء كل تسليم في السجل."""

    def setUp(self):
        self.make_world()

    def test_submission_needs_a_summary_and_the_required_document(self):
        kind = AssignmentType.objects.create(code="letter", name_ar="إعداد كتاب", requires_attachment=True)
        item = self.assign([self.alice], assignment_type=kind)
        with self.assertRaises(ValidationError):
            services.submit(actor=self.alice, assignment=item, note=" ")
        with self.assertRaises(ValidationError):
            services.submit(actor=self.alice, assignment=item, note="الكتاب جاهز")
        services.add_attachments(actor=self.alice, assignment=item, uploads=[pdf()])
        services.submit(actor=self.alice, assignment=item, note="الكتاب جاهز")
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.IN_REVIEW)
        # بعد الإرجاع يلزم مستند جديد.
        services.send_back(actor=self.manager, assignment=item, note="عدّل الصيغة")
        with self.assertRaises(ValidationError):
            services.submit(actor=self.alice, assignment=item, note="عدّلت")
        services.add_attachments(actor=self.alice, assignment=item, uploads=[pdf("v2.pdf", b"2")])
        services.submit(actor=self.alice, assignment=item, note="عدّلت")

    def test_the_reviewer_can_ask_for_clarification_without_returning_it(self):
        from apps.notifications.services import inbox

        item = self.assign([self.alice])
        services.submit(actor=self.alice, assignment=item, note="الجداول جاهزة")
        with self.assertRaises(PermissionDenied):
            services.clarify(actor=self.alice, assignment=item, question="؟")
        with self.captureOnCommitCallbacks(execute=True):
            services.clarify(actor=self.manager, assignment=item, question="ما مصدر أرقام الجدول الثاني؟")
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.IN_REVIEW)
        with self.assertRaises(ValidationError):
            services.clarify(actor=self.manager, assignment=item, question="سؤال آخر")
        data = self.client_for(self.alice).get(f"{API}{item.pk}/").json()
        self.assertTrue(data["can"]["answer"])
        self.assertEqual(data["pending_clarification"]["question"], "ما مصدر أرقام الجدول الثاني؟")
        self.assertIn(f"مطلوب توضيح بشأن مهمتك: {item.title}", [row.notification.title for row in inbox(self.alice)])
        with self.captureOnCommitCallbacks(execute=True):
            services.answer_clarification(actor=self.alice, assignment=item, text="من نظام الرواتب")
        self.assertIsNone(services.pending_clarification(item))
        self.assertIn(f"وصل التوضيح المطلوب: {item.title}", [row.notification.title for row in inbox(self.manager)])
        services.approve(actor=self.manager, assignment=item)

    def test_every_submission_and_its_outcome_stay_in_the_record(self):
        item = self.assign([self.alice])
        services.submit(actor=self.alice, assignment=item, note="المحاولة الأولى")
        first_at = Assignment.objects.get(pk=item.pk).submitted_at
        services.send_back(actor=self.manager, assignment=item, note="ينقص الملخص")
        services.submit(actor=self.alice, assignment=item, note="المحاولة الثانية")
        services.approve(actor=self.manager, assignment=item, note="مقبول")
        rows = self.client_for(self.manager).get(f"{API}{item.pk}/").json()["submissions"]
        self.assertEqual([(row["summary"], row["outcome"], row["decision_note"]) for row in rows],
                         [("المحاولة الأولى", "RETURNED", "ينقص الملخص"), ("المحاولة الثانية", "APPROVED", "مقبول")])
        # وقت التسليم في السجل ووقت submitted_at يُؤخذان بلحظتين منفصلتين؛ المقارنة بالثانية تفشل إن وقعت بينهما حافة ثانية.
        recorded = datetime.datetime.fromisoformat(rows[0]["at"])
        self.assertLess(abs((recorded - first_at).total_seconds()), 2)

    def test_a_type_without_review_closes_by_its_rule_and_keeps_the_record(self):
        item = self.assign([self.alice], assignment_type=self.errand)
        services.submit(actor=self.alice, assignment=item, note="تم")
        rows = self.client_for(self.manager).get(f"{API}{item.pk}/").json()["submissions"]
        self.assertEqual([row["outcome"] for row in rows], ["COMPLETED"])


class StagedPlanTests(World, TestCase):
    """مثال تقرير الملاك: مراحل بمدد وأشخاص وجهة اعتماد، ومعرفة أين التأخير ومن المسؤول عنه."""

    def setUp(self):
        self.make_world()

    def test_stage_durations_reviewer_and_where_the_delay_is(self):
        start = timezone.localdate() - datetime.timedelta(days=6)
        item = services.create(actor=self.manager, values={"title": "تقرير ملاك الجامعة", "unit": self.finance, "start_date": start,
                                                            "due_date": start + datetime.timedelta(days=10)},
                               assignees=[self.bob.pk], stages=[
                                   {"title": "جمع بيانات الموظفين", "assignee": self.alice.pk, "days": 2},
                                   {"title": "تدقيق البيانات", "assignee": self.bob.pk, "days": 2},
                                   {"title": "إعداد التقرير النهائي", "days": 3},
                                   {"title": "المراجعة والتسليم", "days": 3, "reviewer": self.manager.pk},
                               ])
        stages = list(item.subtasks.order_by("stage_order"))
        self.assertEqual([row.due_date for row in stages],
                         [start + datetime.timedelta(days=days) for days in (2, 4, 7, 10)])
        self.assertEqual(stages[3].reviewer, self.manager)
        services.submit(actor=self.alice, assignment=stages[0], note="جُمعت")
        services.approve(actor=self.manager, assignment=stages[0])
        # المرحلة الثانية موعدها مضى (start + 4 < اليوم): التأخير عندها، والمسؤول bob.
        blocking = self.client_for(self.manager).get(f"{API}{item.pk}/").json()["blocking"]
        self.assertEqual((blocking["order"], blocking["title"], blocking["lead"]["id"], blocking["overdue"]),
                         (2, "تدقيق البيانات", self.bob.pk, True))


class ManagementIndicatorTests(World, TestCase):
    """مؤشرات الإدارة: نسب الإنجاز في الموعد وبعده (بمقامها)، والمدد، والتأخير، والإرجاع، والمراحل، والفترات."""

    def setUp(self):
        self.make_world()
        self.grant(self.manager, self.role("reports", [VIEW_REPORTS]), "UNIT", organisation_unit=self.finance)
        today = timezone.localdate()
        self.today = today
        # منجزة في موعدها.
        self.good = self.assign([self.alice], assignment_type=self.errand, due_date=today + datetime.timedelta(days=3), title="في الموعد")
        services.submit(actor=self.alice, assignment=self.good, note="تم")
        # منجزة بعد موعدها بيومين، وبعد إرجاع.
        self.late = self.assign([self.bob], due_date=today - datetime.timedelta(days=2), title="بعد الموعد", estimated_hours="10")
        services.submit(actor=self.bob, assignment=self.late, note="أولى")
        services.send_back(actor=self.manager, assignment=self.late, note="ناقص")
        services.submit(actor=self.bob, assignment=self.late, note="ثانية")
        services.approve(actor=self.manager, assignment=self.late)
        # مفتوحة متأخرة 4 أيام.
        self.open_late = self.assign([self.alice], due_date=today - datetime.timedelta(days=4), title="متأخرة مفتوحة", priority="URGENT")
        # مهمة شخصية: خارج المؤشرات كلها.
        self.assign([self.manager], actor=self.manager, title="شخصية")

    def indicators(self, **params):
        response = self.client_for(self.manager).get(f"{API}reports/", params)
        self.assertEqual(response.status_code, 200, response.content)
        return response.json()

    def test_rates_durations_delays_and_returns(self):
        totals = self.indicators()["totals"]
        self.assertEqual((totals["all"], totals["done"], totals["with_deadline"]), (3, 2, 2))
        self.assertEqual((totals["done_on_time"], totals["done_late"], totals["on_time_rate"], totals["late_rate"]), (1, 1, 50, 50))
        self.assertEqual((totals["overdue"], totals["avg_open_delay_days"], totals["avg_done_delay_days"]), (1, 4.0, 2.0))
        self.assertEqual((totals["returned"], totals["return_events"]), (1, 1))
        self.assertIsNotNone(totals["avg_duration_days"])

    def test_workload_is_shown_with_its_kind_and_size_not_as_a_score(self):
        data = self.indicators()
        owner = {row["id"]: row for row in data["open_by_owner"]}[self.alice.pk]
        self.assertEqual((owner["open"], owner["overdue"], owner["urgent"]), (1, 1, 1))
        unit = data["by_unit"][0]
        self.assertEqual((unit["count"], unit["rated_of"], unit["on_time_rate"], unit["hours"]), (3, 2, 50, 10.0))
        assigner = data["by_assigner"][0]
        self.assertEqual((assigner["name"], assigner["count"]), ("manager", 3))
        self.assertNotIn("score", str(data))
        self.assertNotIn("rank", str(data))

    def test_stages_where_the_delay_repeats(self):
        for index in range(2):
            plan = services.create(actor=self.manager, values={"title": f"خطة {index}", "unit": self.finance,
                                                                "start_date": self.today - datetime.timedelta(days=10)},
                                   assignees=[self.alice.pk], stages=[{"title": "جمع البيانات", "days": 2}, {"title": "التدقيق", "days": 20}])
            self.assertEqual(plan.subtasks.count(), 2)
        rows = self.indicators()["stage_delays"]
        self.assertEqual([(row["title"], row["late"], row["total"], row["rate"]) for row in rows], [("جمع البيانات", 2, 2, 100)])

    def test_units_are_compared_across_periods_with_their_denominators(self):
        periods = self.indicators(period="month")["periods"]
        self.assertEqual(periods["period"], "month")
        label = periods["labels"][-1]
        values = periods["units"][0]["values"][label]
        self.assertEqual((values["count"], values["done"], values["rated_of"], values["on_time_rate"]), (3, 2, 2, 50))
        for period in ("half", "year"):
            grouped = self.indicators(period=period)["periods"]
            self.assertEqual(grouped["period"], period)
            last = grouped["labels"][-1]
            self.assertEqual(grouped["units"][0]["values"][last]["count"], 3)
            self.assertTrue(last.endswith("-01"))
        self.assertEqual(self.indicators(period="quarter")["periods"]["period"], "month")


class ChainApprovalTests(World, TestCase):
    """اعتماد بالتسلسل الإداري: رئيس الوحدة ← رئيس الأعلى ← العميد، بالترتيب؛ والإرجاع من أي مستوى يعيد السلسلة."""

    def setUp(self):
        self.make_world()
        from apps.organisation import services as organisation_services

        self.dean = create_account(username="dean", user_types=[UserType.objects.get(code="employee")], actor=SETUP)
        for unit, person, code in ((self.finance, self.bob, "finance-head"), (self.college, self.dean, "college-head")):
            position = organisation_services.create_position(code=code, name_en=code, unit=unit, is_leadership=True)
            seated(actor=SETUP, profile=person.profile, position=position, start_date=self.since)
        self.chained = AssignmentType.objects.create(code="plan", name_ar="خطة", approval_levels=2)

    def test_levels_approve_in_order_and_only_the_last_closes(self):
        from apps.notifications.services import inbox

        item = self.assign([self.alice], assignment_type=self.chained)
        with self.captureOnCommitCallbacks(execute=True):
            services.submit(actor=self.alice, assignment=item, note="جاهزة")
        chain = list(item.approvals.order_by("level").values_list("user_id", flat=True))
        self.assertEqual(chain, [self.bob.pk, self.dean.pk])
        with self.assertRaises(PermissionDenied):
            services.approve(actor=self.dean, assignment=item)  # ليس دوره بعد
        with self.assertRaises(PermissionDenied):
            services.approve(actor=self.manager, assignment=item)  # المكلِّف ليس في السلسلة
        with self.captureOnCommitCallbacks(execute=True):
            services.approve(actor=self.bob, assignment=item, note="موافق")
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.IN_REVIEW)
        self.assertIn(f"مهمة بانتظار اعتمادك (المستوى التالي): {item.title}", [row.notification.title for row in inbox(self.dean)])
        services.approve(actor=self.dean, assignment=item)
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.DONE)

    def test_a_return_at_any_level_restarts_the_chain_on_the_next_submission(self):
        item = self.assign([self.alice], assignment_type=self.chained)
        services.submit(actor=self.alice, assignment=item, note="أولى")
        services.approve(actor=self.bob, assignment=item)
        services.send_back(actor=self.dean, assignment=item, note="أضف الكلفة")
        self.assertEqual(Assignment.objects.get(pk=item.pk).status, S.RETURNED)
        services.submit(actor=self.alice, assignment=item, note="ثانية")
        current = item.approvals.filter(status="PENDING").order_by("-round", "level").first()
        self.assertEqual((current.round, current.level, current.user_id), (2, 1, self.bob.pk))
        data = self.client_for(self.alice).get(f"{API}{item.pk}/").json()
        self.assertEqual([row["status"] for row in data["approvals"]], ["PENDING", "PENDING"])

    def test_the_assignee_never_approves_their_own_work(self):
        item = self.assign([self.bob], assignment_type=self.chained)
        services.submit(actor=self.bob, assignment=item, note="جاهزة")
        self.assertEqual(list(item.approvals.values_list("user_id", flat=True)), [self.dean.pk])


class ReassignTemplateRecurrenceTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def test_reassignment_needs_a_reason_and_keeps_the_role(self):
        item = services.create(actor=self.manager, values={"title": "جرد", "unit": self.finance},
                               team=[{"user": self.alice.pk, "lead": True, "part": "الجرد", "due_date": None}])
        with self.assertRaises(ValidationError):
            services.reassign(actor=self.manager, assignment=item, from_user=self.alice.pk, to_user=self.bob.pk, reason=" ")
        with self.assertRaises(PermissionDenied):
            services.reassign(actor=self.alice, assignment=item, from_user=self.alice.pk, to_user=self.bob.pk, reason="إجازة")
        services.reassign(actor=self.manager, assignment=item, from_user=self.alice.pk, to_user=self.bob.pk, reason="إجازة اعتيادية")
        member = item.members.get()
        self.assertEqual((member.user_id, member.is_lead, member.part), (self.bob.pk, True, "الجرد"))
        event = item.events.get(kind="REASSIGNED")
        self.assertEqual((event.note, event.data["removed"], event.data["added"]), ("إجازة اعتيادية", [self.alice.pk], [self.bob.pk]))

    def test_templates_fill_defaults_and_steps_and_need_the_global_permission(self):
        with self.assertRaises(PermissionDenied):
            services.save_template(actor=self.manager, values={"code": "monthly", "name_ar": "تقرير شهري", "title": "التقرير الشهري"})
        self.grant(self.manager, self.role("templates", [MANAGE_TYPES]), "GLOBAL")
        template = services.save_template(actor=self.manager, values={
            "code": "monthly", "name_ar": "تقرير شهري", "title": "التقرير الشهري", "duration_days": 5, "priority": "HIGH",
            "steps": [{"title": "جمع", "days": 2}, {"title": " ", "days": 1}, {"title": "صياغة", "days": 3}]})
        self.assertEqual(template.steps, [{"title": "جمع", "days": 2}, {"title": "صياغة", "days": 3}])
        response = self.client_for(self.manager).post(API, {"template": template.pk, "unit": self.finance.pk, "assignees": [self.alice.pk]},
                                                      format="json")
        self.assertEqual(response.status_code, 201, response.content)
        data = response.json()
        self.assertEqual((data["title"], data["priority"], len(data["subtasks"])), ("التقرير الشهري", "HIGH", 2))
        self.assertEqual(data["due_date"], str(timezone.localdate() + datetime.timedelta(days=5)))

    def test_recurring_tasks_create_one_independent_copy_per_cycle(self):
        self.grant(self.manager, self.role("templates", [MANAGE_TYPES]), "GLOBAL")
        template = services.save_template(actor=self.manager, values={"code": "weekly", "name_ar": "متابعة أسبوعية",
                                                                      "title": "المتابعة الأسبوعية", "duration_days": 2})
        start = timezone.localdate() - datetime.timedelta(days=8)
        rule = services.create_recurrence(actor=self.manager, template=template, unit=self.finance, assignees=[self.alice.pk],
                                          frequency="WEEKLY", start=start)
        self.assertEqual(services.run_recurrences(), 2)  # دورتان فاتتا
        self.assertEqual(services.run_recurrences(), 0)  # لا تكرار
        cycles = list(Assignment.objects.filter(recurrence=rule, parent__isnull=True).order_by("cycle_key").values_list("cycle_key", "due_date"))
        self.assertEqual(cycles, [(start.isoformat(), start + datetime.timedelta(days=2)),
                                  ((start + datetime.timedelta(days=7)).isoformat(), start + datetime.timedelta(days=9))])
        rule.refresh_from_db()
        self.assertEqual(rule.next_run, start + datetime.timedelta(days=14))
        with self.assertRaises(ValidationError):
            services.create_recurrence(actor=self.manager, template=template, unit=self.finance, assignees=[self.alice.pk],
                                       frequency="DAILY", start=start)

    def test_a_rule_pauses_itself_when_its_creator_loses_the_right(self):
        self.grant(self.manager, self.role("templates", [MANAGE_TYPES]), "GLOBAL")
        template = services.save_template(actor=self.manager, values={"code": "m", "name_ar": "شهري", "title": "شهري"})
        rule = services.create_recurrence(actor=self.manager, template=template, unit=self.finance, assignees=[self.alice.pk],
                                          frequency="MONTHLY", start=timezone.localdate())
        from apps.organisation.models import UnitMembership

        UnitMembership.objects.filter(profile__user=self.alice).update(end_date=timezone.localdate() - datetime.timedelta(days=1))
        self.assertEqual(services.run_recurrences(), 0)
        rule.refresh_from_db()
        self.assertFalse(rule.is_active)
        self.assertTrue(rule.paused_reason)


class LinkAndAssistantTests(World, TestCase):
    """الربط بمعاملة قائمة دون تكرار بياناتها، والمساعد الإحصائي (اقتراح لا قرار)."""

    def setUp(self):
        self.make_world()
        from apps.requests.models import AdministrativeRequest, RequestType

        kind = RequestType.objects.create(code="leave", name_en="Leave", workflow_code="leave-flow")
        self.request_row = AdministrativeRequest.objects.create(requester=self.alice.profile, organisation_unit=self.finance,
                                                                request_type=kind, title="طلب إجازة", body="...")
        self.item = self.assign([self.alice])

    def test_linking_needs_to_see_the_target_and_hides_it_from_those_who_cannot(self):
        with self.assertRaises(ValidationError):
            services.link(actor=self.manager, assignment=self.item, kind="REQUEST", object_id=self.request_row.pk)  # لا يراه المكلِّف
        services.link(actor=self.alice, assignment=self.item, kind="REQUEST", object_id=self.request_row.pk)
        services.link(actor=self.alice, assignment=self.item, kind="REQUEST", object_id=self.request_row.pk)  # لا تكرار
        self.assertEqual(self.item.links.count(), 1)
        mine = self.client_for(self.alice).get(f"{API}{self.item.pk}/").json()["links"]
        self.assertEqual((mine[0]["label"], mine[0]["url"]), ("طلب إجازة", f"/requests/{self.request_row.pk}"))
        theirs = self.client_for(self.manager).get(f"{API}{self.item.pk}/").json()["links"]
        self.assertEqual((theirs[0]["label"], theirs[0].get("hidden")), (None, True))
        with self.assertRaises(PermissionDenied):
            services.link(actor=self.carol, assignment=self.item, kind="REQUEST", object_id=self.request_row.pk)
        found = self.client_for(self.alice).get(f"{API}link-search/", {"kind": "REQUEST", "q": "إجازة"}).json()["results"]
        self.assertEqual([row["id"] for row in found], [self.request_row.pk])
        self.assertEqual(self.client_for(self.manager).get(f"{API}link-search/", {"kind": "REQUEST"}).json()["results"], [])
        services.unlink(actor=self.alice, assignment=self.item, link_id=self.item.links.get().pk)
        self.assertFalse(self.item.links.exists())

    def test_the_assistant_suggests_from_finished_similar_tasks_and_writes_nothing(self):
        from django.utils import timezone as tz

        empty = services.suggest(actor=self.manager, type_id=self.report.pk)
        self.assertEqual((empty["duration_days"], empty["basis"]), (None, 0))
        for days in (2, 4, 6):
            item = services.create(actor=self.manager, values={"title": f"تقرير {days}", "unit": self.finance, "assignment_type": self.report},
                                   assignees=[self.alice.pk], stages=[{"title": "جمع"}, {"title": "صياغة"}])
            Assignment.objects.filter(pk=item.pk).update(status=S.DONE, assigned_at=tz.now() - datetime.timedelta(days=days), completed_at=tz.now())
        before = Assignment.objects.count()
        data = self.client_for(self.manager).get(f"{API}suggest/", {"type": self.report.pk}).json()
        self.assertEqual((data["duration_days"], data["basis"], data["source"]), (4, 3, "type"))
        self.assertEqual([step["title"] for step in data["steps"]], ["جمع", "صياغة"])
        self.assertEqual(Assignment.objects.count(), before)
