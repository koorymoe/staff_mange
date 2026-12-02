"""اختبار قبول متكامل: «إعداد تقرير شامل عن ملاك الجامعة» من الإنشاء إلى الإغلاق، عبر الـ API كما تستدعيه الواجهة.

الأدوار (أسماء التنفيذ الفعلية):
- العميد dean: يملك assignments.create/view/cancel/view_reports بنطاق «الكلية وما تحتها» (SUBTREE).
- مسؤول الموارد البشرية hr_head: شاغل منصب رئاسة شعبة الموارد البشرية (المسؤول الرئيسي is_lead).
- collector: جمع البيانات. auditor ثم auditor2: التدقيق (يُعاد الإسناد بينهما). outsider: من وحدة أخرى بلا صلاحية.
الحالات الفعلية: NEW (مسندة) → ACKNOWLEDGED → IN_PROGRESS ↔ ON_HOLD → IN_REVIEW → RETURNED → … → DONE؛ وCANCELLED.
"""

import datetime

from django.test import TestCase
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.notifications.models import Notification, NotificationDelivery
from apps.notifications.services import inbox
from apps.organisation import memberships
from apps.organisation import services as organisation_services
from apps.organisation.models import MembershipType
from apps.accounts.models import UserType
from apps.accounts.services.account import create_account

from . import notify, services
from .codes import CANCEL, CREATE, VIEW, VIEW_REPORTS
from .models import Assignment, AssignmentSettings, AssignmentType
from .tests import API, SETUP, World, pdf

S = Assignment.Status


class UniversityStaffReportScenario(World, TestCase):
    def setUp(self):
        self.make_world()
        self.hr = self.finance  # شعبة الموارد البشرية في الاختبار
        staff = UserType.objects.get(code="employee")
        primary = MembershipType.objects.get(code="primary")
        make = lambda name: create_account(username=name, user_types=[staff], actor=SETUP)  # noqa: E731
        self.dean, self.hr_head, self.collector, self.auditor, self.auditor2 = (
            make(name) for name in ("dean", "hr_head", "collector", "auditor", "auditor2"))
        for person in (self.hr_head, self.collector, self.auditor, self.auditor2):
            memberships.add_membership(actor=SETUP, profile=person.profile, organisation_unit=self.hr, membership_type=primary,
                                       start_date=self.since)
        memberships.add_membership(actor=SETUP, profile=self.dean.profile, organisation_unit=self.college, membership_type=primary,
                                   start_date=self.since)
        position = organisation_services.create_position(code="hr-head", name_en="HR head", unit=self.hr, is_leadership=True)
        organisation_services.assign_position(actor=SETUP, profile=self.hr_head.profile, position=position, start_date=self.since)
        dean_position = organisation_services.create_position(code="dean", name_en="Dean", unit=self.college, is_leadership=True)
        organisation_services.assign_position(actor=SETUP, profile=self.dean.profile, position=dean_position, start_date=self.since)
        self.grant(self.dean, self.role("dean", [CREATE, VIEW, CANCEL, VIEW_REPORTS]), "SUBTREE", organisation_unit=self.college)
        self.report_type = AssignmentType.objects.create(code="staff-report", name_ar="تقرير", requires_review=True, requires_attachment=True)

    # --- أدوات ---
    def api(self, account):
        return self.client_for(account)

    def act(self, account, item_id, action, expected=200, **body):
        response = self.api(account).post(f"{API}{item_id}/{action}/", body, format="json")
        self.assertEqual(response.status_code, expected, (action, account.username, response.content[:300]))
        return response.json() if response.status_code == 200 else response

    def detail(self, account, item_id):
        response = self.api(account).get(f"{API}{item_id}/")
        self.assertEqual(response.status_code, 200, response.content[:200])
        return response.json()

    def titles(self, account):
        return [row.notification.title for row in inbox(account)]

    def create_plan(self):
        today = timezone.localdate()
        with self.captureOnCommitCallbacks(execute=True):
            response = self.api(self.dean).post(API, {
                "title": "إعداد تقرير شامل عن ملاك الجامعة", "unit": self.hr.pk, "assignment_type": self.report_type.pk,
                "priority": "HIGH", "start_date": str(today), "due_date": str(today + datetime.timedelta(days=10)),
                "team": [{"user": self.hr_head.pk, "lead": True}],
                "stages": [
                    {"title": "جمع بيانات الموظفين", "assignee": self.collector.pk, "days": 2},
                    {"title": "تدقيق البيانات", "assignee": self.auditor.pk, "days": 2},
                    {"title": "إعداد التقرير النهائي", "assignee": self.hr_head.pk, "days": 3},
                    {"title": "مراجعة المخرج", "assignee": self.hr_head.pk, "days": 3, "reviewer": self.dean.pk},
                ],
            }, format="json")
        self.assertEqual(response.status_code, 201, response.content[:400])
        return response.json()

    # --- السيناريو الكامل ---
    def test_full_lifecycle_from_assignment_to_closing(self):
        plan = self.create_plan()
        main = plan["id"]
        stages = {row["stage_order"]: row["id"] for row in plan["subtasks"]}

        # 1) الإنشاء والإسناد: مسندة، بتاريخ إسناد، ومسؤول رئيسي، وأربع مراحل مرتبة بمواعيد تراكمية.
        self.assertEqual((plan["status"], plan["lead"]["id"], plan["kind"]), ("NEW", self.hr_head.pk, "ASSIGNED"))
        self.assertIsNotNone(plan["assigned_at"])
        today = timezone.localdate()
        self.assertEqual([row["due_date"] for row in plan["subtasks"]],
                         [str(today + datetime.timedelta(days=days)) for days in (2, 4, 7, 10)])
        self.assertIn(f"كُلّفت بمهمة: {plan['title']}", self.titles(self.hr_head))
        self.assertIn("كُلّفت بمهمة: جمع بيانات الموظفين", self.titles(self.collector))

        # 2) تأكيد الاستلام ثم بدء التنفيذ.
        self.assertEqual(self.act(self.hr_head, main, "acknowledge")["status"], "ACKNOWLEDGED")
        self.act(self.hr_head, main, "acknowledge", expected=400)  # إعادة المحاولة لا تكرر الحدث
        self.assertEqual(self.act(self.hr_head, main, "start")["status"], "IN_PROGRESS")

        # 3) المراحل: التدقيق لا يبدأ قبل اكتمال الجمع، والتقرير لا يبدأ قبل التدقيق.
        self.act(self.auditor, stages[2], "start", expected=400)
        self.act(self.hr_head, stages[3], "start", expected=400)
        self.assertEqual([row["locked"] for row in self.detail(self.dean, main)["subtasks"]], [False, True, True, True])
        self.act(self.collector, stages[1], "acknowledge")
        self.act(self.collector, stages[1], "start")

        # 4) طلب تمديد وقرار الموافقة.
        stage1_due = self.detail(self.collector, stages[1])["due_date"]
        new_due = str(datetime.date.fromisoformat(stage1_due) + datetime.timedelta(days=1))
        with self.captureOnCommitCallbacks(execute=True):
            self.act(self.collector, stages[1], "extension", due_date=new_due, reason="ملفات فرع ثانٍ لم تصل")
        self.act(self.collector, stages[1], "extension-decision", expected=403, approve=True)  # المسؤول لا يقرر تمديده
        with self.captureOnCommitCallbacks(execute=True):
            decided = self.act(self.dean, stages[1], "extension-decision", approve=True)
        self.assertEqual(decided["due_date"], new_due)
        self.assertEqual([(row["status"], row["reason"]) for row in decided["extensions"]], [("APPROVED", "ملفات فرع ثانٍ لم تصل")])
        self.assertTrue(any(title.startswith("قُبل تمديد المهمة") for title in self.titles(self.collector)))

        # 5) إنجاز الجمع (بملخص) واعتماده من المكلِّف.
        self.act(self.collector, stages[1], "submit", expected=400, note="")  # الملخص إلزامي
        self.assertEqual(self.act(self.collector, stages[1], "submit", note="جُمعت بيانات 412 موظفاً")["status"], "IN_REVIEW")
        self.act(self.collector, stages[1], "approve", expected=403)  # لا يعتمد عمله
        self.assertEqual(self.act(self.dean, stages[1], "approve")["status"], "DONE")

        # 6) إعادة إسناد التدقيق (إجازة) بسبب موثّق؛ المسؤول السابق يفقد الإجراء.
        self.act(self.dean, stages[2], "reassign", expected=400, from_user=self.auditor.pk, to_user=self.auditor2.pk, reason="")
        with self.captureOnCommitCallbacks(execute=True):
            moved = self.act(self.dean, stages[2], "reassign", from_user=self.auditor.pk, to_user=self.auditor2.pk, reason="إجازة اعتيادية")
        self.assertEqual(moved["lead"]["id"], self.auditor2.pk)
        self.assertIn("أُسندت إليك مهمة: تدقيق البيانات", self.titles(self.auditor2))
        self.api(self.auditor).post(f"{API}{stages[2]}/start/")  # لم يعد مسؤولاً
        self.assertNotEqual(Assignment.objects.get(pk=stages[2]).status, S.IN_PROGRESS)

        # 7) التوقف المؤقت بسبب، ثم الاستئناف، ثم الإنجاز.
        self.act(self.auditor2, stages[2], "start")
        self.act(self.auditor2, stages[2], "hold", expected=400, reason="")
        self.assertEqual(self.act(self.auditor2, stages[2], "hold", reason="انقطاع نظام الرواتب")["status"], "ON_HOLD")
        self.act(self.auditor2, stages[2], "submit", expected=400, note="لا يُسلَّم وهو متوقف")
        self.assertEqual(self.act(self.auditor2, stages[2], "resume")["status"], "IN_PROGRESS")
        self.act(self.auditor2, stages[2], "submit", note="دُقّقت البيانات")
        self.act(self.dean, stages[2], "approve")

        # 8) التقرير النهائي، ثم مرحلة المراجعة بجهة اعتمادها (العميد): إرجاع للاستكمال ثم إعادة تسليم وقبول.
        self.act(self.hr_head, stages[3], "start")
        self.act(self.hr_head, stages[3], "submit", note="أُعدّت مسودة التقرير")
        self.act(self.dean, stages[3], "approve")
        self.act(self.hr_head, stages[4], "submit", note="المخرج للمراجعة")
        with self.captureOnCommitCallbacks(execute=True):
            self.assertEqual(self.act(self.dean, stages[4], "return", note="أضف جدول الملاك حسب الكليات")["status"], "RETURNED")
        self.assertIn("أُرجعت المهمة للتعديل: مراجعة المخرج", self.titles(self.hr_head))
        self.act(self.hr_head, stages[4], "submit", note="أُضيف الجدول")
        self.assertEqual(self.act(self.dean, stages[4], "approve")["status"], "DONE")

        # 9) المهمة الرئيسية: لا تُسلَّم بلا المستند المطلوب؛ تسليم بمرفق، إرجاع، إعادة تسليم بمرفق جديد، ثم إغلاق.
        self.act(self.hr_head, main, "submit", expected=400, note="التقرير جاهز")
        upload = self.api(self.hr_head).post(f"{API}{main}/attachments/", {"files": [pdf("report-v1.pdf")]}, format="multipart")
        self.assertEqual(upload.status_code, 201)
        self.assertEqual(self.act(self.hr_head, main, "submit", note="التقرير جاهز")["status"], "IN_REVIEW")
        self.act(self.dean, main, "return", note="صحّح أعداد التدريسيين")
        self.act(self.hr_head, main, "submit", expected=400, note="صُحّح")  # بعد الإرجاع يلزم مستند جديد
        self.api(self.hr_head).post(f"{API}{main}/attachments/", {"files": [pdf("report-v2.pdf", b"2")]}, format="multipart")
        self.act(self.hr_head, main, "submit", note="صُحّحت الأعداد")
        with self.captureOnCommitCallbacks(execute=True):
            closed = self.act(self.dean, main, "approve", note="مقبول")
        self.assertEqual((closed["status"], closed["progress"], closed["timing"]), ("DONE", 100, "done_on_time"))

        # 10) السجل الكامل محفوظ: كل تسليم ونتيجته، والأحداث بالترتيب، والتدقيق العام.
        record = self.detail(self.dean, main)
        self.assertEqual([(row["summary"], row["outcome"]) for row in record["submissions"]],
                         [("التقرير جاهز", "RETURNED"), ("صُحّحت الأعداد", "APPROVED")])
        kinds = [row["kind"] for row in record["events"]]
        for expected in ("CREATED", "ACKNOWLEDGED", "STARTED", "ATTACHMENT", "SUBMITTED", "RETURNED", "APPROVED"):
            self.assertIn(expected, kinds)
        self.assertLess(kinds.index("RETURNED"), kinds.index("APPROVED"))
        self.assertEqual(len(record["attachments"]), 2)  # النسخة الأولى لم تُحذف
        stage2_kinds = [row["kind"] for row in self.detail(self.dean, stages[2])["events"]]
        self.assertEqual([kind for kind in stage2_kinds if kind in ("REASSIGNED", "HELD", "RESUMED")], ["REASSIGNED", "HELD", "RESUMED"])
        self.assertGreater(AuditLog.objects.filter(target_content_type__model="assignment", target_object_id=main).count(), 5)
        times = record["times"]
        self.assertTrue(times["assigned_at"] and times["started_at"] and times["submitted_at"] and times["completed_at"])

        # 11) الإشعارات: لا بريد يخرج، وكلها إشعارات نظام بمفتاح فريد.
        self.assertFalse(NotificationDelivery.objects.exclude(email_status=NotificationDelivery.Email.NONE).exists())
        self.assertEqual(Notification.objects.filter(is_system=True).count(), Notification.objects.count())

    # --- الصلاحيات والمرفقات ---
    def test_out_of_scope_people_cannot_see_act_or_download(self):
        plan = self.create_plan()
        main = plan["id"]
        self.api(self.hr_head).post(f"{API}{main}/attachments/", {"files": [pdf()]}, format="multipart")
        attachment = Assignment.objects.get(pk=main).attachments.get()
        url = f"{API}{main}/attachments/{attachment.pk}/file/"
        for account in (self.carol, self.outsider):
            self.assertEqual(self.api(account).get(f"{API}{main}/").status_code, 404)
            self.assertEqual(self.api(account).get(url).status_code, 404)
            self.assertEqual(self.api(account).post(f"{API}{main}/start/").status_code, 404)
            self.assertEqual(self.api(account).post(f"{API}{main}/cancel/", {"reason": "x"}, format="json").status_code, 404)
        self.assertEqual(self.api(self.hr_head).get(url).status_code, 200)
        self.assertEqual(self.api(self.dean).get(url).status_code, 200)
        # المسؤول لا يلغي، والمكلِّف لا ينفّذ.
        self.act(self.hr_head, main, "cancel", expected=403, reason="لا أريدها")
        self.act(self.dean, main, "start", expected=403)
        # جامع البيانات يرى مرحلته فقط، لا يعدّل المهمة الرئيسية.
        self.assertEqual(self.api(self.collector).patch(f"{API}{main}/", {"title": "x"}, format="json").status_code, 404)

    # --- المواعيد والتأخير والتنبيهات والتصعيد ---
    def test_deadlines_reminders_and_controlled_escalation(self):
        plan = self.create_plan()
        stage1 = next(row["id"] for row in plan["subtasks"] if row["stage_order"] == 1)
        today = timezone.localdate()
        Assignment.objects.filter(pk=stage1).update(due_date=today - datetime.timedelta(days=4), effective_due=today - datetime.timedelta(days=4))
        row = self.detail(self.dean, stage1)
        self.assertEqual((row["status"], row["timing"], row["overdue"]), ("NEW", "overdue", True))
        notify.remind(today)
        self.assertIn("مهمة متأخرة: جمع بيانات الموظفين", self.titles(self.collector))
        self.assertIn("مهمة متأخرة: جمع بيانات الموظفين", self.titles(self.dean))
        self.assertFalse([title for title in self.titles(self.hr_head) if title.startswith("تصعيد")])  # التصعيد معطَّل افتراضياً
        AssignmentSettings.objects.create(escalation_enabled=True, escalate_after_days=3, escalation_min_priority="HIGH")
        sent = notify.remind(today)
        self.assertEqual(sent, 1)
        self.assertIn("تصعيد: مهمة متأخرة 4 أيام في وحدتك", self.titles(self.hr_head))
        self.assertEqual(notify.remind(today), 0)  # إعادة التشغيل لا تكرر
        main_row = self.detail(self.dean, plan["id"])
        self.assertEqual((main_row["blocking"]["order"], main_row["blocking"]["overdue"]), (1, True))

    # --- الإحصاءات بعد الفلترة ---
    def test_reports_and_dashboard_after_filtering(self):
        plan = self.create_plan()
        other = self.api(self.dean).post(API, {"title": "مهمة للتقنيات", "unit": self.it.pk, "assignees": [self.carol.pk]}, format="json")
        self.assertEqual(other.status_code, 201, other.content[:200])
        hr_only = self.api(self.dean).get(f"{API}reports/", {"unit": self.hr.pk}).json()
        everything = self.api(self.dean).get(f"{API}reports/").json()
        self.assertEqual(hr_only["totals"]["all"], 5)  # الرئيسية + 4 مراحل
        self.assertEqual(everything["totals"]["all"], 6)
        self.assertEqual(sum(row["count"] for row in hr_only["by_unit"]), 5)
        self.assertEqual(self.api(self.collector).get(f"{API}reports/").status_code, 403)
        board = self.api(self.hr_head).get(f"{API}dashboard/").json()
        self.assertEqual(board["mine"]["open"], 3)  # الرئيسية + مرحلتا التقرير والمراجعة
        mine = [row["id"] for row in self.api(self.collector).get(API, {"box": "mine"}).json()["results"]]
        self.assertEqual(mine, [next(row["id"] for row in plan["subtasks"] if row["stage_order"] == 1)])
        # لا يوجد تصدير للمهام في الكود: نتأكد أن المسار غير موجود بدل افتراضه.
        self.assertEqual(self.api(self.dean).get(f"{API}reports/export/").status_code, 404)

    # --- الإلغاء وإعادة المحاولة ---
    def test_cancel_cascades_and_retries_are_safe(self):
        plan = self.create_plan()
        main = plan["id"]
        self.act(self.dean, main, "cancel", expected=400, reason="")
        with self.captureOnCommitCallbacks(execute=True):
            cancelled = self.act(self.dean, main, "cancel", reason="أُلغي التكليف بقرار جديد")
        self.assertEqual(cancelled["status"], "CANCELLED")
        self.assertEqual({row["status"] for row in cancelled["subtasks"]}, {"CANCELLED"})
        self.act(self.dean, main, "cancel", expected=400, reason="مرة ثانية")  # لا إلغاء مرتين
        self.act(self.hr_head, main, "start", expected=400)
        self.assertIn(f"أُلغيت المهمة: {plan['title']}", self.titles(self.hr_head))
        self.assertEqual(Notification.objects.filter(title=f"أُلغيت المهمة: {plan['title']}").count(), 1)
        self.assertEqual(self.detail(self.dean, main)["cancel_reason"], "أُلغي التكليف بقرار جديد")
        # إعادة المحاولة للتذكير والتكرار لا تنشئ شيئاً مكرراً.
        self.assertEqual(services.run_recurrences(), 0)
        notify.remind()
        self.assertEqual(notify.remind(), 0)


    # --- فحص حدّ: تمديد مرحلة بعد موعد المهمة الرئيسية ---
    def test_a_stage_cannot_be_extended_past_its_parent_deadline(self):
        plan = self.create_plan()
        stage1 = next(row["id"] for row in plan["subtasks"] if row["stage_order"] == 1)
        beyond = str(datetime.date.fromisoformat(plan["due_date"]) + datetime.timedelta(days=5))
        self.act(self.collector, stage1, "extension", expected=400, due_date=beyond, reason="أحتاج وقتاً")
