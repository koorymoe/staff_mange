import datetime
import io
import tempfile

from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, override_settings
from django.utils import timezone
from PIL import Image as PILImage
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.authorization.models import Role
from apps.organisation.models import MembershipType
from apps.requests.tests import SETUP, RequestsWorld
from apps.workflow.models import AssignmentStrategy, StepType, TransitionAction as A
from apps.workflow.services.publishing import publish_definition
from apps.workflow.services.runtime import take_action
from apps.workflow.tests.fixtures import definition, step, transition

from . import codes, services
from .models import Hall, HallBooking, HallBookingSlot
from .workflow_subject import HALL_BOOKING

T = datetime.time


class HallsWorld(RequestsWorld):
    """عالم الطلبات نفسه + قاعة في الكلية، ومسار «رئيس وحدة الحاجز يوافق». الموظف وحده يملك book_hall."""

    def make_world(self):
        super().make_world()
        for entry in codes.HALL_CODES:
            self.codes[entry] = authorization_services.create_permission(actor=SETUP, code=entry, name_en=entry)
        self.grant(self.employee, self.role("booker", [codes.BOOK_HALL, codes.VIEW_BOOKING]), "SUBTREE",
                   organisation_unit=self.college)
        self.grant(self.superior, self.role("hall-manager", [codes.MANAGE_HALL]), "SUBTREE", organisation_unit=self.college)
        flow = definition(code="hall-booking", subject_type=HALL_BOOKING.key)
        submitted = step(flow, "submitted", StepType.START)
        review = step(flow, "review", StepType.APPROVAL, assignment_strategy=AssignmentStrategy.SUBJECT_UNIT_HEAD, due_days=2)
        approved, rejected, withdrawn = (step(flow, code, StepType.END) for code in ("approved", "rejected", "withdrawn"))
        transition(submitted, review, A.SUBMIT)
        transition(submitted, withdrawn, A.CANCEL)
        transition(review, approved, A.APPROVE)
        transition(review, rejected, A.REJECT, requires_comment=True)
        publish_definition(definition=flow, actor=self.root_user)
        self.hall = Hall.objects.create(code="h1", name_ar="قاعة 1", number="101", organisation_unit=self.college,
                                        workflow_code="hall-booking")
        self.day = datetime.date.today() + datetime.timedelta(days=3)

    def book(self, account=None, start=T(9), end=T(10), day=None, **extra):
        return services.submit_booking(actor=account or self.employee, hall=self.hall, organisation_unit=self.finance,
                                       purpose="محاضرة", date=day or self.day, start_time=start, end_time=end, **extra)

    def decide(self, instance, action, comment=""):
        task = instance.tasks.get(status="OPEN", step__code="review")
        take_action(task=task, action=action, actor=self.head, comment=comment)


class HallBookingTests(HallsWorld, TestCase):
    def setUp(self):
        self.make_world()

    def test_booking_waits_for_the_route_then_approval_confirms_it(self):
        row, instance = self.book()
        self.assertEqual(row.status, HallBooking.Status.PENDING)
        self.decide(instance, A.APPROVE)
        row.refresh_from_db()
        self.assertEqual(row.status, HallBooking.Status.APPROVED)

    def test_overlap_is_refused_while_pending_and_freed_after_rejection(self):
        _row, instance = self.book()
        with self.assertRaises(ValidationError):
            self.book(start=T(9, 30), end=T(11))
        self.book(start=T(10), end=T(11))  # يبدأ لحظة انتهاء الأول: لا تعارض
        self.decide(instance, A.REJECT, comment="لا")
        self.book(start=T(9), end=T(9, 45))

    def test_weekly_repeat_makes_one_slot_per_week_and_clashes_on_any_of_them(self):
        row, _ = self.book(repeat_weekly=True, repeat_until=self.day + datetime.timedelta(days=21))
        self.assertEqual(HallBookingSlot.objects.filter(booking=row).count(), 4)
        with self.assertRaises(ValidationError):
            self.book(day=self.day + datetime.timedelta(days=14))

    def test_bad_times_and_past_dates_are_refused(self):
        with self.assertRaises(ValidationError):
            self.book(start=T(10), end=T(9))
        with self.assertRaises(ValidationError):
            self.book(day=datetime.date.today() - datetime.timedelta(days=1))
        with self.assertRaises(ValidationError):
            self.book(repeat_weekly=True)

    def test_only_people_given_book_hall_can_book(self):
        primary = MembershipType.objects.get(code="primary")
        from apps.organisation import memberships
        memberships.add_membership(actor=SETUP, profile=self.colleague.profile, organisation_unit=self.finance,
                                   membership_type=primary, start_date=self.since)
        with self.assertRaises(PermissionDenied):
            self.book(account=self.colleague)
        self.assertFalse(HallBooking.objects.exists())

    def test_hall_without_a_route_cannot_be_booked(self):
        self.hall.workflow_code = ""
        self.hall.save()
        with self.assertRaises(ValidationError):
            self.book()

    def test_requester_cancels_and_the_slot_is_freed(self):
        row, instance = self.book()
        self.decide(instance, A.APPROVE)
        services.cancel_booking(actor=self.employee, booking=row)
        row.refresh_from_db()
        self.assertEqual(row.status, HallBooking.Status.CANCELLED)
        self.book()

    def test_api_manager_adds_hall_and_plain_user_cannot(self):
        client = APIClient()
        client.force_authenticate(self.superior)
        response = client.post("/api/halls/", {"code": "h2", "name_ar": "قاعة 2", "organisation_unit": self.it.pk,
                                               "workflow_code": "hall-booking"}, format="json")
        self.assertEqual(response.status_code, 201, response.content)
        client.force_authenticate(self.outsider)
        response = client.post("/api/halls/", {"code": "h3", "name_ar": "قاعة 3", "organisation_unit": self.it.pk}, format="json")
        self.assertEqual(response.status_code, 403)
        self.assertEqual(client.get("/api/halls/").json(), [])

    def test_api_booking_and_listing(self):
        client = APIClient()
        client.force_authenticate(self.employee)
        response = client.post("/api/halls/bookings/", {"hall": self.hall.pk, "organisation_unit": self.finance.pk,
                                                        "purpose": "ندوة", "date": str(self.day), "start_time": "09:00",
                                                        "end_time": "10:00"}, format="json")
        self.assertEqual(response.status_code, 201, response.content)
        self.assertEqual(len(client.get("/api/halls/bookings/").json()), 1)
        self.assertEqual(len(client.get(f"/api/halls/bookings/?hall={self.hall.pk}").json()), 1)
        self.assertTrue(client.get("/api/halls/").json()[0]["can_book"])


class ReportsTests(HallsWorld, TestCase):
    """تقارير القاعات: الأعداد حسب الشهر والقاعة والوحدة، والإشغال من المواعيد المؤكدة، وضمن نطاق الصلاحية فقط."""

    def setUp(self):
        self.make_world()
        self.grant(self.superior, self.role("hall-reports", [codes.VIEW_REPORTS]), "SUBTREE", organisation_unit=self.college)
        self.other = Hall.objects.create(code="h-it", name_ar="قاعة التقنيات", organisation_unit=self.it, workflow_code="hall-booking")
        _row, approved = self.book(start=T(9), end=T(11, 30))
        self.decide(approved, A.APPROVE)
        _row, rejected = self.book(start=T(12), end=T(13))
        self.decide(rejected, A.REJECT, comment="لا")
        self.book(start=T(14), end=T(15))  # بانتظار الموافقة
        month = f"{self.day:%Y-%m}"
        self.query = {"from": month, "to": month}

    def test_counts_hours_and_units(self):
        client = APIClient()
        client.force_authenticate(self.superior)
        report = client.get("/api/halls/reports/", self.query).json()
        self.assertEqual(report["totals"], {"bookings": 3, "approved": 1, "pending": 1, "rejected": 1, "cancelled": 0})
        self.assertEqual(report["months"][0]["bookings"], 3)
        hall = next(row for row in report["halls"] if row["id"] == self.hall.pk)
        self.assertEqual(hall["booked_hours"], 2.5)  # المؤكد فقط
        self.assertGreater(hall["available_hours"], 0)
        self.assertAlmostEqual(hall["occupancy"], round(2.5 / hall["available_hours"], 3))
        self.assertEqual(report["units"], [{"id": self.finance.pk, "name_ar": "المالية", "bookings": 3}])
        export = client.get("/api/halls/reports/export/", self.query)
        self.assertEqual(export.status_code, 200)
        self.assertTrue(export.content.startswith(b"PK"))  # ملف xlsx

    def test_only_halls_in_scope_and_only_with_the_permission(self):
        unit_only = create_account(username="it-reports")
        self.grant(unit_only, self.role("it-reports", [codes.VIEW_REPORTS]), "UNIT", organisation_unit=self.it)
        client = APIClient()
        client.force_authenticate(unit_only)
        report = client.get("/api/halls/reports/", self.query).json()
        self.assertEqual([row["id"] for row in report["halls"]], [self.other.pk])
        self.assertEqual(report["totals"]["bookings"], 0)
        client.force_authenticate(self.employee)
        self.assertEqual(client.get("/api/halls/reports/", self.query).status_code, 403)
        client.force_authenticate(self.superior)
        self.assertEqual(client.get("/api/halls/reports/", {"from": "2026-13"}).status_code, 400)
        self.assertEqual(client.get("/api/halls/reports/", {"from": "2026-05", "to": "2026-01"}).status_code, 400)


@override_settings(MEDIA_ROOT=tempfile.mkdtemp())
class HallDetailTests(HallsWorld, TestCase):
    """تفاصيل القاعة وموقعها وصورها (الصور للمدير العام فقط)."""

    def setUp(self):
        self.make_world()
        self.client = APIClient()

    def image(self, kind="PNG", name="hall.png"):
        buffer = io.BytesIO()
        PILImage.new("RGB", (40, 30), (10, 90, 60)).save(buffer, kind)
        return SimpleUploadedFile(name, buffer.getvalue())

    def test_detail_location_and_who_sees_the_hall(self):
        self.client.force_authenticate(self.superior)
        self.assertEqual(self.client.patch(f"/api/halls/{self.hall.pk}/", {"location": "البناية A، الطابق 2"}, format="json").status_code, 200)
        self.client.force_authenticate(self.employee)
        detail = self.client.get(f"/api/halls/{self.hall.pk}/").json()
        self.assertEqual((detail["location"], detail["photos"], detail["can_edit_photos"]), ("البناية A، الطابق 2", [], False))
        self.client.force_authenticate(self.outsider)
        self.assertEqual(self.client.get(f"/api/halls/{self.hall.pk}/").status_code, 404)

    def test_only_the_superuser_adds_and_removes_checked_photos(self):
        self.client.force_authenticate(self.superior)  # مدير القاعات ليس مديراً عاماً
        self.assertEqual(self.client.post(f"/api/halls/{self.hall.pk}/photos/", {"image": self.image()}).status_code, 403)
        self.client.force_authenticate(self.root_user)
        self.assertEqual(self.client.post(f"/api/halls/{self.hall.pk}/photos/",
                                          {"image": SimpleUploadedFile("x.png", b"not an image")}).status_code, 400)
        self.assertEqual(self.client.post(f"/api/halls/{self.hall.pk}/photos/", {"image": self.image("GIF", "a.png")}).status_code, 400)
        added = self.client.post(f"/api/halls/{self.hall.pk}/photos/", {"image": self.image()})
        self.assertEqual(added.status_code, 201)
        photo = added.json()["photos"][0]
        self.client.force_authenticate(self.employee)  # الحاجز يرى الصورة
        shown = self.client.get(photo["url"])
        self.assertEqual((shown.status_code, shown["Content-Type"]), (200, "image/png"))
        self.assertEqual(self.client.delete(photo["url"]).status_code, 403)
        self.client.force_authenticate(self.outsider)
        self.assertEqual(self.client.get(photo["url"]).status_code, 404)
        self.client.force_authenticate(self.root_user)
        self.assertEqual(self.client.delete(photo["url"]).status_code, 204)
        self.assertEqual(self.client.get(f"/api/halls/{self.hall.pk}/").json()["photos"], [])


class BookingFollowUpTests(HallsWorld, TestCase):
    """تفاصيل الحجز للمعالج (المهمة وسبب القرار)، وقائمة ما قرّره، وتصفية صندوق المهام بقسم واحد."""

    def setUp(self):
        self.make_world()
        self.client = APIClient()

    def test_handler_sees_the_open_task_then_the_reason_after_rejecting(self):
        row, instance = self.book()
        self.client.force_authenticate(self.head)
        detail = self.client.get(f"/api/halls/bookings/{row.pk}/").json()
        self.assertEqual((detail["run"], detail["can_act"]), (instance.pk, True))
        self.assertEqual(detail["task"], instance.tasks.get(status="OPEN", step__code="review").pk)
        self.client.force_authenticate(self.employee)  # صاحب الحجز ليس معالجاً
        self.assertFalse(self.client.get(f"/api/halls/bookings/{row.pk}/").json()["can_act"])
        self.decide(instance, A.REJECT, comment="القاعة محجوزة لامتحان")
        self.client.force_authenticate(self.head)
        detail = self.client.get(f"/api/halls/bookings/{row.pk}/").json()
        self.assertEqual((detail["status"], detail["decision_note"], detail["can_act"]), ("REJECTED", "القاعة محجوزة لامتحان", False))
        self.assertIsNotNone(detail["decided_at"])

    def test_decided_by_me_and_inbox_filter(self):
        first, approved = self.book(start=T(9), end=T(10))
        second, rejected = self.book(start=T(11), end=T(12))
        self.client.force_authenticate(self.head)
        inbox = self.client.get("/api/workflow/tasks/", {"inbox": 1, "subject_type": "halls.hallbooking"}).json()
        self.assertEqual(inbox["count"], 2)
        self.assertEqual(self.client.get("/api/workflow/tasks/", {"inbox": 1, "subject_type": "requests.administrativerequest"}).json()["count"], 0)
        self.assertEqual(self.client.get("/api/workflow/tasks/", {"subject_type": "nope.nothing"}).status_code, 400)
        self.decide(approved, A.APPROVE)
        self.decide(rejected, A.REJECT, comment="لا")
        mine = self.client.get("/api/halls/bookings/", {"decided_by": "me"}).json()
        self.assertEqual({(row["id"], row["my_decision"]) for row in mine}, {(first.pk, "APPROVE"), (second.pk, "REJECT")})
        only = self.client.get("/api/halls/bookings/", {"decided_by": "me", "status": "REJECTED"}).json()
        self.assertEqual([row["id"] for row in only], [second.pk])
        self.client.force_authenticate(self.employee)
        self.assertEqual(self.client.get("/api/halls/bookings/", {"decided_by": "me"}).json(), [])


class CalendarTests(HallsWorld, TestCase):
    """التقويم: مواعيد كل القاعات المرئية في الفترة؛ الملغاة والمرفوضة فقط إن طُلبت."""

    def setUp(self):
        self.make_world()
        self.client = APIClient()
        self.client.force_authenticate(self.employee)
        self.span = {"from": str(self.day), "to": str(self.day + datetime.timedelta(days=14))}

    def test_default_holds_and_status_filter(self):
        self.book(start=T(9), end=T(10), repeat_weekly=True, repeat_until=self.day + datetime.timedelta(days=7))
        _row, rejected = self.book(start=T(12), end=T(13))
        self.decide(rejected, A.REJECT, comment="لا")
        rows = self.client.get("/api/halls/calendar/", self.span).json()
        self.assertEqual([(row["day"], row["from"], row["status"]) for row in rows],
                         [(str(self.day), "09:00", "PENDING"), (str(self.day + datetime.timedelta(days=7)), "09:00", "PENDING")])
        refused = self.client.get("/api/halls/calendar/", {**self.span, "status": "REJECTED"}).json()
        self.assertEqual([(row["from"], row["status"]) for row in refused], [("12:00", "REJECTED")])
        self.assertEqual(self.client.get("/api/halls/calendar/", {**self.span, "status": "LOST"}).status_code, 400)
        self.assertEqual(self.client.get("/api/halls/calendar/", {"from": "2026-01-01", "to": "2026-12-31"}).status_code, 400)
        self.client.force_authenticate(self.outsider)
        self.assertEqual(self.client.get("/api/halls/calendar/", self.span).json(), [])


class StatusAndNotificationsTests(HallsWorld, TestCase):
    """حالات القاعة (الإغلاق يمنع الحجز ولا يلغي الموجود بل ينبّه المدير) وإشعارات الحجز."""

    def setUp(self):
        self.make_world()
        self.client = APIClient()

    def inbox(self, account, source="halls"):
        from apps.notifications.models import NotificationDelivery

        return list(NotificationDelivery.objects.filter(recipient=account, notification__source=source)
                    .values_list("notification__title", "notification__link"))

    def test_closing_refuses_new_bookings_keeps_old_and_alerts_the_manager(self):
        with self.captureOnCommitCallbacks(execute=True):
            row, approved = self.book()
        with self.captureOnCommitCallbacks(execute=True):
            self.decide(approved, A.APPROVE)
        self.client.force_authenticate(self.employee)  # الحاجز لا يغيّر حالة القاعة
        self.assertEqual(self.client.post(f"/api/halls/{self.hall.pk}/status/", {"status": "MAINTENANCE", "status_reason": "x"}).status_code, 403)
        self.client.force_authenticate(self.superior)
        self.assertEqual(self.client.post(f"/api/halls/{self.hall.pk}/status/", {"status": "MAINTENANCE"}).status_code, 400)  # بلا سبب
        with self.captureOnCommitCallbacks(execute=True):
            answer = self.client.post(f"/api/halls/{self.hall.pk}/status/", {
                "status": "MAINTENANCE", "status_reason": "تبديل التكييف",
                "status_from": str(self.day - datetime.timedelta(days=1)), "status_until": str(self.day + datetime.timedelta(days=2))}, format="json")
        self.assertEqual(answer.status_code, 200, answer.content)
        self.assertEqual([row_["id"] for row_ in answer.json()["affected_bookings"]], [row.pk])
        row.refresh_from_db()
        self.assertEqual(row.status, HallBooking.Status.APPROVED)  # لا إلغاء تلقائي
        self.assertTrue(any("فترة إغلاق" in title for title, _link in self.inbox(self.superior)))
        with self.assertRaises(ValidationError):
            self.book(start=T(15), end=T(16))
        self.book(day=self.day + datetime.timedelta(days=3))  # بعد الإغلاق: مقبول
        self.client.post(f"/api/halls/{self.hall.pk}/status/", {"status": "ACTIVE"}, format="json")
        self.book(start=T(15), end=T(16))  # رجعت متاحة
        from apps.audit.models import AuditLog
        self.assertTrue(AuditLog.objects.filter(changes__event="hall_status_changed").exists())

    def test_requester_is_told_received_approved_rejected_cancelled_and_reminded(self):
        from django.core.management import call_command

        with self.captureOnCommitCallbacks(execute=True):
            first, approved = self.book(start=T(9), end=T(10))
            second, rejected = self.book(start=T(11), end=T(12))
        with self.captureOnCommitCallbacks(execute=True):
            self.decide(approved, A.APPROVE)
            self.decide(rejected, A.REJECT, comment="محجوزة لامتحان")
        with self.captureOnCommitCallbacks(execute=True):
            services.cancel_booking(actor=self.employee, booking=first)
        titles = [title for title, _link in self.inbox(self.employee)]
        self.assertEqual(titles.count("استُلم طلب حجز القاعة"), 2)
        self.assertIn("تمت الموافقة على حجز القاعة", titles)
        self.assertIn("أُلغي حجز القاعة", titles)
        rejected_body = __import__("apps.notifications.models", fromlist=["Notification"]).Notification.objects.get(
            event_key=f"hall-booking:{second.pk}:rejected").body
        self.assertIn("محجوزة لامتحان", rejected_body)
        self.assertIn((f"/halls/bookings/{first.pk}"), [link for _title, link in self.inbox(self.employee)])
        client = APIClient()
        client.force_authenticate(self.employee)
        self.assertTrue(client.get("/api/notifications/inbox/", {"source": "halls"}).json()["count"] >= 4)
        # التذكير: حجز مؤكد بعد ساعات
        soon = timezone.localtime() + datetime.timedelta(hours=3)
        with self.captureOnCommitCallbacks(execute=True):
            third, run = services.submit_booking(actor=self.employee, hall=self.hall, organisation_unit=self.finance, purpose="ورشة",
                                                 date=soon.date(), start_time=T(soon.hour) if soon.hour < 23 else T(22),
                                                 end_time=T(min(soon.hour + 1, 23), 30 if soon.hour >= 22 else 0))
            self.decide(run, A.APPROVE)
        with self.captureOnCommitCallbacks(execute=True):
            call_command("hall_reminders", stdout=io.StringIO())
            call_command("hall_reminders", stdout=io.StringIO())
        from apps.notifications.models import Notification
        self.assertEqual(Notification.objects.filter(event_key__startswith="hall-slot:", source="halls").count(), 1)


class ManageFilterTests(HallsWorld, TestCase):
    def test_manage_lists_only_the_halls_one_manages(self):
        self.make_world()
        client = APIClient()
        client.force_authenticate(self.employee)  # حاجز لا مدير
        self.assertEqual(len(client.get("/api/halls/", {"all": "true"}).json()), 1)
        self.assertEqual(client.get("/api/halls/", {"all": "true", "manage": "1"}).json(), [])
        client.force_authenticate(self.superior)
        self.assertEqual([row["id"] for row in client.get("/api/halls/", {"all": "true", "manage": "1"}).json()], [self.hall.pk])


class BookerRoleTests(HallsWorld, TestCase):
    """دور «حاجز القاعات» وحده (بلا دور مقدّم الطلبات) يكفي ليحجز، ويُشرح الرفض إن نقص شيء."""

    def test_the_booker_role_alone_is_enough(self):
        from io import StringIO

        from django.core.management import call_command

        from apps.organisation import memberships
        from apps.organisation.models import MembershipType

        self.make_world()
        call_command("setup_halls_roles", "--confirm", "--actor", "root", stdout=StringIO())
        booker = create_account(username="only-booker")
        memberships.add_membership(actor=SETUP, profile=booker.profile, organisation_unit=self.finance,
                                   membership_type=MembershipType.objects.get(code="primary"), start_date=self.since)
        self.grant(booker, Role.objects.get(code="hall-booker"), "SUBTREE", organisation_unit=self.college)
        with self.assertRaisesMessage(PermissionDenied, "مقدّم الطلبات"):  # بلا «مقدّم الطلبات»: رفض يشرح الناقص
            self.book(account=booker)
        # «مقدّم الطلبات» كما تطبّقه الواجهة (workflow.start وact وview بنطاق ذاتي) يكفي معه.
        self.grant(booker, self.role("bundle-requester", ["workflow.start", "workflow.act", "workflow.view"]), "SELF")
        row, _instance = self.book(account=booker)
        self.assertEqual(row.status, HallBooking.Status.PENDING)

    def test_a_member_without_the_booker_role_is_told_why(self):
        from apps.organisation import memberships
        from apps.organisation.models import MembershipType

        self.make_world()
        memberships.add_membership(actor=SETUP, profile=self.colleague.profile, organisation_unit=self.finance,
                                   membership_type=MembershipType.objects.get(code="primary"), start_date=self.since)
        with self.assertRaisesMessage(PermissionDenied, "halls.book_hall"):
            self.book(account=self.colleague)


class RoutingTests(HallsWorld, TestCase):
    """مسارات مرنة: مسؤول القاعة المحجوزة، ومنصب من نوع معيّن في وحدة الحاجز (مثل المقرر)، ومسار للتدريسيين."""

    def setUp(self):
        from apps.organisation import services as organisation_services
        from apps.organisation.models import PositionKind
        from apps.organisation.tests import seated

        self.make_world()
        # مسؤول القاعة: منصب في «التقنيات» يشغله superior (يملك workflow.act على الكلية كلها).
        self.manager = organisation_services.create_position(code="hall-101-manager", name_en="Hall 101 manager", unit=self.it)
        seated(actor=SETUP, profile=self.superior.profile, position=self.manager, start_date=self.since)
        # مقرر «المالية»: منصب من نوع «مقرر قسم» يشغله colleague (يملك workflow.act على المالية).
        self.rapporteur_kind = PositionKind.objects.create(code="rapporteur", name_en="Rapporteur", name_ar="مقرر قسم")
        self.rapporteur = organisation_services.create_position(code="finance-rapporteur", name_en="Finance rapporteur",
                                                                unit=self.finance, kind=self.rapporteur_kind)
        seated(actor=SETUP, profile=self.colleague.profile, position=self.rapporteur, start_date=self.since)

    def route(self, code, *seats):
        """مسار: تقديم ← خطوات الموافقة بالترتيب ← مؤكد/مرفوض/مسحوب، وينشر."""
        flow = definition(code=code, subject_type=HALL_BOOKING.key)
        current = step(flow, "submitted", StepType.START)
        approved, rejected, withdrawn = (step(flow, name, StepType.END) for name in ("approved", "rejected", "withdrawn"))
        transition(current, withdrawn, A.CANCEL)
        action = A.SUBMIT
        for name, extra in seats:
            nxt = step(flow, name, StepType.APPROVAL, **extra)
            transition(current, nxt, action)
            if current.step_type != StepType.START:
                transition(current, rejected, A.REJECT)
            current, action = nxt, A.APPROVE
        transition(current, approved, A.APPROVE)
        transition(current, rejected, A.REJECT)
        return publish_definition(definition=flow, actor=self.root_user)

    def approve(self, instance, name, account):
        take_action(task=instance.tasks.get(status="OPEN", step__code=name), action=A.APPROVE, actor=account)

    def test_the_hall_manager_step_reaches_whoever_holds_this_halls_manager_seat(self):
        self.route("by-manager", ("manager", {"assignment_strategy": AssignmentStrategy.SUBJECT_POSITION}))
        self.hall.workflow_code, self.hall.manager_position = "by-manager", self.manager
        self.hall.save()
        row, instance = self.book()
        task = instance.tasks.get(status="OPEN", step__code="manager")
        self.assertEqual((task.assigned_position, task.assigned_unit), (self.manager, self.it))
        with self.assertRaises(PermissionDenied):  # رئيس المالية ليس مسؤول هذه القاعة
            take_action(task=task, action=A.APPROVE, actor=self.head)
        self.approve(instance, "manager", self.superior)
        row.refresh_from_db()
        self.assertEqual(row.status, HallBooking.Status.APPROVED)

    def test_a_hall_without_a_manager_on_a_manager_route_refuses_the_booking_and_writes_nothing(self):
        self.route("by-manager", ("manager", {"assignment_strategy": AssignmentStrategy.SUBJECT_POSITION}))
        self.hall.workflow_code = "by-manager"
        self.hall.save()
        with self.assertRaises(ValidationError):
            self.book()
        self.assertFalse(HallBooking.objects.exists())

    def test_rapporteur_then_hall_manager(self):
        self.route("rapporteur-then-manager",
                  ("rapporteur", {"assignment_strategy": AssignmentStrategy.SUBJECT_UNIT_KIND,
                                  "position_kind": self.rapporteur_kind}),
                  ("manager", {"assignment_strategy": AssignmentStrategy.SUBJECT_POSITION}))
        self.hall.workflow_code, self.hall.manager_position = "rapporteur-then-manager", self.manager
        self.hall.save()
        row, instance = self.book()
        self.assertEqual(instance.tasks.get(status="OPEN").assigned_position, self.rapporteur)
        self.approve(instance, "rapporteur", self.colleague)
        self.approve(instance, "manager", self.superior)
        row.refresh_from_db()
        self.assertEqual(row.status, HallBooking.Status.APPROVED)

    def test_a_unit_without_a_position_of_the_kind_refuses_the_booking(self):
        self.rapporteur.is_active = False
        self.rapporteur.save()
        self.route("by-rapporteur", ("rapporteur", {"assignment_strategy": AssignmentStrategy.SUBJECT_UNIT_KIND,
                                                   "position_kind": self.rapporteur_kind}))
        self.hall.workflow_code = "by-rapporteur"
        self.hall.save()
        with self.assertRaises(ValidationError):
            self.book()

    def test_teaching_staff_take_the_halls_teaching_route_and_others_its_general_route(self):
        from apps.accounts.models import UserType

        self.route("teaching", ("manager", {"assignment_strategy": AssignmentStrategy.SUBJECT_POSITION}))
        self.hall.teaching_workflow_code, self.hall.manager_position = "teaching", self.manager
        self.hall.save()
        _row, instance = self.book()
        self.assertEqual(instance.workflow_code, "hall-booking")
        teaching, _ = UserType.objects.get_or_create(code="teaching_staff", defaults={"name": "تدريسي"})
        self.employee.user_types.add(teaching)
        self.employee = type(self.employee).objects.get(pk=self.employee.pk)  # بلا ذاكرة «تدريسي؟» القديمة
        _row, instance = self.book(start=T(11), end=T(12))
        self.assertEqual(instance.workflow_code, "teaching")

    def test_a_kind_step_names_its_kind_and_only_it_does(self):
        from apps.workflow.models import WorkflowStep

        flow = definition(code="draft-kinds", subject_type=HALL_BOOKING.key)
        with self.assertRaises(ValidationError):
            WorkflowStep(definition=flow, code="k", name_en="k", assignment_strategy=AssignmentStrategy.SUBJECT_UNIT_KIND).full_clean()
        with self.assertRaises(ValidationError):
            WorkflowStep(definition=flow, code="m", name_en="m", assignment_strategy=AssignmentStrategy.SUBJECT_POSITION,
                         position_kind=self.rapporteur_kind).full_clean()

    def test_a_subject_that_names_no_position_cannot_publish_a_hall_manager_step(self):
        from apps.requests.workflow_subject import REQUEST

        flow = definition(code="request-by-manager", subject_type=REQUEST.key)
        start = step(flow, "submitted", StepType.START)
        manager = step(flow, "manager", StepType.APPROVAL, assignment_strategy=AssignmentStrategy.SUBJECT_POSITION)
        done = step(flow, "done", StepType.END)
        transition(start, manager, A.SUBMIT)
        transition(manager, done, A.APPROVE)
        with self.assertRaises(ValidationError):
            publish_definition(definition=flow, actor=self.root_user)

    def test_the_hall_form_saves_the_manager_and_the_teaching_route(self):
        self.route("teaching", ("manager", {"assignment_strategy": AssignmentStrategy.SUBJECT_POSITION}))
        client = APIClient()
        client.force_authenticate(self.superior)
        response = client.patch(f"/api/halls/{self.hall.pk}/", {"manager_position": self.manager.pk,
                                                                "teaching_workflow_code": "teaching"}, format="json")
        self.assertEqual(response.status_code, 200, response.content)
        self.assertEqual(response.data["manager_position"]["id"], self.manager.pk)
        response = client.patch(f"/api/halls/{self.hall.pk}/", {"teaching_workflow_code": "nothing"}, format="json")
        self.assertEqual(response.status_code, 400)
