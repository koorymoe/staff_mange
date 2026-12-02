import datetime
import json
import tempfile
import threading
import time
from datetime import timedelta
from unittest import mock

from django.core import mail
from django.core.cache import cache
from django.core.files.uploadedfile import SimpleUploadedFile
from django.db import connection
from django.test import TestCase, TransactionTestCase, override_settings
from django.utils import timezone
from rest_framework.test import APIClient

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.notifications import services
from apps.notifications.models import Notification, NotificationDelivery
from apps.organisation.tests import unit
from apps.organisation.tests_assignments import SETUP, AssignmentFixture

D = datetime.date
BASE = "/api/notifications/"


class NotificationFixture(AssignmentFixture, TestCase):

    # --- بناء الهيكل ---
    def setUp(self):
        cache.clear()
        self.make_structure()
        self.dept = unit(self.version, self.unit_type, "dept", "Department", "القسم", self.college)
        self.faculty = unit(self.version, self.unit_type, "faculty", "Faculty", "كلية أخرى", self.root)
        self.codes = {
            code: authorization_services.create_permission(actor=SETUP, code=code, name_en=code)
            for code in (services.SEND, services.REPORT, services.WITHDRAW)
        }
        self.sender = self.omar.user
        self.far = create_account(username="far", email="far@example.com").profile
        self.student = create_account(
            username="student", user_types=[UserType.objects.get(code="student")], student_number="S-1")
        # بيانات تجهيز: انتماء كل مكلَّف إلى وحدة تكليفه قبل التكليف (الاستهداف هنا بالتكليفات، لا بالانتماءات).
        self.seat_members(self.sara, units=(self.dept,))
        self.seat_members(self.far, units=(self.faculty,))
        self.assign(self.ali, self.dean, D(2026, 1, 1))
        self.assign(self.sara, self.secretary, D(2026, 1, 1), unit_=self.dept)
        self.assign(self.far, self.secretary, D(2026, 1, 1), unit_=self.faculty)
        self.ali.user.email = "ali@example.com"
        self.ali.user.save()
        self.roles = 0

    def grant(self, code, scope_type, profile=None, **anchor):
        self.roles += 1
        role = authorization_services.create_role(actor=SETUP, code=f"notify-{self.roles}", name_en="Notify")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes[code])
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=profile or self.omar, role=role, scope=scope)

    def client_for(self, user):
        client = APIClient()
        client.force_authenticate(user)
        return client

    def compose(self, audiences, **extra):
        return {"title": "اجتماع مجلس الكلية", "body": "يعقد الاجتماع يوم الأحد.", "audiences": audiences, **extra}

    def send(self, audiences, user=None, **extra):
        return self.client_for(user or self.sender).post(f"{BASE}sent/", self.compose(audiences, **extra), format="json")

    def recipients(self, notification_id):
        return set(NotificationDelivery.objects.filter(notification_id=notification_id)
                   .values_list("recipient__username", flat=True))


class TargetingTests(NotificationFixture):

    # --- الاستهداف ضمن النطاق ---
    def test_a_college_sender_reaches_the_college_and_its_departments_only(self):
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)
        response = self.send([{"kind": "UNIT", "id": str(self.college.pk)}])
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(self.recipients(response.data["id"]), {"ali", "sara"})
        self.assertEqual(response.data["total"], 2)

    def test_without_descendants_only_the_unit_itself(self):
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)
        response = self.send([{"kind": "UNIT", "id": str(self.college.pk), "include_descendants": False}])
        self.assertEqual(self.recipients(response.data["id"]), {"ali"})

    def test_a_unit_outside_the_scope_is_refused_and_recorded(self):
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)
        self.assertEqual(self.send([{"kind": "UNIT", "id": str(self.faculty.pk)}]).status_code, 403)
        self.assertEqual(Notification.objects.count(), 0)
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION,
                                                changes__code=services.SEND).exists())

    def test_a_unit_grant_cannot_spill_into_child_units(self):
        self.grant(services.SEND, "UNIT", organisation_unit=self.college)
        self.assertEqual(self.send([{"kind": "UNIT", "id": str(self.college.pk)}]).status_code, 403)
        ok = self.send([{"kind": "UNIT", "id": str(self.college.pk), "include_descendants": False}])
        self.assertEqual(ok.status_code, 201)

    def test_specific_people_inside_the_scope_only(self):
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)
        ok = self.send([{"kind": "USER", "id": str(self.sara.user.pk)}])
        self.assertEqual(self.recipients(ok.data["id"]), {"sara"})
        self.assertEqual(self.send([{"kind": "USER", "id": str(self.far.user.pk)}]).status_code, 403)

    def test_everyone_and_user_types_need_an_unscoped_grant(self):
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)
        self.assertEqual(self.send([{"kind": "ALL"}]).status_code, 403)
        self.assertEqual(self.send([{"kind": "USER_TYPE", "id": "student"}]).status_code, 403)
        self.grant(services.SEND, "GLOBAL")
        everyone = self.send([{"kind": "ALL"}])
        self.assertEqual(self.recipients(everyone.data["id"]), {"root", "ali", "sara", "far", "student"})
        students = self.send([{"kind": "USER_TYPE", "id": "student"}])
        self.assertEqual(self.recipients(students.data["id"]), {"student"})

    def test_a_position_audience_reaches_its_holders(self):
        self.grant(services.SEND, "GLOBAL")
        response = self.send([{"kind": "POSITION", "id": str(self.secretary.pk)}])
        self.assertEqual(self.recipients(response.data["id"]), {"sara", "far"})

    def test_mixed_audiences_are_deduplicated(self):
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)
        response = self.send([{"kind": "UNIT", "id": str(self.dept.pk)}, {"kind": "USER", "id": str(self.sara.user.pk)}])
        self.assertEqual(response.data["total"], 1)

    def test_no_grant_no_sending_and_the_missing_code_refuses_a_superuser(self):
        self.assertEqual(self.send([{"kind": "ALL"}]).status_code, 403)
        self.codes[services.SEND].delete()
        self.assertEqual(self.send([{"kind": "ALL"}], user=self.root_user).status_code, 403)

    def test_preview_counts_without_creating_anything(self):
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)
        client = self.client_for(self.sender)
        response = client.post(f"{BASE}audience/preview/", {"audiences": [{"kind": "UNIT", "id": str(self.college.pk)}]},
                               format="json")
        self.assertEqual(response.data, {"recipients": 2})
        self.assertEqual(Notification.objects.count(), 0)

    def test_audience_options_follow_the_scope(self):
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)
        client = self.client_for(self.sender)
        options = client.get(f"{BASE}audience/").data
        self.assertFalse(options["can_target_everyone"])
        self.assertEqual({row["id"] for row in options["units"]}, {self.college.pk, self.dept.pk})
        self.assertEqual(options["user_types"], [])
        self.assertEqual({row["username"] for row in client.get(f"{BASE}audience/users/").data}, {"ali", "sara"})
        self.assertEqual(self.client_for(self.far.user).get(f"{BASE}audience/").data, {"can_send": False})

    def test_sender_title_must_be_one_of_their_positions(self):
        self.grant(services.SEND, "GLOBAL", profile=self.ali)
        titles = services.sender_titles(self.ali.user)
        self.assertEqual(len(titles), 1)
        ok = self.send([{"kind": "UNIT", "id": str(self.dept.pk)}], user=self.ali.user, sender_title=titles[0])
        self.assertEqual(ok.data["sender_title"], titles[0])
        bad = self.send([{"kind": "UNIT", "id": str(self.dept.pk)}], user=self.ali.user, sender_title="رئيس الجامعة")
        self.assertEqual(bad.status_code, 400)


class InboxTests(NotificationFixture):

    def setUp(self):
        super().setUp()
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)

    # --- صندوق الوارد ---
    def test_inbox_read_acknowledge_and_summary(self):
        sent = self.send([{"kind": "UNIT", "id": str(self.college.pk)}], requires_acknowledgement=True,
                         priority="URGENT")
        client = self.client_for(self.sara.user)
        summary = client.get(f"{BASE}inbox/summary/").data
        self.assertEqual((summary["unread"], summary["pending_acknowledgement"]), (1, 1))
        delivery = summary["latest"][0]
        self.assertEqual(delivery["notification"]["priority"], "URGENT")
        client.post(f"{BASE}inbox/{delivery['id']}/read/")
        client.post(f"{BASE}inbox/{delivery['id']}/acknowledge/")
        summary = client.get(f"{BASE}inbox/summary/").data
        self.assertEqual((summary["unread"], summary["pending_acknowledgement"]), (0, 0))
        report = self.client_for(self.sender).get(f"{BASE}sent/{sent.data['id']}/").data
        self.assertEqual((report["total"], report["read"], report["acknowledged"]), (2, 1, 1))

    def test_nobody_reads_someone_elses_delivery(self):
        self.send([{"kind": "UNIT", "id": str(self.college.pk)}])
        theirs = NotificationDelivery.objects.get(recipient=self.sara.user)
        self.assertEqual(self.client_for(self.ali.user).post(f"{BASE}inbox/{theirs.pk}/read/").status_code, 404)

    def test_scheduled_and_expired_are_hidden(self):
        later = timezone.now() + timedelta(days=1)
        self.send([{"kind": "UNIT", "id": str(self.college.pk)}], publish_at=later.isoformat())
        self.assertEqual(self.client_for(self.sara.user).get(f"{BASE}inbox/").data["count"], 0)
        Notification.objects.update(publish_at=timezone.now() - timedelta(days=2),
                                    expires_at=timezone.now() - timedelta(days=1))
        self.assertEqual(self.client_for(self.sara.user).get(f"{BASE}inbox/").data["count"], 0)

    def test_withdrawal_removes_it_from_inboxes(self):
        sent = self.send([{"kind": "UNIT", "id": str(self.college.pk)}])
        client = self.client_for(self.sender)
        self.assertEqual(client.post(f"{BASE}sent/{sent.data['id']}/withdraw/").status_code, 200)
        self.assertEqual(client.post(f"{BASE}sent/{sent.data['id']}/withdraw/").status_code, 400)
        self.assertEqual(self.client_for(self.sara.user).get(f"{BASE}inbox/").data["count"], 0)

    def test_others_see_only_their_own_sent_unless_granted_the_report(self):
        sent = self.send([{"kind": "UNIT", "id": str(self.college.pk)}])
        other = self.client_for(self.ali.user)
        self.assertEqual(other.get(f"{BASE}sent/").data["count"], 0)
        self.assertEqual(other.post(f"{BASE}sent/{sent.data['id']}/withdraw/").status_code, 404)
        self.grant(services.REPORT, "GLOBAL", profile=self.ali)
        self.assertEqual(other.get(f"{BASE}sent/").data["count"], 1)
        self.assertEqual(other.get(f"{BASE}sent/{sent.data['id']}/recipients/", {"state": "unread"}).data["count"], 2)

    def test_read_all(self):
        self.send([{"kind": "UNIT", "id": str(self.college.pk)}])
        self.send([{"kind": "UNIT", "id": str(self.dept.pk)}])
        client = self.client_for(self.sara.user)
        self.assertEqual(client.post(f"{BASE}inbox/read-all/").data, {"updated": 2})
        self.assertEqual(client.get(f"{BASE}inbox/", {"view": "unread"}).data["count"], 0)


@override_settings(EMAIL_BACKEND="django.core.mail.backends.locmem.EmailBackend")
class EmailTests(NotificationFixture):

    def setUp(self):
        super().setUp()
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)

    # --- البريد الإلكتروني ---
    def test_email_goes_to_those_with_an_address(self):
        with self.captureOnCommitCallbacks(execute=True):
            sent = self.send([{"kind": "UNIT", "id": str(self.college.pk)}], send_email=True)
        self.assertEqual([message.to for message in mail.outbox], [["ali@example.com"]])
        report = self.client_for(self.sender).get(f"{BASE}sent/{sent.data['id']}/").data
        self.assertEqual(report["email"], {"SENT": 1, "NOT_AVAILABLE": 1})

    def test_scheduled_email_waits_for_its_time(self):
        later = timezone.now() + timedelta(hours=2)
        with self.captureOnCommitCallbacks(execute=True):
            self.send([{"kind": "UNIT", "id": str(self.college.pk)}], send_email=True, publish_at=later.isoformat())
        self.assertEqual(len(mail.outbox), 0)
        Notification.objects.update(publish_at=timezone.now())
        self.assertEqual(services.dispatch_due_emails(), 1)
        self.assertEqual(services.dispatch_due_emails(), 0)

    def test_without_email_nothing_is_sent(self):
        with self.captureOnCommitCallbacks(execute=True):
            self.send([{"kind": "UNIT", "id": str(self.college.pk)}])
        self.assertEqual(len(mail.outbox), 0)


@override_settings(MEDIA_ROOT=tempfile.mkdtemp(prefix="notify-media-"))
class AttachmentTests(NotificationFixture):

    def setUp(self):
        super().setUp()
        self.grant(services.SEND, "SUBTREE", organisation_unit=self.college)

    def upload(self, *files):
        payload = json.dumps(self.compose([{"kind": "UNIT", "id": str(self.dept.pk)}]))
        return self.client_for(self.sender).post(f"{BASE}sent/", {"payload": payload, "attachments": list(files)},
                                                 format="multipart")

    # --- المرفقات ---
    def test_a_pdf_letter_reaches_recipients_only(self):
        response = self.upload(SimpleUploadedFile("كتاب رسمي.pdf", b"%PDF-1.4 letter", content_type="application/pdf"))
        self.assertEqual(response.status_code, 201, response.data)
        attachment = response.data["attachments"][0]
        self.assertEqual((attachment["name"], attachment["is_image"]), ("كتاب رسمي.pdf", False))
        path = f"{BASE}attachments/{attachment['id']}/"
        self.assertEqual(self.client_for(self.sara.user).get(path).status_code, 200)
        self.assertEqual(self.client_for(self.sender).get(path).status_code, 200)
        self.assertEqual(self.client_for(self.far.user).get(path).status_code, 404)

    def test_a_fake_pdf_is_refused_and_nothing_is_created(self):
        response = self.upload(SimpleUploadedFile("letter.pdf", b"not a pdf", content_type="application/pdf"))
        self.assertEqual(response.status_code, 400)
        self.assertEqual(Notification.objects.count(), 0)

    def test_an_unsupported_type_is_refused(self):
        response = self.upload(SimpleUploadedFile("run.exe", b"MZ", content_type="application/octet-stream"))
        self.assertEqual(response.status_code, 400)


# --- البريد: إعادة المحاولة، والمجدول، والتزامن ---

def _delivery(*, email="one@example.com", send_email=True, publish_at=None, withdrawn=False):
    sender = create_account(username=f"sender-{NotificationDelivery.objects.count()}-{timezone.now().timestamp()}")
    recipient = create_account(username=f"to-{NotificationDelivery.objects.count()}-{timezone.now().timestamp()}", email=email)
    notification = Notification.objects.create(
        sender=sender, title="اختبار", body="نص", send_email=send_email,
        publish_at=publish_at or timezone.now(), withdrawn_at=timezone.now() if withdrawn else None,
        withdrawn_by=sender if withdrawn else None,
    )
    status = NotificationDelivery.Email.PENDING if send_email else NotificationDelivery.Email.NONE
    return NotificationDelivery.objects.create(notification=notification, recipient=recipient,
                                               email=email if send_email else "", email_status=status)


@override_settings(EMAIL_BACKEND="django.core.mail.backends.locmem.EmailBackend")
class EmailDispatchTests(TestCase):

    def test_retries_stop_at_the_limit_and_failure_is_reported(self):
        delivery = _delivery()
        with mock.patch("django.core.mail.EmailMultiAlternatives.send", side_effect=OSError("down")):
            for _ in range(services.MAX_EMAIL_ATTEMPTS + 2):
                services.dispatch_due_emails()
        delivery.refresh_from_db()
        self.assertEqual((delivery.email_status, delivery.email_attempts, delivery.email_error),
                         (NotificationDelivery.Email.FAILED, services.MAX_EMAIL_ATTEMPTS, "OSError"))
        self.assertEqual(services.email_summary(delivery.notification), {"FAILED": 1})
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.DELIVERY_FAILED).exists())
        self.assertEqual(len(mail.outbox), 0)

    def test_a_failed_attempt_is_retried_on_the_next_run_only(self):
        delivery = _delivery()
        with mock.patch("django.core.mail.EmailMultiAlternatives.send", side_effect=OSError("down")):
            services.dispatch_due_emails()
        delivery.refresh_from_db()
        self.assertEqual((delivery.email_status, delivery.email_attempts), (NotificationDelivery.Email.PENDING, 1))
        self.assertEqual(services.dispatch_due_emails(), 1)
        delivery.refresh_from_db()
        self.assertEqual((delivery.email_status, delivery.email_attempts), (NotificationDelivery.Email.SENT, 2))

    def test_only_due_wanted_and_live_emails_are_sent(self):
        _delivery(email="later@example.com", publish_at=timezone.now() + timedelta(minutes=5))
        _delivery(email="none@example.com", send_email=False)
        _delivery(email="gone@example.com", withdrawn=True)
        due = _delivery(email="due@example.com")
        self.assertEqual(services.dispatch_due_emails(), 1)
        self.assertEqual([message.to for message in mail.outbox], [["due@example.com"]])
        self.assertIn(f"/notifications?open={due.notification_id}", mail.outbox[0].body)
        self.assertEqual(services.dispatch_due_emails(), 0)

    def test_failure_log_names_no_address(self):
        _delivery(email="private@example.com")
        with self.assertLogs("apps.notifications.services", level="WARNING") as logs, \
                mock.patch("django.core.mail.EmailMultiAlternatives.send", side_effect=OSError("private@example.com")):
            services.dispatch_due_emails()
        self.assertNotIn("private@example.com", " ".join(logs.output))


@override_settings(EMAIL_BACKEND="django.core.mail.backends.locmem.EmailBackend")
class EmailRaceTests(TransactionTestCase):

    serialized_rollback = True

    def test_two_runs_at_once_send_each_email_once(self):
        for index in range(3):
            _delivery(email=f"r{index}@example.com")
        calls, lock = [], threading.Lock()

        def slow_send(message, *args, **kwargs):
            with lock:
                calls.append(message.to[0])
            time.sleep(0.2)
            return 1

        start = threading.Barrier(2)
        results = []

        def run():
            start.wait(10)
            try:
                results.append(services.dispatch_due_emails())
            finally:
                connection.close()

        with mock.patch("django.core.mail.EmailMultiAlternatives.send", autospec=True, side_effect=slow_send):
            workers = [threading.Thread(target=run) for _ in range(2)]
            for worker in workers:
                worker.start()
            for worker in workers:
                worker.join(30)
        self.assertEqual(sorted(calls), ["r0@example.com", "r1@example.com", "r2@example.com"])
        self.assertEqual(sum(results), 3)
        self.assertEqual(NotificationDelivery.objects.filter(email_status=NotificationDelivery.Email.SENT).count(), 3)
