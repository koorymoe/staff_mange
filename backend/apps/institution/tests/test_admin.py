from datetime import date

from django.test import TestCase
from django.urls import reverse

from apps.accounts.models import User
from apps.institution.models import Institution, InstitutionLeadership
from apps.institution.services import appoint_institution_leader, end_institution_leadership

from .helpers import institution, institution_type, position

MODELS = ("institutiontype", "institutionleadershipposition", "institution", "institutionleadership")


def url(model, view, *args):
    return reverse(f"admin:institution_{model}_{view}", args=args)


class InstitutionAdminTestCase(TestCase):
    def setUp(self):
        self.client.force_login(User.objects.create_superuser(username="root", password="Asbat-Admin-2026"))
        self.institution = institution(institution_type())
        self.president = position()

    def appoint_form(self, start, name="الرئيس"):
        return {
            "institution": self.institution.pk,
            "position": self.president.pk,
            "full_name_ar": name,
            "full_name_en": "",
            "start_date": start,
        }


class PagesTests(InstitutionAdminTestCase):
    def test_pages_render(self):
        appoint_institution_leader(
            institution=self.institution, position=self.president, start_date=date(2020, 1, 1), full_name_ar="أ"
        )
        for model in MODELS:
            with self.subTest(model=model):
                self.assertEqual(self.client.get(url(model, "changelist")).status_code, 200)
                self.assertEqual(self.client.get(url(model, "add")).status_code, 200)
        self.assertEqual(self.client.get(url("institution", "change", self.institution.pk)).status_code, 200)


class DeletionTests(InstitutionAdminTestCase):
    def test_institution_cannot_be_deleted(self):
        self.assertEqual(self.client.get(url("institution", "delete", self.institution.pk)).status_code, 403)
        self.client.post(url("institution", "delete", self.institution.pk), {"post": "yes"})
        self.client.post(url("institution", "changelist"), {"action": "delete_selected", "_selected_action": [self.institution.pk]})
        self.assertTrue(Institution.objects.filter(pk=self.institution.pk).exists())

    def test_leadership_cannot_be_deleted(self):
        term = appoint_institution_leader(
            institution=self.institution, position=self.president, start_date=date(2020, 1, 1), full_name_ar="أ"
        )
        self.assertEqual(self.client.get(url("institutionleadership", "delete", term.pk)).status_code, 403)
        self.client.post(url("institutionleadership", "delete", term.pk), {"post": "yes"})
        self.assertTrue(InstitutionLeadership.objects.filter(pk=term.pk).exists())


class LeadershipEditingTests(InstitutionAdminTestCase):
    def test_adding_appoints_and_closes_the_current_term(self):
        self.assertEqual(self.client.post(url("institutionleadership", "add"), self.appoint_form("2020-01-01", "أ")).status_code, 302)
        self.assertEqual(self.client.post(url("institutionleadership", "add"), self.appoint_form("2024-01-01", "ب")).status_code, 302)
        first, second = InstitutionLeadership.objects.order_by("start_date")
        self.assertEqual((first.end_date, second.end_date), (date(2023, 12, 31), None))

    def test_a_successor_starting_too_early_is_a_form_error(self):
        self.client.post(url("institutionleadership", "add"), self.appoint_form("2020-01-01"))
        response = self.client.post(url("institutionleadership", "add"), self.appoint_form("2019-01-01"))
        self.assertEqual(response.status_code, 200)
        self.assertIn("start_date", response.context["adminform"].form.errors)
        self.assertEqual(InstitutionLeadership.objects.count(), 1)

    def test_a_missing_name_is_a_form_error(self):
        response = self.client.post(url("institutionleadership", "add"), self.appoint_form("2020-01-01", ""))
        self.assertEqual(response.status_code, 200)
        self.assertFalse(InstitutionLeadership.objects.exists())

    def test_open_term_offers_only_the_end_date(self):
        term = appoint_institution_leader(
            institution=self.institution, position=self.president, start_date=date(2020, 1, 1), full_name_ar="أ"
        )
        form = self.client.get(url("institutionleadership", "change", term.pk)).context["adminform"].form
        self.assertEqual(set(form.fields), {"end_date"})

        self.client.post(
            url("institutionleadership", "change", term.pk),
            {"end_date": "2022-06-30", "full_name_ar": "تغيير", "start_date": "2010-01-01"},
        )
        term.refresh_from_db()
        self.assertEqual((term.end_date, term.full_name_ar, term.start_date), (date(2022, 6, 30), "أ", date(2020, 1, 1)))

    def test_end_date_before_start_is_a_form_error(self):
        term = appoint_institution_leader(
            institution=self.institution, position=self.president, start_date=date(2020, 1, 1), full_name_ar="أ"
        )
        response = self.client.post(url("institutionleadership", "change", term.pk), {"end_date": "2019-01-01"})
        self.assertEqual(response.status_code, 200)
        term.refresh_from_db()
        self.assertIsNone(term.end_date)

    def test_ended_term_is_fully_read_only(self):
        term = appoint_institution_leader(
            institution=self.institution, position=self.president, start_date=date(2020, 1, 1), full_name_ar="أ"
        )
        end_institution_leadership(leadership=term, end_date=date(2022, 6, 30))
        form = self.client.get(url("institutionleadership", "change", term.pk)).context["adminform"].form
        self.assertEqual(set(form.fields), set())
        self.client.post(url("institutionleadership", "change", term.pk), {"end_date": "2023-01-01"})
        term.refresh_from_db()
        self.assertEqual(term.end_date, date(2022, 6, 30))

    def test_institution_page_shows_history_without_editing_it(self):
        appoint_institution_leader(
            institution=self.institution, position=self.president, start_date=date(2020, 1, 1), full_name_ar="أ"
        )
        inline = self.client.get(url("institution", "change", self.institution.pk)).context["inline_admin_formsets"][1]
        self.assertFalse(inline.has_add_permission)
        self.assertFalse(inline.formset.can_delete)
        self.assertEqual(set(inline.formset.forms[0].fields) - {"id", "institution"}, set())
