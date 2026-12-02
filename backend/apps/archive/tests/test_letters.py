import datetime
import threading
import uuid

from django.core.exceptions import PermissionDenied, ValidationError
from django.test import TestCase, TransactionTestCase
from django.utils import timezone

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.organisation.tests import RaceWorker, make_organisation, make_structure_version, make_unit_type, unit

from .. import codes
from ..models import ArchiveEvent, ArchiveLetter, ConfidentialityLevel, ExternalParty, LetterType, NumberingSequence
from ..services import letters, numbering
from .base import SETUP, ArchiveFixture

D = datetime.date
SUBJECT = "موضوع سري لا يظهر في التدقيق"


class LettersFixture(ArchiveFixture):

    # --- بناء العالم ---
    def make_letters_world(self):
        self.make_world()
        self.version = make_structure_version(self.organisation)
        kind = make_unit_type()
        self.college = unit(self.version, kind, "college", "College", "الكلية")
        self.dept = unit(self.version, kind, "dept", "Department", "القسم", self.college)
        self.other = unit(self.version, kind, "other", "Other", "وحدة أخرى", self.college)
        self.bare = make_organisation("bare")
        self.levels = {level.code: level for level in ConfidentialityLevel.objects.all()}
        for code in codes.ARCHIVE_CODES:
            self.permission(code)

    def scoped(self, account, scope_type, *codes_, organisation_unit=None, organisation=None):
        self.roles += 1
        role = authorization_services.create_role(actor=SETUP, code=f"letters-{self.roles}", name_en="Letters")
        for code in codes_:
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.permission(code))
        anchor = {key: value for key, value in (("organisation_unit", organisation_unit),
                                                 ("organisation", organisation)) if value is not None}
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope,
                                           valid_from=D(2026, 1, 1))

    def person(self, name, scope_type="UNIT", *codes_, at=None):
        account = create_account(username=name)
        if codes_:
            self.scoped(account, scope_type, *codes_,
                        organisation_unit=at if scope_type in ("UNIT", "SUBTREE") else None)
        return account

    def draft(self, actor, *, direction="IN", owning_unit=..., level="normal", organisation=None, request_id=None,
              **fields):
        return letters.create_draft(
            actor=actor, direction=direction, client_request_id=request_id or uuid.uuid4(),
            organisation=organisation or self.organisation, confidentiality=self.levels[level], subject=SUBJECT,
            owning_unit=self.dept if owning_unit is ... else owning_unit, **fields,
        )

    def denials(self, reason=None):
        rows = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION)
        return rows.filter(changes__reason=reason) if reason else rows


class DraftTests(LettersFixture, TestCase):
    def setUp(self):
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, at=self.dept)

    # --- إنشاء المسودة ---
    def test_a_draft_is_created_recorded_and_audited_without_its_subject(self):
        letter = self.draft(self.clerk)
        self.assertEqual((letter.state, letter.registry_number), ("DRAFT", None))
        self.assertEqual(list(letter.events.values_list("kind", flat=True)), ["DRAFTED"])
        entry = AuditLog.objects.get(changes__event="letter_drafted")
        self.assertNotIn(SUBJECT, str(entry.changes))

    def test_without_the_direction_code_or_outside_scope_it_is_refused_and_recorded(self):
        for kwargs in ({"direction": "OUT"}, {"owning_unit": self.other}):
            with self.subTest(kwargs=kwargs), self.assertRaises(PermissionDenied):
                self.draft(self.clerk, **kwargs)
        self.assertEqual((ArchiveLetter.objects.count(), self.denials().count()), (0, 2))

    def test_the_same_request_id_never_creates_a_second_draft(self):
        request_id = uuid.uuid4()
        first = self.draft(self.clerk, request_id=request_id)
        self.assertEqual(self.draft(self.clerk, request_id=request_id).pk, first.pk)
        other = self.person("other.clerk", "UNIT", codes.REGISTER_INCOMING, at=self.dept)
        with self.assertRaises(ValidationError):
            self.draft(other, request_id=request_id)
        self.assertEqual(ArchiveLetter.objects.count(), 1)

    def test_data_is_checked_before_anything_is_saved(self):
        retired = ExternalParty.objects.create(name_ar="جهة قديمة", is_active=False)
        outgoing_only = LetterType.objects.create(code="reply", name_ar="جواب", applies_to="OUT")
        tomorrow = timezone.localdate() + datetime.timedelta(days=1)
        cases = {
            "owning_unit": {"owning_unit": None},
            "party": {"party": retired},
            "letter_type": {"letter_type": outgoing_only},
            "letter_date": {"letter_date": tomorrow},
            "received_or_issued_on": {"letter_date": D(2026, 5, 2), "received_or_issued_on": D(2026, 5, 1)},
        }
        for field, extra in cases.items():
            with self.subTest(field=field), self.assertRaises(ValidationError) as caught:
                self.draft(self.clerk, **extra)
            self.assertIn(field, caught.exception.message_dict)
        self.assertEqual(ArchiveLetter.objects.count(), 0)

    def test_a_confidential_draft_needs_the_level_code_at_that_unit(self):
        with self.assertRaises(PermissionDenied):
            self.draft(self.clerk, level="confidential")
        self.assertEqual(self.denials(letters.CONFIDENTIALITY).count(), 1)
        self.scoped(self.clerk, "UNIT", codes.VIEW_CONFIDENTIAL, organisation_unit=self.dept)
        self.assertEqual(self.draft(self.clerk, level="confidential").confidentiality.code, "confidential")
        with self.assertRaises(PermissionDenied):
            self.draft(self.clerk, level="secret")


class UnitlessTests(LettersFixture, TestCase):
    def setUp(self):
        self.make_letters_world()

    # --- كتاب بلا وحدة ---
    def test_without_an_active_structure_only_a_global_grant_reaches_it(self):
        organisation_clerk = create_account(username="org.clerk")
        self.scoped(organisation_clerk, "ORGANISATION", codes.REGISTER_INCOMING, codes.VIEW_LETTER,
                    organisation=self.bare)
        with self.assertRaises(PermissionDenied):
            self.draft(organisation_clerk, organisation=self.bare, owning_unit=None)
        global_clerk = self.person("global.clerk", "GLOBAL", codes.REGISTER_INCOMING, codes.VIEW_LETTER)
        letter = self.draft(global_clerk, organisation=self.bare, owning_unit=None)
        self.assertEqual(list(letters.visible_letters(organisation_clerk)), [])
        self.assertEqual(list(letters.visible_letters(global_clerk)), [letter])

    def test_an_organisation_with_an_active_structure_must_name_the_unit(self):
        global_clerk = self.person("global.clerk", "GLOBAL", codes.REGISTER_INCOMING)
        with self.assertRaises(ValidationError):
            self.draft(global_clerk, owning_unit=None)


class RegisterTests(LettersFixture, TestCase):
    def setUp(self):
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, at=self.dept)
        self.year = timezone.localdate().year

    # --- التسجيل ---
    def test_registration_issues_the_number_once(self):
        letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))
        self.assertEqual((letter.state, letter.registry_number, letter.manual_number),
                         ("REGISTERED", f"IN-{self.year}-0001", False))
        self.assertEqual(letter.numbering_policy.version, 1)
        again = letters.register_letter(actor=self.clerk, letter=letter)
        self.assertEqual(again.registry_number, letter.registry_number)
        self.assertEqual(NumberingSequence.objects.get(direction="IN").next_value, 2)
        self.assertEqual(list(letter.events.values_list("kind", flat=True)), ["DRAFTED", "REGISTERED"])

    def test_a_refused_registration_consumes_no_number(self):
        draft = self.draft(self.clerk)
        stranger = self.person("stranger", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, at=self.other)
        with self.assertRaises(letters.LetterNotFound):
            letters.register_letter(actor=stranger, letter=draft)
        self.assertFalse(NumberingSequence.objects.exists())
        self.assertEqual(letters.register_letter(actor=self.clerk, letter=draft).registry_number,
                         f"IN-{self.year}-0001")

    def test_manual_numbers_need_the_policy_and_their_own_code(self):
        draft = self.draft(self.clerk)
        with self.assertRaises(ValidationError):
            letters.register_letter(actor=self.clerk, letter=draft, manual_number="W/77")
        admin = self.person("settings.admin", "GLOBAL", codes.MANAGE_SETTINGS)
        numbering.publish_policy(actor=admin, direction="IN", entry_mode="AUTO_OR_MANUAL")
        with self.assertRaises(PermissionDenied):
            letters.register_letter(actor=self.clerk, letter=draft, manual_number="W/77")
        self.scoped(self.clerk, "UNIT", codes.ENTER_MANUAL_NUMBER, organisation_unit=self.dept)
        for bad in ("", "  ", "A\x00B", "x" * 65):
            with self.subTest(bad=bad), self.assertRaises(ValidationError):
                letters.register_letter(actor=self.clerk, letter=draft, manual_number=bad)
        letter = letters.register_letter(actor=self.clerk, letter=draft, manual_number="  W/77 ")
        self.assertEqual((letter.registry_number, letter.manual_number, letter.numbering_policy), ("W/77", True, None))
        with self.assertRaises(ValidationError):
            letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk), manual_number="W/77")


class ViewAndChangeTests(LettersFixture, TestCase):
    def setUp(self):
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER,
                                 codes.CHANGE_LETTER, at=self.dept)
        self.letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))

    # --- العرض والتنزيل ---
    def test_visibility_follows_scope_drafts_and_confidentiality(self):
        own_draft = self.draft(self.clerk)
        reader = self.person("reader", "SUBTREE", codes.VIEW_LETTER, at=self.college)
        sibling = self.person("sibling", "UNIT", codes.VIEW_LETTER, at=self.other)
        self.assertEqual(set(letters.visible_letters(self.clerk)), {self.letter, own_draft})
        self.assertEqual(set(letters.visible_letters(reader)), {self.letter})
        self.assertEqual(list(letters.visible_letters(sibling)), [])
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["confidential"])
        self.assertEqual(list(letters.visible_letters(reader)), [])
        self.scoped(reader, "SUBTREE", codes.VIEW_CONFIDENTIAL, organisation_unit=self.college)
        self.assertEqual(list(letters.visible_letters(reader)), [self.letter])
        with self.assertRaises(letters.LetterNotFound):
            letters.get_visible(sibling, self.letter.pk)

    def test_viewing_is_audited_and_downloading_needs_its_own_code(self):
        letters.require_view(self.clerk, self.letter)
        self.assertTrue(AuditLog.objects.filter(changes__event="letter_viewed", actor=self.clerk).exists())
        with self.assertRaises(PermissionDenied):
            letters.require_download(self.clerk, self.letter)
        self.scoped(self.clerk, "UNIT", codes.DOWNLOAD_FILE, organisation_unit=self.dept)
        self.assertEqual(letters.require_download(self.clerk, self.letter), self.letter)

    def test_a_secret_letter_is_not_found_even_by_the_viewer_of_its_unit(self):
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=self.levels["secret"])
        self.letter.refresh_from_db()
        with self.assertRaises(letters.LetterNotFound):
            letters.require_view(self.clerk, self.letter)
        self.assertEqual(self.denials(letters.CONFIDENTIALITY).count(), 0)

    # --- التعديل ---
    def test_changes_are_checked_before_and_after_and_audited_without_secrets(self):
        letters.update_letter(actor=self.clerk, letter=self.letter, subject="موضوع جديد", letter_date=D(2026, 1, 5))
        entry = AuditLog.objects.get(changes__event="letter_changed")
        self.assertEqual(entry.changes["fields"], ["letter_date", "subject"])
        self.assertNotIn("subject", entry.changes["values"])
        self.assertNotIn("موضوع جديد", str(entry.changes))
        for fields in ({"owning_unit": self.other}, {"confidentiality": self.levels["confidential"]}):
            with self.subTest(fields=fields), self.assertRaises(PermissionDenied):
                letters.update_letter(actor=self.clerk, letter=self.letter, **fields)
        self.letter.refresh_from_db()
        self.assertEqual((self.letter.owning_unit, self.letter.confidentiality.code), (self.dept, "normal"))

    def test_without_the_change_code_nothing_changes(self):
        viewer = self.person("viewer", "UNIT", codes.VIEW_LETTER, at=self.dept)
        with self.assertRaises(PermissionDenied):
            letters.update_letter(actor=viewer, letter=self.letter, summary="x")

    def test_an_archived_letter_is_not_editable(self):
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(state="ARCHIVED", archived_at=timezone.now(), archived_by=self.clerk, archived_from_state="REGISTERED")
        with self.assertRaises(ValidationError):
            letters.update_letter(actor=self.clerk, letter=self.letter, summary="x")


class RegistrationRaceTests(LettersFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, at=self.dept)

    def race(self, work, count):
        start = threading.Barrier(count)

        def run():
            start.wait(10)
            return work()

        workers = [RaceWorker(f"w{index}", run) for index in range(count)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(30)
        self.assertEqual([worker.error for worker in workers], [None] * count)
        return [worker.result for worker in workers]

    # --- التزامن ---
    def test_parallel_registrations_get_distinct_consecutive_numbers(self):
        drafts = iter([self.draft(self.clerk) for _ in range(6)])
        lock = threading.Lock()

        def work():
            with lock:
                draft = next(drafts)
            return letters.register_letter(actor=self.clerk, letter=draft).registry_number

        year = timezone.localdate().year
        self.assertEqual(sorted(self.race(work, 6)), [f"IN-{year}-{value:04d}" for value in range(1, 7)])

    def test_registering_the_same_draft_twice_at_once_issues_one_number(self):
        draft = self.draft(self.clerk)
        numbers = self.race(lambda: letters.register_letter(actor=self.clerk, letter=draft).registry_number, 5)
        self.assertEqual(len(set(numbers)), 1)
        self.assertEqual(NumberingSequence.objects.get(direction="IN").next_value, 2)
        self.assertEqual(ArchiveEvent.objects.filter(kind="REGISTERED").count(), 1)

    def test_the_same_request_id_at_once_creates_one_draft(self):
        request_id = uuid.uuid4()
        ids = self.race(lambda: self.draft(self.clerk, request_id=request_id).pk, 5)
        self.assertEqual(len(set(ids)), 1)
        self.assertEqual(ArchiveLetter.objects.count(), 1)
