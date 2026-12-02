from django.core.exceptions import ValidationError
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account

from .. import codes
from ..models import ArchiveLetter, ExternalParty, LetterTemplate, LetterType
from ..services import letters, policy, search
from .base import ArchiveFixture


class TemplateTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.dean = create_account(username="dean")
        self.grant(self.clerk, codes.VIEW_LETTER, codes.REGISTER_OUTGOING, codes.CHANGE_LETTER, codes.PRINT_LETTER,
                   codes.MANAGE_SETTINGS)
        self.grant(self.dean, codes.APPROVE_OUTGOING)
        self.party = ExternalParty.objects.create(name_ar="وزارة التعليم العالي", name_en="MoHE", kind="MINISTRY")

    def test_the_body_fills_number_date_party_and_signatory_when_printed(self):
        letter = self.register("OUT", subject="تأييد استمرارية", party=self.party, signatory=self.dean, signatory_title="العميد",
                               body="إلى/ {{party}}\\nالعدد: {{number}}\\nم/ {{subject}}\\n{{signatory_title}} {{signatory}}")
        text = policy.render_body(letter)
        self.assertIn(letter.registry_number, text)
        self.assertIn("وزارة التعليم العالي", text)
        self.assertIn("العميد dean", text)
        _letter, stamp = policy.print_letter(actor=self.clerk, letter=letter)
        self.assertEqual(stamp["body"], text)

    def test_only_an_authorised_signatory_is_accepted(self):
        letter = self.register("OUT", subject="كتاب")
        with self.assertRaises(ValidationError):
            letters.update_letter(actor=self.clerk, letter=letter, signatory=create_account(username="nobody"))
        letters.update_letter(actor=self.clerk, letter=letter, signatory=self.dean)
        letter.refresh_from_db()
        self.assertEqual(letter.signatory, self.dean)

    def test_templates_are_listed_to_registrars_and_managed_by_settings(self):
        LetterTemplate.objects.create(code="support", name="تأييد", body="نص {{number}}", subject="تأييد")
        LetterTemplate.objects.create(code="old", name="قديم", body="x", is_active=False)
        api = APIClient()
        api.force_authenticate(self.clerk)
        self.assertEqual([row["code"] for row in api.get("/api/archive/templates/").data], ["support"])
        self.assertEqual(len(api.get("/api/archive/templates/", {"all": 1}).data), 2)
        created = api.post("/api/archive/templates/", {"code": "thanks", "name": "شكر", "body": "نص"}, format="json")
        self.assertEqual(created.status_code, 201, created.data)
        api.force_authenticate(self.dean)
        self.assertEqual(api.get("/api/archive/templates/").status_code, 403)


class SuggestTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.grant(self.clerk, codes.VIEW_LETTER)
        self.kind = LetterType.objects.create(code="budget", name_ar="مالية", applies_to="BOTH")
        for subject in ("طلب الموازنة السنوية للكلية", "الموازنة السنوية للعام القادم", "تعديل الموازنة السنوية"):
            letter = self.register("IN", subject=subject, letter_type=self.kind)
            search.refresh(letter)

    def test_suggests_the_most_common_type_of_similar_letters(self):
        found = search.suggest(letters.visible_letters(self.clerk), subject="مقترح الموازنة السنوية 2027")
        self.assertEqual(found["based_on"], 3)
        self.assertEqual(found["letter_type"], {"id": self.kind.pk, "share": 100})
        api = APIClient()
        api.force_authenticate(self.clerk)
        self.assertEqual(api.get("/api/archive/letters/suggest/", {"subject": "الموازنة السنوية"}).data["letter_type"]["id"], self.kind.pk)
        self.assertEqual(search.suggest(letters.visible_letters(self.clerk), subject="موضوع مختلف تماماً"), {"based_on": 0})


class FinderTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.grant(self.clerk, codes.VIEW_LETTER)
        self.letter = self.register("IN", subject="عقد صيانة المختبرات")
        search.refresh(self.letter)

    def test_one_search_returns_what_each_source_shows(self):
        api = APIClient()
        api.force_authenticate(self.clerk)
        results = api.get("/api/finder/", {"q": "صيانه المختبرات"}).data["results"]
        self.assertEqual([row["id"] for row in results["archive"]], [self.letter.pk])
        self.assertEqual(set(results), {"archive", "tasks", "activities", "commendations"})
        api.force_authenticate(create_account(username="stranger"))
        self.assertEqual(api.get("/api/finder/", {"q": "المختبرات"}).data["results"]["archive"], [])
        self.assertEqual(ArchiveLetter.objects.count(), 1)
