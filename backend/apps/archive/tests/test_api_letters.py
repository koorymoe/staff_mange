import datetime
import uuid

from django.test import TestCase
from rest_framework.test import APIClient

from apps.audit.models import AuditLog

from .. import codes
from ..models import ArchiveLetter, Category, ExternalParty, LetterType
from ..services import files, letters
from .test_files import isolate_media, pdf_bytes, upload
from .test_letters import SUBJECT, LettersFixture

D = datetime.date
LIST = "/api/archive/letters/"
CLERK_CODES = (codes.REGISTER_INCOMING, codes.REGISTER_OUTGOING, codes.VIEW_LETTER, codes.ADD_FILE,
               codes.REPLACE_FILE)


def detail(pk):
    return f"{LIST}{pk}/"


class LetterApiFixture(LettersFixture):
    def make_api_world(self):
        isolate_media(self)
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", *CLERK_CODES, at=self.dept)
        self.party = ExternalParty.objects.create(name_ar="وزارة التعليم العالي", kind="MINISTRY")
        self.kind = LetterType.objects.create(code="circular", name_ar="تعميم")
        self.category = Category.objects.create(code="admin", name_ar="إداري")
        self.incoming = self.registered(subject="طلب نقل موظف", party=self.party, letter_type=self.kind,
                                        category=self.category, letter_date=D(2026, 3, 1), external_reference="M/55")
        self.outgoing = self.registered(direction="OUT", subject="جواب الوزارة", letter_date=D(2026, 5, 9))
        self.draft_letter = self.draft(self.clerk, subject="مسودة خاصة")
        self.attachment = files.add_file(actor=self.clerk, letter=self.incoming, upload=upload(),
                                         upload_id=uuid.uuid4())
        sibling_clerk = self.person("sibling.clerk", "UNIT", *CLERK_CODES, at=self.other)
        self.sibling_letter = self.registered(actor=sibling_clerk, owning_unit=self.other, subject="كتاب الوحدة الشقيقة")

    def registered(self, actor=None, **fields):
        actor = actor or self.clerk
        return letters.register_letter(actor=actor, letter=self.draft(actor, **fields))

    def draft(self, actor, *, subject=SUBJECT, **fields):
        fields.setdefault("owning_unit", self.dept)
        return letters.create_draft(actor=actor, direction=fields.pop("direction", "IN"), client_request_id=uuid.uuid4(),
                                    organisation=self.organisation, confidentiality=self.levels["normal"],
                                    subject=subject, **fields)

    def client_for(self, user):
        client = APIClient()
        client.force_authenticate(user)
        return client

    def ids(self, response):
        return [row["id"] for row in response.data["results"]]


class AccessTests(LetterApiFixture, TestCase):
    def setUp(self):
        self.make_api_world()

    # --- المصادقة والنطاق ---
    def test_both_routes_need_a_signed_in_account(self):
        anonymous = APIClient()
        for path in (LIST, detail(self.incoming.pk)):
            with self.subTest(path=path):
                self.assertEqual(anonymous.get(path).status_code, 401)

    def test_the_list_shows_only_letters_in_scope_and_own_drafts(self):
        response = self.client_for(self.clerk).get(LIST)
        self.assertEqual(response.status_code, 200)
        self.assertEqual(set(self.ids(response)), {self.incoming.pk, self.outgoing.pk, self.draft_letter.pk})

    def test_a_colleague_does_not_see_the_draft_and_a_parent_sees_both_units(self):
        colleague = self.person("colleague", "UNIT", *CLERK_CODES, at=self.dept)
        self.assertNotIn(self.draft_letter.pk, self.ids(self.client_for(colleague).get(LIST)))
        parent = self.person("parent", "SUBTREE", codes.VIEW_LETTER, at=self.college)
        self.assertEqual(set(self.ids(self.client_for(parent).get(LIST))),
                         {self.incoming.pk, self.outgoing.pk, self.sibling_letter.pk})

    def test_a_letter_without_a_unit_is_out_of_unit_scope(self):
        global_clerk = self.person("global.clerk", "GLOBAL", codes.REGISTER_INCOMING, codes.VIEW_LETTER)
        unitless = letters.register_letter(actor=global_clerk, letter=letters.create_draft(
            actor=global_clerk, direction="IN", client_request_id=uuid.uuid4(), organisation=self.bare,
            confidentiality=self.levels["normal"], subject="بلا وحدة"))
        self.assertNotIn(unitless.pk, self.ids(self.client_for(self.clerk).get(LIST)))
        self.assertEqual(self.client_for(self.clerk).get(detail(unitless.pk)).status_code, 404)
        self.assertEqual(self.client_for(global_clerk).get(detail(unitless.pk)).status_code, 200)

    def test_confidential_letters_need_their_level(self):
        ArchiveLetter.objects.filter(pk=self.incoming.pk).update(confidentiality=self.levels["confidential"])
        client = self.client_for(self.clerk)
        self.assertNotIn(self.incoming.pk, self.ids(client.get(LIST)))
        self.assertEqual(client.get(detail(self.incoming.pk)).status_code, 404)
        self.scoped(self.clerk, "UNIT", codes.VIEW_CONFIDENTIAL, organisation_unit=self.dept)
        self.assertIn(self.incoming.pk, self.ids(client.get(LIST)))
        self.assertEqual(client.get(detail(self.incoming.pk)).data["confidentiality"]["code"], "confidential")

    # --- 404 موحّد ---
    def test_hidden_foreign_draft_and_missing_letters_answer_identically(self):
        colleague = self.person("colleague", "UNIT", *CLERK_CODES, at=self.dept)
        client = self.client_for(colleague)
        responses = [client.get(detail(pk)) for pk in (self.sibling_letter.pk, self.draft_letter.pk, 999999999)]
        self.assertEqual({response.status_code for response in responses}, {404})
        self.assertEqual(len({response.content for response in responses}), 1)
        self.assertFalse(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=colleague).exists())

    def test_ids_that_are_not_small_numbers_never_reach_the_database(self):
        client = self.client_for(self.clerk)
        for path in (f"{LIST}abc/", f"{LIST}{'9' * 30}/"):
            with self.subTest(path=path):
                self.assertEqual(client.get(path).status_code, 404)


class DetailTests(LetterApiFixture, TestCase):
    def setUp(self):
        self.make_api_world()

    # --- التفاصيل ---
    def test_detail_shows_the_letter_its_current_files_and_no_storage_details(self):
        response = self.client_for(self.clerk).get(detail(self.incoming.pk))
        self.assertEqual(response.status_code, 200)
        data = response.data
        self.assertEqual((data["registry_number"], data["party"]["id"], data["letter_type"]["code"]),
                         (self.incoming.registry_number, self.party.pk, "circular"))
        self.assertEqual([row["id"] for row in data["files"]], [self.attachment.pk])
        self.assertEqual(data["files_count"], 1)
        body = response.content.decode()
        self.assertNotIn(self.attachment.file.name, body)
        for leak in ("archive-private", "/media/", "http://", "https://", '"file"', '"url"'):
            self.assertNotIn(leak, body)

    def test_replaced_versions_are_not_listed_as_current(self):
        new = files.replace_file(actor=self.clerk, attachment=self.attachment, upload=upload("c.pdf", pdf_bytes(2)),
                                 upload_id=uuid.uuid4(), reason="تصحيح")
        data = self.client_for(self.clerk).get(detail(self.incoming.pk)).data
        self.assertEqual([row["id"] for row in data["files"]], [new.pk])

    def test_each_detail_read_is_audited_once_and_lists_are_not(self):
        client = self.client_for(self.clerk)
        client.get(LIST)
        self.assertFalse(AuditLog.objects.filter(changes__event="letter_viewed").exists())
        client.get(detail(self.incoming.pk))
        entries = AuditLog.objects.filter(changes__event="letter_viewed", target_object_id=self.incoming.pk)
        self.assertEqual(entries.count(), 1)
        self.assertNotIn(SUBJECT, str(entries.get().changes))

    def test_the_owner_reads_their_own_draft(self):
        response = self.client_for(self.clerk).get(detail(self.draft_letter.pk))
        self.assertEqual((response.status_code, response.data["state"]), (200, "DRAFT"))


class FilterTests(LetterApiFixture, TestCase):
    def setUp(self):
        self.make_api_world()
        self.client = self.client_for(self.clerk)

    def found(self, **params):
        response = self.client.get(LIST, params)
        self.assertEqual(response.status_code, 200, response.data)
        return set(self.ids(response))

    # --- الفلاتر ---
    def test_each_filter_narrows_the_visible_letters(self):
        self.assertEqual(self.found(direction="OUT"), {self.outgoing.pk})
        self.assertEqual(self.found(state="DRAFT"), {self.draft_letter.pk})
        self.assertEqual(self.found(party=self.party.pk), {self.incoming.pk})
        self.assertEqual(self.found(letter_type=self.kind.pk), {self.incoming.pk})
        self.assertEqual(self.found(category=self.category.pk), {self.incoming.pk})
        self.assertEqual(self.found(owning_unit=self.dept.pk), {self.incoming.pk, self.outgoing.pk, self.draft_letter.pk})
        self.assertEqual(self.found(date_from="2026-04-01"), {self.outgoing.pk})
        self.assertEqual(self.found(date_to="2026-04-01"), {self.incoming.pk})
        self.assertEqual(self.found(search="M/55"), {self.incoming.pk})
        self.assertEqual(self.found(search="نقل"), {self.incoming.pk})
        self.assertEqual(self.found(search=self.outgoing.registry_number), {self.outgoing.pk})

    def test_filters_never_reach_letters_outside_scope(self):
        self.assertEqual(self.found(owning_unit=self.other.pk), set())
        self.assertEqual(self.found(search="الشقيقة"), set())

    def test_invalid_values_are_400(self):
        for params in ({"direction": "SIDEWAYS"}, {"state": "LOST"}, {"party": "x"}, {"category": "-1"},
                       {"date_from": "13/13/2026"}, {"date_from": "2026-05-01", "date_to": "2026-01-01"},
                       {"ordering": "subject"}, {"search": "x" * 101}):
            with self.subTest(params=params):
                response = self.client.get(LIST, params)
                self.assertEqual(response.status_code, 400)
                self.assertTrue(set(params) & set(response.data))

    # --- الترتيب والصفحات ---
    def test_ordering(self):
        by_date = self.ids(self.client.get(LIST, {"ordering": "letter_date"}))
        self.assertEqual(by_date[:2], [self.incoming.pk, self.outgoing.pk])
        default = self.ids(self.client.get(LIST))
        self.assertEqual(default[-1], self.draft_letter.pk)

    def test_pages(self):
        for _ in range(23):
            self.draft(self.clerk)
        first = self.client.get(LIST)
        self.assertEqual((first.data["count"], len(first.data["results"])), (26, 20))
        self.assertEqual(len(self.client.get(LIST, {"page": 2}).data["results"]), 6)
        self.assertEqual(len(self.client.get(LIST, {"page_size": 500}).data["results"]), 26)
        self.assertEqual(self.client.get(LIST, {"page": 9}).status_code, 404)
