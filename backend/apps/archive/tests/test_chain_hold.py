import datetime

from django.core.exceptions import ValidationError
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account

from .. import codes
from ..models import ArchiveEvent, ArchiveLetter, ExternalParty, LetterLink, RetentionRule
from ..services import chain, letters, lifecycle, policy, referrals
from .base import ArchiveFixture
from .test_letters import LettersFixture


class DuplicateTests(LettersFixture, TestCase):

    def setUp(self):
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, at=self.dept)
        self.party = ExternalParty.objects.create(name_ar="وزارة التعليم العالي", name_en="MoHE", kind="MINISTRY")
        self.first = letters.register_letter(actor=self.clerk, letter=self.draft(
            self.clerk, party=self.party, external_reference="ت/45", letter_date=datetime.date(2026, 3, 1)))

    def twin(self, **fields):
        values = {"party": self.party, "external_reference": "ت/45", "letter_date": datetime.date(2026, 5, 9), **fields}
        return self.draft(self.clerk, **values)

    def test_same_party_reference_and_year_needs_confirmation(self):
        draft = self.twin()
        with self.assertRaises(chain.DuplicateLetter) as caught:
            letters.register_letter(actor=self.clerk, letter=draft)
        self.assertEqual(caught.exception.matches, [{"id": self.first.pk, "registry_number": self.first.registry_number}])
        registered = letters.register_letter(actor=self.clerk, letter=draft, confirm_duplicate=True)
        self.assertEqual(registered.state, "REGISTERED")
        self.assertTrue(ArchiveEvent.objects.filter(letter=registered, kind="DUPLICATE").exists())

    def test_another_year_or_reference_is_not_a_duplicate(self):
        letters.register_letter(actor=self.clerk, letter=self.twin(letter_date=datetime.date(2025, 3, 1)))
        letters.register_letter(actor=self.clerk, letter=self.twin(external_reference="ت/46"))

    def test_the_api_answers_409_with_the_match(self):
        api = APIClient()
        api.force_authenticate(self.clerk)
        draft = self.twin()
        response = api.post(f"/api/archive/letters/{draft.pk}/register/", {}, format="json")
        self.assertEqual(response.status_code, 409)
        self.assertEqual(response.data["code"], "duplicate_letter")
        ok = api.post(f"/api/archive/letters/{draft.pk}/register/", {"confirm_duplicate": True}, format="json")
        self.assertEqual(ok.status_code, 200)


class ThreadTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.grant(self.clerk, codes.VIEW_LETTER, codes.LINK_LETTERS, codes.REFER_LETTER)
        self.incoming = self.register("IN", tracking="NEW", subject="طلب")
        self.reply = self.register("OUT", subject="جواب")
        self.follow = self.register("IN", tracking="NEW", subject="تعقيب")

    def test_the_whole_chain_is_shown_and_replies_join_it(self):
        referrals.link_reply(actor=self.clerk, letter=self.incoming, reply=self.reply)
        chain.link(actor=self.clerk, letter=self.reply, other=self.follow, kind="FOLLOW_UP")
        start, rows, kinds, hidden = chain.thread(self.clerk, self.incoming.pk)
        self.assertEqual({row.pk for row in rows}, {self.incoming.pk, self.reply.pk, self.follow.pk})
        self.assertEqual(kinds[self.reply.pk], ("REPLY", "out"))
        self.assertEqual(hidden, 0)
        chain.unlink(actor=self.clerk, letter=self.reply, other=self.follow)
        self.assertFalse(LetterLink.objects.filter(kind="FOLLOW_UP").exists())

    def test_linking_needs_the_code_and_hides_what_the_person_cannot_see(self):
        viewer = create_account(username="viewer")
        self.grant(viewer, codes.VIEW_LETTER)
        with self.assertRaises(Exception):
            chain.link(actor=viewer, letter=self.incoming, other=self.follow, kind="RELATED")
        chain.link(actor=self.clerk, letter=self.incoming, other=self.follow, kind="RELATED")
        policy_viewer = create_account(username="outsider")
        ArchiveLetter.objects.filter(pk=self.follow.pk).update(restricted=True)
        self.grant(policy_viewer, codes.VIEW_LETTER)
        _start, rows, _kinds, hidden = chain.thread(policy_viewer, self.incoming.pk)
        self.assertEqual([row.pk for row in rows], [self.incoming.pk])
        self.assertEqual(hidden, 1)
        with self.assertRaises(ValidationError):
            chain.link(actor=self.clerk, letter=self.incoming, other=self.incoming, kind="RELATED")


class HoldTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.grant(self.clerk, codes.VIEW_LETTER, codes.HOLD_LETTER, codes.ARCHIVE_LETTER, codes.DISPOSE_LETTER)
        self.letter = self.register("IN", tracking="NEW", letter_date=datetime.date(2010, 1, 1))
        RetentionRule.objects.create(name="عام", years=5, action="DESTROY")
        lifecycle.archive_letter(actor=self.clerk, letter=self.letter)

    def test_a_hold_stops_disposal_until_released(self):
        policy.set_hold(actor=self.clerk, letter=self.letter, hold=True, reason="الدعوى 12/2026")
        self.assertEqual(policy.due_for_disposal(self.clerk), [])
        with self.assertRaises(ValidationError):
            policy.dispose(actor=self.clerk, letter=self.letter, reason="انتهاء المدة", reference="م/2")
        policy.set_hold(actor=self.clerk, letter=self.letter, hold=False, reason="حُسمت الدعوى")
        self.assertEqual(len(policy.due_for_disposal(self.clerk)), 1)
        self.assertEqual(ArchiveEvent.objects.filter(letter=self.letter, kind="HOLD").count(), 2)

    def test_holding_needs_its_code_and_a_reason(self):
        other = create_account(username="other")
        self.grant(other, codes.VIEW_LETTER)
        with self.assertRaises(Exception):
            policy.set_hold(actor=other, letter=self.letter, hold=True, reason="x")
        with self.assertRaises(ValidationError):
            policy.set_hold(actor=self.clerk, letter=self.letter, hold=True, reason=" ")


class QrAndTasksTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.grant(self.clerk, codes.VIEW_LETTER)
        self.letter = self.register("IN", tracking="NEW", subject="جدول الملاك")

    def test_qr_points_to_the_letter_page_for_viewers_only(self):
        api = APIClient()
        api.force_authenticate(self.clerk)
        response = api.get(f"/api/archive/letters/{self.letter.pk}/qr/", {"base": "http://localhost:3000"})
        self.assertEqual(response.status_code, 200)
        self.assertIn(b"<svg", response.content)
        self.assertEqual(api.get(f"/api/archive/letters/{self.letter.pk}/qr/", {"base": "javascript:x"}).status_code, 400)
        api.force_authenticate(create_account(username="nobody"))
        self.assertEqual(api.get(f"/api/archive/letters/{self.letter.pk}/qr/", {"base": "http://x"}).status_code, 404)

    def test_tasks_see_archive_letters_through_the_app_registry(self):
        from apps.assignments import links

        self.assertEqual(links.find(self.clerk, links.ARCHIVE, self.letter.pk), self.letter)
        self.assertIsNone(links.find(create_account(username="nobody2"), links.ARCHIVE, self.letter.pk))
        found = links.search(self.clerk, links.ARCHIVE, "الملاك")
        self.assertEqual(found[0]["url"], f"/archive/{self.letter.pk}")
