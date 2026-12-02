import uuid

from django.core.exceptions import PermissionDenied, ValidationError
from django.test import TestCase
from django.utils import timezone

from apps.audit.models import AuditLog

from .. import codes
from ..models import ArchiveFile, ArchiveLetter, ExternalParty
from ..services import files, letters
from .test_files import isolate_media, upload
from .test_letters import LettersFixture

FULL = (codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.CHANGE_LETTER, codes.ADD_FILE, codes.DOWNLOAD_FILE)


class DraftPrivacyTests(LettersFixture, TestCase):
    def setUp(self):
        isolate_media(self)
        self.make_letters_world()
        self.owner = self.person("owner", "UNIT", *FULL, at=self.dept)
        self.colleague = self.person("colleague", "UNIT", *FULL, codes.ENTER_MANUAL_NUMBER, at=self.dept)
        self.draft_letter = self.draft(self.owner)
        self.attachment = files.add_file(actor=self.owner, letter=self.draft_letter, upload=upload(),
                                         upload_id=uuid.uuid4())

    def missing(self):
        return ArchiveLetter(pk=999999, direction="IN", subject="x", confidentiality=self.levels["normal"],
                             organisation=self.organisation, created_by=self.owner)

    def denial_count(self):
        return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).count()

    # --- المنشئ ---
    def test_the_owner_views_edits_and_registers_the_draft(self):
        self.assertEqual(letters.require_view(self.owner, self.draft_letter).pk, self.draft_letter.pk)
        letters.update_letter(actor=self.owner, letter=self.draft_letter, summary="ملخص")
        registered = letters.register_letter(actor=self.owner, letter=self.draft_letter)
        self.assertEqual(registered.state, "REGISTERED")

    # --- C1: صاحب صلاحية على الوحدة لا يتجاوز ملكية المسودة ---
    def test_a_colleague_with_unit_rights_cannot_reach_the_draft(self):
        before = self.denial_count()
        attempts = {
            "view": lambda: letters.require_view(self.colleague, self.draft_letter),
            "download check": lambda: letters.require_download(self.colleague, self.draft_letter),
            "edit": lambda: letters.update_letter(actor=self.colleague, letter=self.draft_letter, summary="x"),
            "register": lambda: letters.register_letter(actor=self.colleague, letter=self.draft_letter),
            "manual register": lambda: letters.register_letter(actor=self.colleague, letter=self.draft_letter,
                                                               manual_number="X-1"),
            "file": lambda: files.open_file(actor=self.colleague, file_id=self.attachment.pk),
        }
        for name, attempt in attempts.items():
            with self.subTest(name=name), self.assertRaises((letters.LetterNotFound, files.AttachmentNotFound)):
                attempt()
        self.draft_letter.refresh_from_db()
        self.assertEqual((self.draft_letter.state, self.draft_letter.summary, self.draft_letter.registry_number),
                         ("DRAFT", "", None))
        self.assertEqual(self.denial_count(), before)
        self.assertNotIn(self.draft_letter, letters.visible_letters(self.colleague))

    def test_even_a_superuser_does_not_see_someone_elses_draft(self):
        with self.assertRaises(letters.LetterNotFound):
            letters.require_view(self.root, self.draft_letter)

    # --- C2: غير الظاهر يشبه غير الموجود ---
    def test_hidden_and_missing_letters_fail_the_same_way(self):
        for target in (self.draft_letter, self.missing()):
            for name, attempt in (("view", letters.require_view), ("download", letters.require_download)):
                with self.subTest(target=target.pk, name=name), self.assertRaises(letters.LetterNotFound):
                    attempt(self.colleague, target)
            with self.subTest(target=target.pk, name="edit"), self.assertRaises(letters.LetterNotFound):
                letters.update_letter(actor=self.colleague, letter=target, summary="x")
            with self.subTest(target=target.pk, name="register"), self.assertRaises(letters.LetterNotFound):
                letters.register_letter(actor=self.colleague, letter=target)

    def test_a_registered_letter_outside_scope_is_not_found_and_leaves_no_trace(self):
        registered = letters.register_letter(actor=self.owner, letter=self.draft_letter)
        stranger = self.person("stranger", "UNIT", *FULL, at=self.other)
        before = self.denial_count()
        for attempt in (lambda: letters.require_view(stranger, registered),
                        lambda: letters.update_letter(actor=stranger, letter=registered, summary="x")):
            with self.assertRaises(letters.LetterNotFound):
                attempt()
        self.assertEqual(self.denial_count(), before)

    # --- C7: الصلاحية قبل التحقق من البيانات ---
    def test_access_fails_before_any_validation_message(self):
        retired = ExternalParty.objects.create(name_ar="جهة قديمة", is_active=False)
        with self.assertRaises(letters.LetterNotFound):
            letters.update_letter(actor=self.colleague, letter=self.draft_letter, party=retired)
        reader = self.person("reader", "UNIT", codes.VIEW_LETTER, at=self.dept)
        registered = letters.register_letter(actor=self.owner, letter=self.draft_letter)
        with self.assertRaises(PermissionDenied):
            letters.update_letter(actor=reader, letter=registered, party=retired)
        with self.assertRaises(ValidationError):
            letters.update_letter(actor=self.owner, letter=registered, party=retired)

    def test_registration_checks_permission_before_the_letter_data(self):
        viewer_only = self.person("viewer.only", "UNIT", codes.VIEW_LETTER, at=self.dept)
        draft = ArchiveLetter.objects.create(direction="IN", subject="s", confidentiality=self.levels["normal"],
                                             organisation=self.organisation, owning_unit=self.dept,
                                             created_by=viewer_only, letter_date=timezone.localdate()
                                             + timezone.timedelta(days=3))
        with self.assertRaises(PermissionDenied):
            letters.register_letter(actor=viewer_only, letter=draft)
        draft.refresh_from_db()
        self.assertEqual(draft.state, "DRAFT")

    # --- الكتب المسجلة باقية كما هي ---
    def test_registered_letters_keep_scope_and_confidentiality_rules(self):
        registered = letters.register_letter(actor=self.owner, letter=self.draft_letter)
        self.assertEqual(letters.require_view(self.colleague, registered).pk, registered.pk)
        parent = self.person("parent", "SUBTREE", codes.VIEW_LETTER, at=self.college)
        self.assertEqual(letters.require_view(parent, registered).pk, registered.pk)
        ArchiveLetter.objects.filter(pk=registered.pk).update(confidentiality=self.levels["confidential"])
        with self.assertRaises(letters.LetterNotFound):
            letters.require_view(parent, registered)
        with self.assertRaises(files.AttachmentNotFound):
            files.open_file(actor=parent, file_id=self.attachment.pk)
        self.assertEqual(ArchiveFile.objects.filter(letter=registered).count(), 1)
