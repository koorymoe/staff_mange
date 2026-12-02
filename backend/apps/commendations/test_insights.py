import datetime
from unittest import mock

from django.core.exceptions import ValidationError
from django.test import TestCase
from django.utils import timezone
from rest_framework.test import APIClient

from apps.audit.models import AuditLog
from apps.workflow.services.runtime import take_action

from . import insights, services
from .tests import API, A, D, World, pdf


class Insights(World):
    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def approved(self, users, number, days_ago=10, actor=None):
        item = self.create(actor=actor, users=users, reference_number=number, upload=pdf(extra=number.encode()),
                           letter_date=D.today() - datetime.timedelta(days=days_ago))
        services.submit(actor=actor or self.registrar, commendation=item)
        take_action(task=self.review_task(item), action=A.APPROVE, actor=self.head)
        item.refresh_from_db()
        return item


class AudienceTests(Insights, TestCase):
    def setUp(self):
        self.make_world()

    def test_all_staff_means_every_staff_member_the_registrar_reaches_and_no_one_else(self):
        ids = insights.audience(self.registrar, scope=insights.ALL)
        self.assertEqual(sorted(ids), sorted(u.pk for u in (self.registrar, self.head, self.alice, self.bob)))
        self.assertNotIn(self.carol.pk, ids)
        self.assertIn(self.carol.pk, insights.audience(self.root_user, scope=insights.ALL))

    def test_a_unit_and_its_subunits(self):
        with self.assertRaises(ValidationError):
            insights.audience(self.registrar, scope=insights.UNIT, unit_id=self.college.pk)
        self.assertEqual(len(insights.audience(self.registrar, scope=insights.UNIT, unit_id=self.college.pk, include_subunits=True)), 4)
        self.assertEqual(sorted(insights.audience(self.root_user, scope=insights.UNIT, unit_id=self.it.pk)), [self.carol.pk])

    def test_one_letter_for_all_staff_through_the_api_lists_each_of_them(self):
        body = {"kind": self.kind.pk, "title": "شكر للجميع", "reason": "سبب", "issuer_party": self.party.pk,
                "letter_date": str(D.today()), "registering_unit": self.finance.pk, "recipient_scope": "all", "file": pdf()}
        created = self.client_for(self.registrar).post(API, body, format="multipart")
        self.assertEqual(created.status_code, 201, created.content)
        self.assertEqual(len(created.json()["recipients"]), 4)
        nobody = self.client_for(self.registrar).post(API, {**body, "recipient_scope": "unit", "recipient_unit": self.it.pk,
                                                             "file": pdf(extra=b"x")}, format="multipart")
        self.assertEqual(nobody.status_code, 400)


class TimelineAndDelayTests(Insights, TestCase):
    def setUp(self):
        self.make_world()

    def test_the_timeline_shows_who_did_what_in_order_with_reasons(self):
        item = self.create(users=[self.alice], upload=pdf())
        services.submit(actor=self.registrar, commendation=item)
        take_action(task=self.review_task(item), action=A.RETURN, actor=self.head, comment="صحّح السبب")
        services.update(actor=self.registrar, commendation=item, values={"reason": "سبب مصحّح"})
        services.submit(actor=self.registrar, commendation=item)
        take_action(task=self.review_task(item), action=A.APPROVE, actor=self.head)
        codes = [row["code"] for row in insights.timeline(item)]
        self.assertEqual(codes[0], "registered")
        self.assertIn("submitted", codes)
        self.assertIn("action:RETURN", codes)
        self.assertIn("edited", codes)
        self.assertEqual(codes[-1], "state:APPROVED")
        returned = next(row for row in insights.timeline(item) if row["code"] == "action:RETURN")
        self.assertEqual(returned["note"], "صحّح السبب")
        detail = self.client_for(self.registrar).get(f"{API}{item.pk}/").json()
        self.assertEqual(len(detail["timeline"]), len(insights.timeline(item)))

    def test_late_letters_are_flagged_and_counted(self):
        item = self.create(users=[self.alice], upload=pdf())
        services.submit(actor=self.registrar, commendation=item)
        client = self.client_for(self.registrar)
        body = client.get(API).json()
        self.assertEqual((body["stats"]["overdue"], body["results"][0]["live"]["overdue"]), (0, False))
        self.assertIsNotNone(self.review_task(item).due_at)
        later = timezone.now() + datetime.timedelta(days=30)
        with mock.patch("apps.commendations.insights.timezone.now", return_value=later):
            body = client.get(API).json()
            self.assertEqual((body["stats"]["overdue"], body["results"][0]["live"]["overdue"]), (1, True))
            self.assertEqual(client.get(API, {"overdue": "true"}).json()["count"], 1)
            self.assertTrue(client.get(f"{API}{item.pk}/").json()["live"]["overdue"])


class PeopleAndReportTests(Insights, TestCase):
    def setUp(self):
        self.make_world()
        self.one = self.approved([self.alice, self.bob], "1", days_ago=400)
        self.two = self.approved([self.alice], "2", days_ago=20)
        from .codes import VIEW_REPORTS

        self.grant(self.registrar, self.role("reports", [VIEW_REPORTS]), "UNIT", organisation_unit=self.finance)

    def test_a_staff_members_record_lists_their_letters_within_scope_only(self):
        client = self.client_for(self.registrar)
        people = {row["id"]: row["approved"] for row in client.get(f"{API}people/").json()["results"]}
        self.assertEqual((people[self.alice.pk], people[self.bob.pk]), (2, 1))
        self.assertNotIn(self.carol.pk, people)
        record = client.get(f"{API}people/{self.alice.pk}/").json()
        self.assertEqual(([row["id"] for row in record["results"]], record["stats"]["approved"]), ([self.two.pk, self.one.pk], 2))
        self.assertEqual(record["stats"]["recorded_months"], 2)
        self.assertEqual(client.get(f"{API}people/{self.carol.pk}/").status_code, 404)
        self.assertEqual(self.client_for(self.outsider).get(f"{API}people/").status_code, 403)

    def test_reports_group_by_year_kind_issuer_unit_and_employee(self):
        body = self.client_for(self.registrar).get(f"{API}reports/").json()
        self.assertEqual(body["totals"], {"letters": 2, "recipients": 3, "employees": 2})
        self.assertEqual(sum(row["count"] for row in body["by_year"]), 2)
        self.assertEqual(body["by_kind"][0]["count"], 2)
        self.assertEqual(body["by_issuer"][0]["key"], f"P:{self.party.pk}")
        self.assertEqual(body["by_unit"][0], {"id": self.finance.pk, "name_ar": "المالية", "name_en": "Finance", "count": 3})
        self.assertEqual(body["by_employee"][0]["id"], self.alice.pk)
        year = self.two.letter_date.year
        self.assertEqual(self.client_for(self.registrar).get(f"{API}reports/", {"year": year}).json()["totals"]["letters"],
                         len({self.two.pk, *([self.one.pk] if self.one.letter_date.year == year else [])}))
        self.assertEqual(self.client_for(self.outsider).get(f"{API}reports/").status_code, 403)

    def test_export_is_a_utf8_csv_one_row_per_recipient_and_is_audited(self):
        response = self.client_for(self.registrar).get(f"{API}reports/export/")
        self.assertEqual(response.status_code, 200)
        text = response.content.decode("utf-8")
        self.assertTrue(text.startswith("﻿"))
        lines = [line for line in text.splitlines() if line.strip()]
        self.assertEqual(len(lines), 1 + 3)
        self.assertIn("الموظف", lines[0])
        self.assertTrue(AuditLog.objects.filter(actor=self.registrar, changes__event="commendations_exported", changes__rows=3).exists())


class SmarterDuplicateTests(Insights, TestCase):
    def setUp(self):
        self.make_world()
        self.first = self.create(users=[self.alice, self.bob], reference_number="123/ب/4", upload=pdf())

    def possible(self, **extra):
        from . import duplicates
        from .normalize import issuer_key, reference_key

        values = {"reference_number": "", "letter_date": self.first.letter_date, "users": [self.carol.pk], "title": "عنوان مختلف تماماً"}
        values.update(extra)
        return duplicates.find(issuer_key=extra.get("issuer", issuer_key(party_id=self.party.pk)), reference_key=reference_key(values["reference_number"]),
                               letter_date=values["letter_date"], kind_id=self.kind.pk, user_ids=values["users"], title=values["title"])["possible"]

    def test_the_same_digits_written_differently_are_a_similar_number_with_a_score_and_reasons(self):
        rows = self.possible(reference_number="ب1234")
        self.assertEqual([row["id"] for row in rows], [self.first.pk])
        self.assertEqual(rows[0]["code"], "similar_number")
        self.assertIn("same_issuer", rows[0]["reasons"])
        self.assertGreaterEqual(rows[0]["score"], 45)

    def test_shared_recipients_on_a_close_date_are_reported_with_how_many(self):
        rows = self.possible(users=[self.alice.pk, self.bob.pk], letter_date=self.first.letter_date + datetime.timedelta(days=3))
        self.assertEqual((rows[0]["id"], rows[0]["shared_recipients"]), (self.first.pk, 2))
        self.assertIn("shared_recipients", rows[0]["reasons"])

    def test_same_issuer_date_and_title_alone_are_not_a_resemblance(self):
        self.assertEqual(self.possible(title=self.first.title), [])


class FinerPermissionTests(Insights, TestCase):
    """العرض لا يكفي لفتح الوثائق ولا لرؤية التقارير: لكلٍّ رمزه."""

    def setUp(self):
        self.make_world()
        self.item = self.create(users=[self.alice], upload=pdf())

    def test_viewing_a_letter_does_not_open_its_document_until_granted(self):
        from .codes import VIEW_ATTACHMENT

        client = self.client_for(self.registrar)
        self.assertEqual(client.get(f"{API}{self.item.pk}/").status_code, 200)
        self.assertFalse(client.get(f"{API}{self.item.pk}/").json()["can_open_file"])
        before = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=self.registrar).count()
        self.assertEqual(client.get(f"{API}{self.item.pk}/file/").status_code, 403)
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=self.registrar).count(), before + 1)
        self.grant(self.registrar, self.role("documents", [VIEW_ATTACHMENT]), "UNIT", organisation_unit=self.finance)
        self.assertEqual(client.get(f"{API}{self.item.pk}/file/").status_code, 200)
        self.assertEqual(self.client_for(self.outsider).get(f"{API}{self.item.pk}/file/").status_code, 404)

    def test_the_reviewer_opens_the_document_of_the_letter_waiting_for_them(self):
        services.submit(actor=self.registrar, commendation=self.item)
        self.assertEqual(self.client_for(self.head).get(f"{API}{self.item.pk}/file/").status_code, 200)

    def test_reports_need_their_own_permission(self):
        self.assertEqual(self.client_for(self.registrar).get(f"{API}reports/").status_code, 403)
        self.assertEqual(self.client_for(self.registrar).get(f"{API}reports/export/").status_code, 403)


class SearchAndHistoryTests(Insights, TestCase):
    def setUp(self):
        self.make_world()
        self.item = self.create(users=[self.alice], reference_number="٤٥/ج", reason="إنجاز مشروع الأرشفة الإلكترونية", upload=pdf())
        self.other = self.create(users=[self.bob], reference_number="99", reason="سبب آخر", upload=pdf(extra=b"2"),
                                 letter_date=D.today() - datetime.timedelta(days=300))

    def ids(self, **params):
        return [row["id"] for row in self.client_for(self.registrar).get(API, params).json()["results"]]

    def test_search_by_number_phrase_employee_year_unit_and_kind(self):
        self.assertEqual(self.ids(number="45/ج"), [self.item.pk])
        self.assertEqual(self.ids(reason="الأرشفة"), [self.item.pk])
        self.assertEqual(self.ids(employee=str(self.bob.pk)), [self.other.pk])
        self.assertEqual(self.ids(year=str(self.other.letter_date.year), employee="bob"), [self.other.pk])
        self.assertEqual(sorted(self.ids(unit=str(self.finance.pk))), sorted([self.item.pk, self.other.pk]))
        self.assertEqual(sorted(self.ids(kind=str(self.kind.pk), issuer=f"P:{self.party.pk}")), sorted([self.item.pk, self.other.pk]))
        self.assertEqual(self.ids(q="الإلكترونية"), [self.item.pk])

    def test_the_history_keeps_old_and_new_values_of_every_edit(self):
        services.update(actor=self.registrar, commendation=self.item, values={"title": "عنوان جديد"})
        services.update(actor=self.registrar, commendation=self.item, values={"title": "عنوان ثالث"})
        edits = [row for row in insights.timeline(self.item) if row["code"] == "edited"]
        self.assertEqual([edit["changes"] for edit in edits], [
            [{"field": "title", "old": "شكر على الجهود", "new": "عنوان جديد"}],
            [{"field": "title", "old": "عنوان جديد", "new": "عنوان ثالث"}],
        ])

    def test_preview_the_audience_before_saving(self):
        body = self.client_for(self.registrar).get(f"{API}audience/", {"scope": "unit", "unit": self.finance.pk}).json()
        self.assertEqual(body["count"], 4)
        self.assertEqual(len(body["people"]), 4)
        self.assertEqual(self.client_for(self.registrar).get(f"{API}audience/", {"scope": "unit", "unit": self.it.pk}).status_code, 400)
