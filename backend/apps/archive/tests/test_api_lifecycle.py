import threading
import uuid
from unittest import mock

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, TransactionTestCase
from rest_framework.test import APIClient

from apps.audit.models import AuditLog
from apps.organisation.tests import RaceWorker

from .. import codes
from ..models import ArchiveEvent, ArchiveFile, ArchiveLetter, AttachmentPolicy
from ..services import files, letters, lifecycle
from .test_files import isolate_media, pdf_bytes, upload
from .test_letters import SUBJECT, LettersFixture

ALL_CODES = (codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.CHANGE_LETTER, codes.ADD_FILE, codes.REPLACE_FILE,
             codes.DOWNLOAD_FILE, codes.ARCHIVE_LETTER, codes.RESTORE_LETTER)
NOTE = "ملاحظة داخلية حساسة"
REASON = "سبب استرجاع حساس"


def url(letter_id, action):
    return f"/api/archive/letters/{letter_id}/{action}/"


class LifecycleApiFixture(LettersFixture):
    def make_lifecycle_api_world(self):
        isolate_media(self, policy=False)
        self.make_letters_world()
        AttachmentPolicy.objects.create(max_file_bytes=20_000, max_pages=5)
        self.clerk = self.person("dept.clerk", "UNIT", *ALL_CODES, at=self.dept)
        self.letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))
        self.attachment = files.add_file(actor=self.clerk, letter=self.letter, upload=upload(), upload_id=uuid.uuid4())

    def client_for(self, user=None):
        client = APIClient()
        client.force_authenticate(user or self.clerk)
        return client

    def archive(self, user=None, letter_id=None, **data):
        return self.client_for(user).post(url(letter_id or self.letter.pk, "archive"), data, format="json")

    def restore(self, user=None, letter_id=None, **data):
        data.setdefault("reason", REASON)
        return self.client_for(user).post(url(letter_id or self.letter.pk, "restore"), data, format="json")

    def kinds(self):
        return list(ArchiveEvent.objects.filter(letter=self.letter).order_by("pk").values_list("kind", flat=True))

    def snapshot(self):
        letter = ArchiveLetter.objects.get(pk=self.letter.pk)
        return (letter.registry_number, letter.registered_at, letter.registered_by_id, letter.letter_date,
                list(ArchiveFile.objects.filter(letter=letter).values_list("pk", "sha256", "file", "is_current")))


class ArchiveRestoreTests(LifecycleApiFixture, TestCase):
    def setUp(self):
        self.make_lifecycle_api_world()

    # --- الدورة الكاملة ---
    def test_archive_then_restore_returns_the_letter_unchanged(self):
        before = self.snapshot()
        archived = self.archive(note=NOTE)
        self.assertEqual((archived.status_code, archived.data["state"]), (200, "ARCHIVED"))
        self.assertEqual(archived.data["archived_by"]["id"], self.clerk.pk)
        restored = self.restore()
        self.assertEqual((restored.status_code, restored.data["state"], restored.data["archived_at"]),
                         (200, "REGISTERED", None))
        self.assertEqual(self.snapshot(), before)
        self.assertEqual(self.kinds()[-2:], ["ARCHIVED", "RESTORED"])

    def test_the_action_response_does_not_add_a_read_audit(self):
        self.archive()
        self.assertFalse(AuditLog.objects.filter(changes__event="letter_viewed").exists())

    def test_audit_never_holds_subject_note_or_reason(self):
        self.archive(note=NOTE)
        self.restore()
        text = " ".join(str(changes) for changes in AuditLog.objects.values_list("changes", flat=True))
        for secret in (SUBJECT, NOTE, REASON):
            self.assertNotIn(secret, text)

    # --- التكرار ---
    def test_repeating_is_harmless(self):
        first, second = self.archive(), self.archive()
        self.assertEqual((first.status_code, second.status_code), (200, 200))
        self.assertEqual(first.data["archived_at"], second.data["archived_at"])
        self.assertEqual(self.kinds().count("ARCHIVED"), 1)
        self.assertEqual([self.restore().status_code, self.restore().status_code], [200, 400])
        self.assertEqual(self.kinds().count("RESTORED"), 1)

    # --- 400 ---
    def test_invalid_requests_are_400(self):
        draft = self.draft(self.clerk)
        self.assertEqual(self.archive(letter_id=draft.pk).status_code, 400)
        self.assertEqual(self.restore().status_code, 400)
        self.archive()
        for data in ({"reason": ""}, {"reason": "   "}, {"reason": "x" * 1001}, {"reason": "x", "state": "DRAFT"}):
            with self.subTest(data=data):
                self.assertEqual(self.client_for().post(url(self.letter.pk, "restore"), data, format="json").status_code,
                                 400)
        self.assertEqual(self.client_for().post(url(self.letter.pk, "restore"), {}, format="json").status_code, 400)
        for data in ({"note": "x" * 1001}, {"registry_number": "X"}):
            with self.subTest(data=data):
                self.assertEqual(self.archive(**data).status_code, 400)
        self.assertEqual(ArchiveLetter.objects.get(pk=self.letter.pk).state, "ARCHIVED")

    # --- الوصول ---
    def test_unauthenticated_is_401(self):
        for action in ("archive", "restore"):
            self.assertEqual(APIClient().post(url(self.letter.pk, action), {}, format="json").status_code, 401)

    def test_hidden_foreign_draft_and_missing_answer_identically(self):
        sibling = self.person("sibling", "UNIT", *ALL_CODES, at=self.other)
        colleague = self.person("colleague", "UNIT", *ALL_CODES, at=self.dept)
        draft = self.draft(self.clerk)
        for action in (self.archive, self.restore):
            responses = [action(user=sibling), action(user=colleague, letter_id=draft.pk), action(letter_id=999999999)]
            with self.subTest(action=action.__name__):
                self.assertEqual({response.status_code for response in responses}, {404})
                self.assertEqual(len({response.content for response in responses}), 1)

    def test_each_action_needs_its_own_code(self):
        restorer = self.person("restorer", "UNIT", codes.VIEW_LETTER, codes.RESTORE_LETTER, at=self.dept)
        archiver = self.person("archiver", "UNIT", codes.VIEW_LETTER, codes.ARCHIVE_LETTER, at=self.dept)
        self.assertEqual(self.archive(user=restorer).status_code, 403)
        self.assertEqual(self.archive(user=archiver).status_code, 200)
        self.assertEqual(self.restore(user=archiver).status_code, 403)
        self.assertEqual(self.restore(user=restorer).status_code, 200)

    def test_confidentiality_is_checked_after_visibility(self):
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["confidential"])
        self.assertEqual(self.archive().status_code, 404)
        reader = self.person("reader", "UNIT", codes.VIEW_LETTER, codes.VIEW_CONFIDENTIAL, at=self.dept)
        self.assertEqual(self.archive(user=reader).status_code, 403)
        self.scoped(self.clerk, "UNIT", codes.VIEW_CONFIDENTIAL, organisation_unit=self.dept)
        self.assertEqual(self.archive().status_code, 200)

    # --- بعد الأرشفة وبعد الاسترجاع ---
    def test_archived_letters_refuse_edits_and_file_changes(self):
        self.archive()
        client = self.client_for()
        self.assertEqual(client.patch(f"/api/archive/letters/{self.letter.pk}/", {"summary": "x"},
                                      format="json").status_code, 400)
        add = client.post(f"/api/archive/letters/{self.letter.pk}/files/",
                          {"file": SimpleUploadedFile("b.pdf", pdf_bytes(2)), "upload_id": str(uuid.uuid4())},
                          format="multipart")
        replace = client.post(f"/api/archive/files/{self.attachment.pk}/replace/",
                              {"file": SimpleUploadedFile("c.pdf", pdf_bytes(3)), "upload_id": str(uuid.uuid4()),
                               "reason": "x"}, format="multipart")
        self.assertEqual((add.status_code, replace.status_code), (400, 400))
        self.assertEqual(ArchiveFile.objects.count(), 1)

    def test_downloads_follow_the_usual_rules_after_restore(self):
        self.archive()
        self.restore()
        content = f"/api/archive/files/{self.attachment.pk}/content/"
        self.assertEqual(self.client_for().get(content).status_code, 200)
        viewer = self.person("viewer", "UNIT", codes.VIEW_LETTER, at=self.dept)
        self.assertEqual(self.client_for(viewer).get(content).status_code, 403)


class LockRecheckTests(LifecycleApiFixture, TestCase):
    def setUp(self):
        self.make_lifecycle_api_world()

    # --- إعادة فحص الظهور بعد القفل ---
    def test_visibility_lost_while_waiting_for_the_lock_stops_the_action(self):
        for action, kwargs in ((lifecycle.archive_letter, {}), (lifecycle.restore_letter, {"reason": REASON})):
            with self.subTest(action=action.__name__), \
                    mock.patch.object(letters, "_is_visible", side_effect=[True, False]), \
                    self.assertRaises(letters.LetterNotFound):
                action(actor=self.clerk, letter=self.letter, **kwargs)
        self.assertEqual(ArchiveLetter.objects.get(pk=self.letter.pk).state, "REGISTERED")
        self.assertNotIn("ARCHIVED", self.kinds())


class LifecycleApiRaceTests(LifecycleApiFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_lifecycle_api_world()

    def race(self, *works):
        start = threading.Barrier(len(works))
        workers = [RaceWorker(f"w{index}", lambda work=work: (start.wait(10), work())[1])
                   for index, work in enumerate(works)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(30)
        return workers

    # --- التزامن عبر HTTP ---
    def test_parallel_archives_record_one_event(self):
        workers = self.race(*[lambda: self.archive().status_code] * 3)
        self.assertEqual([worker.result for worker in workers], [200, 200, 200])
        self.assertEqual(self.kinds().count("ARCHIVED"), 1)

    def test_archive_and_restore_at_once_stay_consistent(self):
        self.archive()
        workers = self.race(lambda: self.restore().status_code, lambda: self.archive().status_code)
        self.assertEqual([worker.error for worker in workers], [None, None])
        letter = ArchiveLetter.objects.get(pk=self.letter.pk)
        last = self.kinds()[-1]
        self.assertEqual(letter.state, "ARCHIVED" if last == "ARCHIVED" else "REGISTERED")
        if letter.state == "ARCHIVED":
            self.assertEqual(letter.archived_from_state, "REGISTERED")
        else:
            self.assertIsNone(letter.archived_at)
