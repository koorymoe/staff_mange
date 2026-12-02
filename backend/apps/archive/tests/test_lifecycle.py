import threading
import uuid
from unittest import mock

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import IntegrityError, transaction
from django.test import TestCase, TransactionTestCase
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.organisation.tests import RaceWorker

from .. import codes
from ..models import ArchiveFile, ArchiveLetter
from ..services import files, letters, lifecycle
from .test_files import isolate_media, pdf_bytes, upload
from .test_letters import SUBJECT, LettersFixture

LIFECYCLE_CODES = (codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.ADD_FILE, codes.REPLACE_FILE,
                   codes.DOWNLOAD_FILE, codes.ARCHIVE_LETTER, codes.RESTORE_LETTER)


class LifecycleFixture(LettersFixture):

    def make_lifecycle_world(self):
        isolate_media(self)
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", *LIFECYCLE_CODES, at=self.dept)
        self.letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))

    def archive(self, actor=None, letter=None):
        return lifecycle.archive_letter(actor=actor or self.clerk, letter=letter or self.letter)

    def restore(self, actor=None, reason="أُرشف بالخطأ", letter=None):
        return lifecycle.restore_letter(actor=actor or self.clerk, letter=letter or self.letter, reason=reason)

    def kinds(self):
        return list(self.letter.events.order_by("pk").values_list("kind", flat=True))

    def snapshot(self):
        letter = ArchiveLetter.objects.get(pk=self.letter.pk)
        return (letter.registry_number, letter.registered_at, letter.registered_by_id, letter.numbering_policy_id,
                letter.manual_number)


class ArchiveTests(LifecycleFixture, TestCase):
    def setUp(self):
        self.make_lifecycle_world()

    # --- الأرشفة ---
    def test_archiving_a_registered_letter_records_who_when_and_from_what(self):
        before = self.snapshot()
        letter = self.archive()
        self.assertEqual((letter.state, letter.archived_from_state, letter.archived_by), ("ARCHIVED", "REGISTERED",
                                                                                          self.clerk))
        self.assertIsNotNone(letter.archived_at)
        self.assertEqual(self.snapshot(), before)
        self.assertEqual(self.kinds()[-1], "ARCHIVED")
        entry = AuditLog.objects.get(changes__event="letter_archived")
        self.assertEqual((entry.action, entry.changes["from_state"]), (AuditLog.Action.SOFT_DELETE, "REGISTERED"))
        self.assertNotIn(SUBJECT, str(entry.changes))

    def test_a_draft_cannot_be_archived(self):
        draft = self.draft(self.clerk)
        with self.assertRaises(ValidationError):
            self.archive(letter=draft)
        draft.refresh_from_db()
        self.assertEqual(draft.state, "DRAFT")

    def test_archiving_again_changes_nothing(self):
        first = self.archive()
        again = self.archive()
        self.assertEqual((again.archived_at, again.archived_from_state), (first.archived_at, "REGISTERED"))
        self.assertEqual(self.kinds().count("ARCHIVED"), 1)
        self.assertEqual(AuditLog.objects.filter(changes__event="letter_archived").count(), 1)

    def test_without_the_code_the_letter_stays_registered(self):
        viewer = self.person("viewer", "UNIT", codes.VIEW_LETTER, codes.RESTORE_LETTER, at=self.dept)
        with self.assertRaises(PermissionDenied):
            self.archive(actor=viewer)
        self.letter.refresh_from_db()
        self.assertEqual(self.letter.state, "REGISTERED")

    def test_scope_and_confidentiality_are_checked_on_the_letter_itself(self):
        sibling = self.person("sibling", "UNIT", *LIFECYCLE_CODES, at=self.other)
        with self.assertRaises(letters.LetterNotFound):
            self.archive(actor=sibling)
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["confidential"])
        with self.assertRaises(letters.LetterNotFound):
            self.archive()
        self.scoped(self.clerk, "UNIT", codes.VIEW_CONFIDENTIAL, organisation_unit=self.dept)
        self.assertEqual(self.archive().state, "ARCHIVED")

    def test_a_failing_audit_or_event_leaves_the_letter_untouched(self):
        for target in ("apps.archive.services.lifecycle.record_event",
                       "apps.archive.services.lifecycle.ArchiveEvent.objects.create"):
            with self.subTest(target=target), mock.patch(target, side_effect=RuntimeError("down")), \
                    self.assertRaises(RuntimeError):
                self.archive()
            letter = ArchiveLetter.objects.get(pk=self.letter.pk)
            self.assertEqual((letter.state, letter.archived_at, letter.archived_by_id, letter.archived_from_state),
                             ("REGISTERED", None, None, None))
            self.assertNotIn("ARCHIVED", self.kinds())

    def test_the_database_refuses_an_archive_without_its_record(self):
        for fields in ({"archived_at": timezone.now()},
                       {"archived_at": timezone.now(), "archived_by": self.clerk},
                       {"archived_at": timezone.now(), "archived_by": self.clerk, "archived_from_state": "DRAFT"}):
            with self.subTest(fields=list(fields)), self.assertRaises(IntegrityError), transaction.atomic():
                ArchiveLetter.objects.filter(pk=self.letter.pk).update(state="ARCHIVED", **fields)


class RestoreTests(LifecycleFixture, TestCase):
    def setUp(self):
        self.make_lifecycle_world()
        self.attachment = files.add_file(actor=self.clerk, letter=self.letter, upload=upload(), upload_id=uuid.uuid4())

    # --- الاسترجاع ---
    def test_restoring_returns_exactly_to_the_previous_state(self):
        before = self.snapshot()
        self.archive()
        letter = self.restore()
        self.assertEqual((letter.state, letter.archived_at, letter.archived_by, letter.archived_from_state),
                         ("REGISTERED", None, None, None))
        self.assertEqual(self.snapshot(), before)
        self.assertEqual(self.kinds(), ["DRAFTED", "REGISTERED", "FILE_ADDED", "ARCHIVED", "RESTORED"])
        restored = self.letter.events.get(kind="RESTORED")
        self.assertEqual((restored.details["to_state"], restored.details["reason"]), ("REGISTERED", "أُرشف بالخطأ"))
        entry = AuditLog.objects.get(changes__event="letter_restored")
        self.assertEqual(entry.action, AuditLog.Action.RESTORE)
        self.assertNotIn("أُرشف بالخطأ", str(entry.changes))

    def test_attachments_survive_archive_and_restore_untouched(self):
        rows = list(ArchiveFile.objects.values_list("pk", "sha256", "file", "is_current"))
        self.archive()
        with self.assertRaises(ValidationError):
            files.add_file(actor=self.clerk, letter=self.letter, upload=upload("b.pdf", pdf_bytes(pages=2)),
                           upload_id=uuid.uuid4())
        with self.assertRaises(ValidationError):
            files.replace_file(actor=self.clerk, attachment=self.attachment, upload=upload("c.pdf", pdf_bytes(pages=3)),
                               upload_id=uuid.uuid4(), reason="x")
        self.restore()
        self.assertEqual(list(ArchiveFile.objects.values_list("pk", "sha256", "file", "is_current")), rows)
        handle, record = files.open_file(actor=self.clerk, file_id=self.attachment.pk)
        with handle:
            self.assertEqual(len(handle.read()), record.size)

    def test_downloads_keep_their_rules_after_restore(self):
        self.archive()
        self.restore()
        viewer = self.person("viewer", "UNIT", codes.VIEW_LETTER, at=self.dept)
        with self.assertRaises(PermissionDenied):
            files.open_file(actor=viewer, file_id=self.attachment.pk)
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["secret"])
        with self.assertRaises(files.AttachmentNotFound):
            files.open_file(actor=self.clerk, file_id=self.attachment.pk)

    def test_only_an_archived_letter_can_be_restored_and_only_once(self):
        with self.assertRaises(ValidationError):
            self.restore()
        self.archive()
        self.restore()
        with self.assertRaises(ValidationError):
            self.restore()
        self.assertEqual(self.kinds().count("RESTORED"), 1)

    def test_a_reason_is_required(self):
        self.archive()
        for reason in ("", "   ", None):
            with self.subTest(reason=reason), self.assertRaises(ValidationError):
                self.restore(reason=reason)
        self.assertEqual(ArchiveLetter.objects.get(pk=self.letter.pk).state, "ARCHIVED")

    def test_restore_needs_its_own_code_scope_and_level(self):
        self.archive()
        archiver = self.person("archiver", "UNIT", codes.VIEW_LETTER, codes.ARCHIVE_LETTER, at=self.dept)
        with self.assertRaises(PermissionDenied):
            self.restore(actor=archiver)
        sibling = self.person("sibling", "UNIT", *LIFECYCLE_CODES, at=self.other)
        with self.assertRaises(letters.LetterNotFound):
            self.restore(actor=sibling)
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["confidential"])
        with self.assertRaises(letters.LetterNotFound):
            self.restore()
        self.assertEqual(ArchiveLetter.objects.get(pk=self.letter.pk).state, "ARCHIVED")

    def test_cycles_keep_every_event_and_never_lose_the_original(self):
        before = self.snapshot()
        for _ in range(2):
            self.archive()
            self.restore()
        self.assertEqual(self.kinds()[-4:], ["ARCHIVED", "RESTORED", "ARCHIVED", "RESTORED"])
        self.assertEqual(self.snapshot(), before)

    def test_unknown_previous_state_is_refused_not_guessed(self):
        self.archive()
        with mock.patch.object(lifecycle, "RESTORABLE_STATES", ()):
            with self.assertRaises(ValidationError):
                self.restore()
        self.assertEqual(ArchiveLetter.objects.get(pk=self.letter.pk).state, "ARCHIVED")

    def test_a_failing_audit_leaves_the_letter_archived(self):
        self.archive()
        with mock.patch("apps.archive.services.lifecycle.record_event", side_effect=RuntimeError("down")), \
                self.assertRaises(RuntimeError):
            self.restore()
        letter = ArchiveLetter.objects.get(pk=self.letter.pk)
        self.assertEqual((letter.state, letter.archived_from_state), ("ARCHIVED", "REGISTERED"))
        self.assertNotIn("RESTORED", self.kinds())


class LifecycleRaceTests(LifecycleFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_lifecycle_world()

    def race(self, *works):
        start = threading.Barrier(len(works))
        workers = [RaceWorker(f"w{index}", lambda work=work: (start.wait(10), work())[1])
                   for index, work in enumerate(works)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(30)
        return workers

    # --- التزامن ---
    def test_parallel_archives_record_one_event(self):
        workers = self.race(*[self.archive] * 4)
        self.assertEqual([worker.error for worker in workers], [None] * 4)
        self.assertEqual(self.kinds().count("ARCHIVED"), 1)

    def test_parallel_restores_restore_once(self):
        self.archive()
        workers = self.race(*[self.restore] * 4)
        errors = [worker.error for worker in workers if worker.error is not None]
        self.assertEqual(len(errors), 3)
        self.assertTrue(all(isinstance(error, ValidationError) for error in errors))
        self.assertEqual(self.kinds().count("RESTORED"), 1)
        self.assertEqual(ArchiveLetter.objects.get(pk=self.letter.pk).state, "REGISTERED")

    def test_archive_and_restore_at_once_end_in_a_consistent_state(self):
        self.archive()
        workers = self.race(self.restore, self.archive)
        self.assertEqual([worker.error for worker in workers], [None, None])
        letter = ArchiveLetter.objects.get(pk=self.letter.pk)
        last = self.kinds()[-1]
        self.assertEqual(letter.state, "ARCHIVED" if last == "ARCHIVED" else "REGISTERED")
        if letter.state == "ARCHIVED":
            self.assertEqual((letter.archived_from_state, letter.archived_by_id), ("REGISTERED", self.clerk.pk))
