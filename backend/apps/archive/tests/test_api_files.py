import threading
import uuid
from unittest import mock

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, TransactionTestCase
from rest_framework.test import APIClient

from apps.audit.models import AuditLog
from apps.organisation.tests import RaceWorker

from .. import codes
from ..models import ArchiveFile, ArchiveLetter, AttachmentPolicy
from ..services import letters
from ..storage import PrivateArchiveStorage
from .test_files import image_bytes, isolate_media, pdf_bytes, stored_files
from .test_letters import LettersFixture

CLERK_CODES = (codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.ADD_FILE, codes.REPLACE_FILE, codes.DOWNLOAD_FILE)


def files_url(letter_id):
    return f"/api/archive/letters/{letter_id}/files/"


def replace_url(file_id):
    return f"/api/archive/files/{file_id}/replace/"


def content_url(file_id):
    return f"/api/archive/files/{file_id}/content/"


class FileApiFixture(LettersFixture):
    def make_file_api_world(self, *, policy=True):
        isolate_media(self, policy=False)
        self.make_letters_world()
        if policy:
            AttachmentPolicy.objects.create(max_file_bytes=20_000, max_pages=5)
        self.clerk = self.person("dept.clerk", "UNIT", *CLERK_CODES, at=self.dept)
        self.letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))

    def client_for(self, user=None):
        client = APIClient()
        client.force_authenticate(user or self.clerk)
        return client

    def send(self, url, content=None, name="letter.pdf", user=None, upload_id=None, **extra):
        body = {"file": SimpleUploadedFile(name, pdf_bytes() if content is None else content),
                "upload_id": str(upload_id or uuid.uuid4()), **extra}
        return self.client_for(user).post(url, body, format="multipart")

    def upload(self, **kwargs):
        return self.send(files_url(self.letter.pk), **kwargs)


class UploadTests(FileApiFixture, TestCase):
    def setUp(self):
        self.make_file_api_world()

    # --- الرفع ضمن الحد وإعادة الإرسال ---
    def test_an_upload_within_the_limit_is_stored_and_a_retry_returns_it(self):
        upload_id = uuid.uuid4()
        first = self.upload(upload_id=upload_id)
        again = self.upload(upload_id=upload_id)
        self.assertEqual((first.status_code, again.status_code), (201, 200), first.data)
        self.assertEqual(first.data["id"], again.data["id"])
        self.assertEqual((ArchiveFile.objects.count(), len(stored_files())), (1, 1))
        self.assertNotIn("archive-private", str(first.data))
        self.assertNotIn("url", first.data)

    # --- الحد أثناء الاستقبال ---
    def test_an_oversized_file_is_413_and_never_reaches_the_service_or_storage(self):
        with mock.patch("apps.archive.services.files.add_file") as service:
            response = self.upload(content=b"%PDF-1.4\n" + b"0" * 50_000)
        self.assertEqual(response.status_code, 413)
        service.assert_not_called()
        self.assertEqual((ArchiveFile.objects.count(), stored_files()), (0, []))

    def test_no_policy_is_409_before_anything_is_read(self):
        AttachmentPolicy.objects.all().delete()
        with mock.patch("apps.archive.services.files.authorize_upload") as authorize:
            response = self.upload()
        self.assertEqual(response.status_code, 409)
        authorize.assert_not_called()

    def test_permission_is_checked_before_the_body_is_parsed(self):
        reader = self.person("reader", "UNIT", codes.VIEW_LETTER, at=self.dept)
        with mock.patch("apps.archive.uploads.ArchiveUploadLimit.receive_data_chunk") as received:
            response = self.upload(user=reader)
        self.assertEqual(response.status_code, 403)
        received.assert_not_called()

    # --- المحتوى ---
    def test_content_rules(self):
        cases = {
            "broken pdf": ("a.pdf", b"%PDF-1.7 broken", 400),
            "encrypted pdf": ("a.pdf", pdf_bytes(password="x"), 400),
            "too many pages": ("a.pdf", pdf_bytes(pages=6), 400),
            "png": ("scan.png", image_bytes("PNG"), 201),
            "jpeg": ("scan.jpg", image_bytes("JPEG", colour="black"), 201),
            "exe": ("a.exe", b"MZ", 400),
        }
        for label, (name, content, expected) in cases.items():
            with self.subTest(label=label):
                self.assertEqual(self.upload(name=name, content=content).status_code, expected)
        policy = AttachmentPolicy.objects.get()
        policy.accept_images = False
        policy.save(update_fields=["accept_images"])
        self.assertEqual(self.upload(name="scan2.png", content=image_bytes("PNG", colour="red")).status_code, 400)

    def test_duplicate_content_is_400(self):
        content = pdf_bytes(pages=2)
        self.assertEqual(self.upload(content=content).status_code, 201)
        self.assertEqual(self.upload(content=content).status_code, 400)

    def test_bad_requests(self):
        client = self.client_for()
        self.assertEqual(client.post(files_url(self.letter.pk), {"upload_id": str(uuid.uuid4())},
                                     format="multipart").status_code, 400)
        self.assertEqual(self.upload(upload_id="not-a-uuid").status_code, 400)
        self.assertEqual(self.upload(extra_field="x").status_code, 400)
        self.assertEqual(client.post(files_url(self.letter.pk), {"upload_id": "x"}, format="json").status_code, 415)

    # --- الوصول ---
    def test_unauthenticated_hidden_and_missing(self):
        anonymous = APIClient()
        self.assertEqual(anonymous.post(files_url(self.letter.pk), {}, format="multipart").status_code, 401)
        self.assertEqual(anonymous.get(files_url(self.letter.pk)).status_code, 401)
        sibling = self.person("sibling", "UNIT", *CLERK_CODES, at=self.other)
        hidden = self.upload(user=sibling)
        missing = self.send(files_url(999999999))
        self.assertEqual((hidden.status_code, missing.status_code), (404, 404))
        self.assertEqual(hidden.content, missing.content)

    def test_listing_current_and_history(self):
        first = self.upload().data
        replaced = self.send(replace_url(first["id"]), content=pdf_bytes(pages=2), reason="تصحيح").data
        client = self.client_for()
        self.assertEqual([row["id"] for row in client.get(files_url(self.letter.pk)).data], [replaced["id"]])
        history = client.get(files_url(self.letter.pk), {"history": "1"}).data
        self.assertEqual([row["id"] for row in history], [first["id"], replaced["id"]])


class ReplaceTests(FileApiFixture, TestCase):
    def setUp(self):
        self.make_file_api_world()
        self.original = self.upload().data["id"]

    # --- الاستبدال ---
    def test_replace_needs_a_reason_and_its_own_code(self):
        self.assertEqual(self.send(replace_url(self.original), content=pdf_bytes(2)).status_code, 400)
        adder = self.person("adder", "UNIT", codes.VIEW_LETTER, codes.ADD_FILE, at=self.dept)
        self.assertEqual(self.send(replace_url(self.original), content=pdf_bytes(2), user=adder,
                                   reason="x").status_code, 403)
        response = self.send(replace_url(self.original), content=pdf_bytes(2), reason="تصحيح")
        self.assertEqual(response.status_code, 201)
        self.assertEqual(response.data["supersedes"], self.original)

    def test_oversized_replacement_is_413(self):
        with mock.patch("apps.archive.services.files.replace_file") as service:
            response = self.send(replace_url(self.original), content=b"%PDF-1.4\n" + b"1" * 50_000, reason="x")
        self.assertEqual(response.status_code, 413)
        service.assert_not_called()

    def test_hidden_and_missing_files_answer_identically(self):
        sibling = self.person("sibling", "UNIT", *CLERK_CODES, at=self.other)
        hidden = self.send(replace_url(self.original), user=sibling, reason="x")
        missing = self.send(replace_url(999999999), reason="x")
        self.assertEqual((hidden.status_code, missing.status_code), (404, 404))
        self.assertEqual(hidden.content, missing.content)

    def test_an_archived_letter_refuses_replacement(self):
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(
            state="ARCHIVED", archived_at=self.letter.registered_at, archived_by=self.clerk,
            archived_from_state="REGISTERED")
        self.assertEqual(self.send(replace_url(self.original), content=pdf_bytes(2), reason="x").status_code, 400)


class DownloadTests(FileApiFixture, TestCase):
    def setUp(self):
        self.make_file_api_world()
        self.file_id = self.upload(name='بيان "خاص"; x.pdf').data["id"]

    def download(self, user=None, file_id=None):
        return self.client_for(user).get(content_url(file_id or self.file_id))

    # --- التنزيل الخاص ---
    def test_download_returns_the_exact_bytes_with_safe_headers(self):
        response = self.download()
        self.assertEqual(response.status_code, 200)
        body = b"".join(response.streaming_content)
        record = ArchiveFile.objects.get(pk=self.file_id)
        with record.file.open("rb") as handle:
            self.assertEqual(body, handle.read())
        self.assertEqual(response["Content-Type"], "application/pdf")
        self.assertEqual(response["Cache-Control"], "private, no-store")
        self.assertEqual(response["X-Content-Type-Options"], "nosniff")
        disposition = response["Content-Disposition"]
        self.assertTrue(disposition.startswith("attachment;"))
        self.assertNotIn("\r", disposition)
        self.assertNotIn("\n", disposition)
        self.assertNotIn(record.file.name, disposition)
        self.assertEqual(AuditLog.objects.filter(changes__event="file_downloaded").count(), 1)

    def test_download_needs_its_code_scope_and_level(self):
        viewer = self.person("viewer", "UNIT", codes.VIEW_LETTER, at=self.dept)
        self.assertEqual(self.download(user=viewer).status_code, 403)
        sibling = self.person("sibling", "UNIT", *CLERK_CODES, at=self.other)
        hidden, missing = self.download(user=sibling), self.download(file_id=999999999)
        self.assertEqual((hidden.status_code, missing.status_code), (404, 404))
        self.assertEqual(hidden.content, missing.content)
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["secret"])
        self.assertEqual(self.download().status_code, 404)
        self.assertEqual(APIClient().get(content_url(self.file_id)).status_code, 401)

    def test_old_versions_are_downloadable_with_the_same_rules(self):
        self.send(replace_url(self.file_id), content=pdf_bytes(2), reason="تصحيح")
        self.assertEqual(self.download().status_code, 200)
        viewer = self.person("viewer", "UNIT", codes.VIEW_LETTER, at=self.dept)
        self.assertEqual(self.download(user=viewer).status_code, 403)

    def test_a_missing_stored_file_is_410(self):
        record = ArchiveFile.objects.get(pk=self.file_id)
        PrivateArchiveStorage().delete(record.file.name)
        response = self.download()
        self.assertEqual(response.status_code, 410)
        self.assertNotIn(record.file.name, str(response.data))

    def test_a_failing_audit_closes_the_file(self):
        opened = []
        original_open = PrivateArchiveStorage.open

        def tracking_open(storage, name, mode="rb"):
            handle = original_open(storage, name, mode)
            opened.append(handle)
            return handle

        client = self.client_for()
        client.raise_request_exception = True
        with mock.patch.object(PrivateArchiveStorage, "open", tracking_open), \
                mock.patch("apps.archive.services.files.record_event", side_effect=RuntimeError("audit down")), \
                self.assertRaises(RuntimeError):
            client.get(content_url(self.file_id))
        self.assertTrue(opened and opened[0].closed)

    def test_no_public_route_serves_archive_storage(self):
        record = ArchiveFile.objects.get(pk=self.file_id)
        for path in (f"/media/archive-private/{record.file.name}", f"/archive-private/{record.file.name}"):
            with self.subTest(path=path):
                self.assertEqual(self.client_for().get(path).status_code, 404)


class FileApiRaceTests(FileApiFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_file_api_world()

    # --- الاستبدال المتزامن عبر HTTP ---
    def test_two_replacements_at_once_leave_one_current_file(self):
        original = self.upload().data["id"]
        start = threading.Barrier(2)
        contents = iter([pdf_bytes(2), pdf_bytes(3)])
        lock = threading.Lock()

        def work():
            with lock:
                content = next(contents)
            start.wait(10)
            return self.send(replace_url(original), content=content, reason="تصحيح").status_code

        workers = [RaceWorker(f"w{index}", work) for index in range(2)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(30)
        self.assertEqual([worker.error for worker in workers], [None, None])
        self.assertEqual(sorted(worker.result for worker in workers), [201, 400])
        self.assertEqual(ArchiveFile.objects.filter(letter=self.letter, is_current=True).count(), 1)
        self.assertEqual(len(stored_files()), ArchiveFile.objects.count())

    # --- نفس upload_id في نفس اللحظة عبر HTTP ---
    def test_the_same_upload_id_at_once_stores_one_record_and_one_file(self):
        upload_id = uuid.uuid4()
        start = threading.Barrier(3)

        def work():
            start.wait(10)
            response = self.upload(upload_id=upload_id)
            return response.status_code, response.data.get("id")

        workers = [RaceWorker(f"u{index}", work) for index in range(3)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(30)
        self.assertEqual([worker.error for worker in workers], [None, None, None])
        statuses = [worker.result[0] for worker in workers]
        self.assertTrue(set(statuses) <= {200, 201}, statuses)
        self.assertEqual(len({worker.result[1] for worker in workers}), 1)
        record = ArchiveFile.objects.get()
        self.assertEqual(record.pk, workers[0].result[1])
        self.assertEqual(stored_files(), [record.file.name])
