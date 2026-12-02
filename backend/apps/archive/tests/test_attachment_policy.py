import io
import threading
import uuid
from unittest import mock

from django.contrib.admin.sites import AdminSite
from django.core.exceptions import PermissionDenied, ValidationError
from django.db import IntegrityError, transaction
from django.http.multipartparser import MultiPartParser
from django.test import RequestFactory, TestCase, TransactionTestCase

from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.models import Permission
from apps.organisation.tests import RaceWorker

from .. import codes
from ..admin import AttachmentPolicyAdmin
from ..models import ArchiveFile, AttachmentPolicy
from ..services import files, letters, settings
from ..uploads import ArchiveUploadLimit, limit_archive_uploads
from .test_files import image_bytes, isolate_media, pdf_bytes, stored_files, upload
from .base import SETUP
from .test_letters import LettersFixture

FILE_CODES = (codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.ADD_FILE, codes.REPLACE_FILE)


class PolicyFixture(LettersFixture):
    def make_policy_world(self):
        isolate_media(self, policy=False)
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", *FILE_CODES, at=self.dept)
        self.letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))
        self.admin = self.person("settings.admin", "GLOBAL", codes.MANAGE_SETTINGS)

    def configure(self, **values):
        values = {"max_file_bytes": 1024 * 1024, "max_pages": 10, "accept_images": True, **values}
        return settings.update_attachment_policy(actor=self.admin, **values)

    def add(self, content=None, name="a.pdf"):
        return files.add_file(actor=self.clerk, letter=self.letter, upload=upload(name, content),
                              upload_id=uuid.uuid4())


class EnforcementTests(PolicyFixture, TestCase):
    def setUp(self):
        self.make_policy_world()

    # --- غياب السياسة ---
    def test_without_a_policy_uploads_are_refused_before_any_processing(self):
        with mock.patch("apps.archive.services.files.inspect") as inspect, self.assertRaises(ValidationError) as caught:
            self.add()
        self.assertEqual(caught.exception.message_dict["file"], [settings.NOT_CONFIGURED])
        inspect.assert_not_called()
        self.assertEqual((ArchiveFile.objects.count(), stored_files()), (0, []))

    def test_an_invalid_stored_policy_counts_as_missing(self):
        broken = AttachmentPolicy(key="default", max_file_bytes=None, max_pages=5)
        with mock.patch.object(AttachmentPolicy.objects, "filter") as query:
            query.return_value.first.return_value = broken
            with self.assertRaises(settings.PolicyNotConfigured):
                settings.effective_attachment_policy()

    # --- الحدود ---
    def test_the_size_limit_is_checked_before_reading_the_file(self):
        content = pdf_bytes(pages=2)
        self.configure(max_file_bytes=len(content) - 1)
        with mock.patch("apps.archive.services.files.inspect") as inspect, self.assertRaises(ValidationError):
            self.add(content)
        inspect.assert_not_called()
        self.configure(max_file_bytes=len(content))
        self.assertEqual(self.add(content).size, len(content))

    def test_the_page_limit_applies_to_pdf_and_images_count_as_one_page(self):
        self.configure(max_pages=2)
        with self.assertRaises(ValidationError):
            self.add(pdf_bytes(pages=3))
        self.assertEqual(self.add(pdf_bytes(pages=2)).page_count, 2)
        self.configure(max_pages=1)
        self.assertEqual(self.add(image_bytes("PNG"), name="scan.png").page_count, 1)
        self.assertEqual(self.add(image_bytes("JPEG"), name="scan.jpg").page_count, 1)

    def test_images_can_be_switched_off(self):
        self.configure(accept_images=False)
        with self.assertRaises(ValidationError):
            self.add(image_bytes(), name="scan.png")

    def test_permission_is_checked_before_the_file_is_processed(self):
        self.configure()
        reader = self.person("reader", "UNIT", codes.VIEW_LETTER, at=self.dept)
        with mock.patch("apps.archive.services.files.inspect") as inspect, self.assertRaises(PermissionDenied):
            files.add_file(actor=reader, letter=self.letter, upload=upload(), upload_id=uuid.uuid4())
        inspect.assert_not_called()
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, changes__code=codes.ADD_FILE,
                                                actor=reader).exists())

    def test_replacement_follows_the_same_policy(self):
        self.configure(max_pages=3)
        record = self.add()
        with self.assertRaises(ValidationError):
            files.replace_file(actor=self.clerk, attachment=record, upload=upload("c.pdf", pdf_bytes(4)),
                               upload_id=uuid.uuid4(), reason="تصحيح")
        record.refresh_from_db()
        self.assertTrue(record.is_current)


class ManagementTests(PolicyFixture, TestCase):
    def setUp(self):
        self.make_policy_world()

    # --- الإدارة والتدقيق ---
    def test_saving_needs_manage_settings_and_is_refused_and_recorded_otherwise(self):
        with self.assertRaises(PermissionDenied):
            settings.update_attachment_policy(actor=self.clerk, max_file_bytes=10, max_pages=1)
        self.assertFalse(AttachmentPolicy.objects.exists())
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION,
                                                changes__code=codes.MANAGE_SETTINGS).exists())

    def test_an_inactive_code_refuses_even_a_superuser(self):
        authorization_services.set_permission_active(actor=SETUP, permission=Permission.objects.get(
            code=codes.MANAGE_SETTINGS), is_active=False)
        with self.assertRaises(PermissionDenied):
            settings.update_attachment_policy(actor=self.root, max_file_bytes=10, max_pages=1)

    def test_values_must_be_positive_whole_numbers(self):
        for field, bad in (("max_file_bytes", 0), ("max_file_bytes", -1), ("max_file_bytes", None),
                           ("max_file_bytes", True), ("max_file_bytes", "5"), ("max_pages", 0), ("max_pages", 1.5)):
            values = {"max_file_bytes": 10, "max_pages": 1, field: bad}
            with self.subTest(field=field, bad=bad), self.assertRaises(ValidationError) as caught:
                settings.update_attachment_policy(actor=self.admin, **values)
            self.assertIn(field, caught.exception.message_dict)
        with self.assertRaises(ValidationError):
            settings.update_attachment_policy(actor=self.admin, max_file_bytes=10, max_pages=1, accept_images="yes")
        self.assertFalse(AttachmentPolicy.objects.exists())

    def test_create_then_update_is_audited_with_only_the_changes(self):
        self.configure(max_file_bytes=100, max_pages=5)
        self.configure(max_file_bytes=200, max_pages=5)
        self.configure(max_file_bytes=200, max_pages=5)
        entries = list(AuditLog.objects.filter(changes__event="attachment_policy_saved").order_by("pk"))
        self.assertEqual([entry.action for entry in entries], [AuditLog.Action.CREATE, AuditLog.Action.UPDATE])
        self.assertEqual(entries[1].changes["changed"], {"max_file_bytes": {"old": 100, "new": 200}})
        self.assertEqual(AttachmentPolicy.objects.get().max_file_bytes, 200)

    # --- السجل الواحد ---
    def test_the_database_holds_a_single_policy(self):
        self.configure()
        for key in ("default", "second"):
            with self.subTest(key=key), self.assertRaises(IntegrityError), transaction.atomic():
                AttachmentPolicy.objects.create(key=key, max_file_bytes=1, max_pages=1)
        with self.assertRaises(IntegrityError), transaction.atomic():
            AttachmentPolicy.objects.filter(key="default").update(max_pages=0)

    # --- لوحة الإدارة ---
    def test_the_admin_saves_through_the_service(self):
        model_admin = AttachmentPolicyAdmin(AttachmentPolicy, AdminSite())
        request = RequestFactory().post("/admin/")
        request.user = self.root
        self.assertTrue(model_admin.has_add_permission(request))
        self.assertFalse(model_admin.has_delete_permission(request))
        model_admin.save_model(request, AttachmentPolicy(max_file_bytes=300, max_pages=3), None, False)
        self.assertEqual((AttachmentPolicy.objects.get().max_file_bytes,
                          AuditLog.objects.filter(changes__event="attachment_policy_saved", actor=self.root).count()),
                         (300, 1))
        model_admin.save_model(request, AttachmentPolicy(max_file_bytes=400, max_pages=3), None, False)
        self.assertEqual(list(AttachmentPolicy.objects.values_list("max_file_bytes", flat=True)), [400])
        request.user = self.clerk
        with self.assertRaises(PermissionDenied):
            model_admin.save_model(request, AttachmentPolicy(max_file_bytes=1, max_pages=1), None, True)


class UploadHandlerTests(PolicyFixture, TestCase):
    def setUp(self):
        self.make_policy_world()

    def parse(self, content, limit):
        boundary = "BoUnDaRy"
        body = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.pdf\"\r\n"
                f"Content-Type: application/pdf\r\n\r\n").encode() + content + f"\r\n--{boundary}--\r\n".encode()
        handler = ArchiveUploadLimit(limit)
        meta = {"CONTENT_TYPE": f"multipart/form-data; boundary={boundary}", "CONTENT_LENGTH": str(len(body))}
        parser = MultiPartParser(meta, io.BytesIO(body), [handler, *self.default_handlers()], "utf-8")
        _post, uploaded = parser.parse()
        return handler, uploaded

    def default_handlers(self):
        from django.core.files.uploadhandler import MemoryFileUploadHandler

        return [MemoryFileUploadHandler()]

    # --- الحد أثناء الاستقبال ---
    def test_the_handler_stops_a_file_over_the_limit(self):
        handler, uploaded = self.parse(b"x" * 5000, limit=1000)
        self.assertTrue(handler.exceeded)
        self.assertNotIn("file", uploaded)

    def test_the_handler_passes_a_file_within_the_limit(self):
        handler, uploaded = self.parse(b"x" * 500, limit=1000)
        self.assertFalse(handler.exceeded)
        self.assertEqual(uploaded["file"].size, 500)

    def test_attaching_the_handler_needs_a_configured_policy(self):
        request = RequestFactory().post("/")
        with self.assertRaises(settings.PolicyNotConfigured):
            limit_archive_uploads(request)
        self.configure(max_file_bytes=777)
        handler = limit_archive_uploads(request)
        self.assertIs(request.upload_handlers[0], handler)
        self.assertEqual(handler.max_bytes, 777)


class PolicyRaceTests(PolicyFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_policy_world()

    # --- التزامن ---
    def test_two_admins_creating_at_once_leave_one_policy(self):
        start = threading.Barrier(2)
        values = iter([(100, 2), (200, 3)])
        lock = threading.Lock()

        def work():
            with lock:
                size, pages = next(values)
            start.wait(10)
            return settings.update_attachment_policy(actor=self.admin, max_file_bytes=size, max_pages=pages).pk

        workers = [RaceWorker(f"w{index}", work) for index in range(2)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(30)
        self.assertEqual([worker.error for worker in workers], [None, None])
        self.assertEqual(AttachmentPolicy.objects.count(), 1)
        self.assertEqual(len({worker.result for worker in workers}), 1)
