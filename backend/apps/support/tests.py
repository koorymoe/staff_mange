import io
import tempfile

from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, override_settings
from PIL import Image as PILImage
from rest_framework.test import APIClient

from apps.authorization import services as authorization_services
from apps.notifications.models import NotificationDelivery
from apps.requests.tests import SETUP, RequestsWorld

from . import codes, services
from .models import SupportTicket


def png():
    data = io.BytesIO()
    PILImage.new("RGB", (4, 4), "red").save(data, "PNG")
    return SimpleUploadedFile("shot.png", data.getvalue(), content_type="image/png")


class SupportWorld(RequestsWorld):
    """الموظف بلا أي دور؛ superior في «فريق الدعم» بنطاق الكلية؛ head مطّلع فقط."""

    def make_world(self):
        super().make_world()
        for entry in codes.SUPPORT_CODES:
            self.codes[entry] = authorization_services.create_permission(actor=SETUP, code=entry, name_en=entry)
        self.grant(self.superior, self.role("support-team", [codes.VIEW_TICKET, codes.MANAGE_TICKET]), "GLOBAL")
        self.grant(self.head, self.role("support-viewer", [codes.VIEW_TICKET]), "GLOBAL")

    def submit(self, account=None, **extra):
        values = {"kind": "PROBLEM", "section": "PROFILE", "title": "الزر لا يعمل", "body": "التفاصيل"} | extra
        return services.submit(actor=account or self.employee, **values)


class SupportServiceTests(SupportWorld, TestCase):
    def setUp(self):
        self.make_world()

    def test_any_employee_submits_and_the_ticket_is_his(self):
        with self.captureOnCommitCallbacks(execute=True):
            ticket = self.submit()
        self.assertEqual(ticket.requester, self.employee.profile)
        self.assertEqual(ticket.status, SupportTicket.Status.NEW)
        # فريق الدعم يُشعَر بالبلاغ الجديد، والمطّلع فقط لا
        notified = set(NotificationDelivery.objects.values_list("recipient_id", flat=True))
        self.assertIn(self.superior.pk, notified)
        self.assertNotIn(self.head.pk, notified)

    def test_sections_follow_permissions(self):
        # موظف بلا صلاحيات: يبلّغ عن الأساسيات فقط، لا عن المخزن أو القاعات
        allowed = services.allowed_sections(self.employee)
        self.assertIn("PROFILE", allowed)
        self.assertNotIn("INVENTORY", allowed)
        self.assertNotIn("HALLS", allowed)
        with self.assertRaises(ValidationError):
            self.submit(section="INVENTORY")
        # فريق الدعم ما عنده صلاحيات مخزن أيضاً، فما يظهر له
        self.assertNotIn("INVENTORY", services.allowed_sections(self.superior))

    def test_missing_fields_are_refused(self):
        with self.assertRaises(ValidationError):
            self.submit(title=" ", kind="X")

    def test_who_sees_and_who_manages(self):
        ticket = self.submit()
        self.assertTrue(services.can_view(self.employee, ticket))
        self.assertTrue(services.can_view(self.superior, ticket))
        self.assertTrue(services.can_view(self.head, ticket))
        self.assertFalse(services.can_view(self.outsider, ticket))
        self.assertTrue(services.can_manage(self.superior, ticket))
        self.assertFalse(services.can_manage(self.head, ticket))

    def test_team_reply_moves_it_in_progress_and_tells_the_requester(self):
        ticket = self.submit()
        with self.captureOnCommitCallbacks(execute=True):
            services.reply(actor=self.superior, ticket=ticket, body="نعمل عليه")
        ticket.refresh_from_db()
        self.assertEqual(ticket.status, SupportTicket.Status.IN_PROGRESS)
        self.assertTrue(NotificationDelivery.objects.filter(recipient=self.employee).exists())
        services.reply(actor=self.superior, ticket=ticket, status_to="RESOLVED")
        ticket.refresh_from_db()
        self.assertEqual(ticket.status, SupportTicket.Status.RESOLVED)

    def test_requester_replies_but_cannot_change_status_and_others_cannot_reply(self):
        ticket = self.submit()
        services.reply(actor=self.employee, ticket=ticket, body="إضافة")
        with self.assertRaises(PermissionDenied):
            services.reply(actor=self.employee, ticket=ticket, status_to="CLOSED")
        with self.assertRaises(PermissionDenied):
            services.reply(actor=self.head, ticket=ticket, body="رد")


@override_settings(MEDIA_ROOT=tempfile.mkdtemp())
class SupportApiTests(SupportWorld, TestCase):
    def setUp(self):
        self.make_world()
        self.client = APIClient()

    def as_(self, account):
        self.client.force_authenticate(account)
        return self.client

    def test_submit_with_screenshot_then_team_lists_oldest_first(self):
        api = self.as_(self.employee)
        first = api.post("/api/support/", {"kind": "PROBLEM", "section": "PROFILE", "title": "أ", "body": "ب", "images": [png()]},
                         format="multipart")
        self.assertEqual(first.status_code, 201, first.content)
        api.post("/api/support/", {"kind": "SUGGESTION", "section": "OTHER", "title": "ج", "body": "د"}, format="multipart")
        self.assertEqual(len(api.get("/api/support/").json()), 2)
        self.assertEqual(api.get("/api/support/?scope=all").status_code, 403)
        rows = self.as_(self.superior).get("/api/support/?scope=all").json()
        self.assertEqual([row["title"] for row in rows], ["أ", "ج"])
        detail = self.as_(self.superior).get(f"/api/support/{first.json()['id']}/").json()
        self.assertTrue(detail["can_manage"])
        self.assertEqual(self.client.get(detail["images"][0]).status_code, 200)

    def test_outsider_cannot_open_someone_elses_ticket(self):
        ticket = self.submit()
        self.assertEqual(self.as_(self.outsider).get(f"/api/support/{ticket.pk}/").status_code, 404)
        self.assertEqual(self.as_(self.outsider).post(f"/api/support/{ticket.pk}/replies/", {"body": "x"}).status_code, 404)

    def test_options_tell_the_page_what_to_show(self):
        self.assertFalse(self.as_(self.employee).get("/api/support/options/").json()["can_view_all"])
        options = self.as_(self.superior).get("/api/support/options/").json()
        self.assertTrue(options["can_manage"])
        self.assertEqual(len(options["kinds"]), 4)
