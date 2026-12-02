import datetime
import shutil
import tempfile
import threading

from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.db import IntegrityError, connection, transaction
from django.test import TestCase, TransactionTestCase, override_settings
from rest_framework.test import APIClient

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.organisation import memberships
from apps.organisation import services as organisation_services
from apps.organisation.models import MembershipType
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit
from apps.workflow.models import AssignmentStrategy, StepType, TransitionAction
from apps.workflow.services.publishing import publish_definition
from apps.workflow.services.runtime import take_action, withdraw_instance
from apps.workflow.tests.fixtures import definition, step, transition
from core.system_actor import system_actor

from . import duplicates, services
from .codes import ACKNOWLEDGE, CANCEL, COMMENDATION_CODES, REGISTER, VIEW, WORKFLOW_CODE
from .models import Commendation, CommendationIssuer, CommendationKind, CommendationRecipient
from .normalize import reference_key
from .workflow_subject import COMMENDATION

SETUP = system_actor("commendations test setup")
A = TransitionAction
D = datetime.date
PDF = b"%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n"
API = "/api/commendations/"


def pdf(name="letter.pdf", extra=b""):
    return SimpleUploadedFile(name, PDF + extra, content_type="application/pdf")


class World:
    """كلية ← (المالية، التقنيات). رئيس المالية يدقق؛ المسجّل يملك التسجيل والعرض بنطاق المالية؛ موظفان في المالية؛
    موظف في التقنيات؛ دخيل بلا شيء."""

    def make_world(self):
        root = tempfile.mkdtemp(prefix="commendations-tests-")
        self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        media = override_settings(MEDIA_ROOT=root)
        media.enable()
        self.addCleanup(media.disable)

        self.root_user = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.version = make_structure_version(make_organisation())
        kind = make_unit_type()
        self.college = unit(self.version, kind, "college", "College", "الكلية")
        self.finance = unit(self.version, kind, "finance", "Finance", "المالية", self.college)
        self.it = unit(self.version, kind, "it", "IT", "التقنيات", self.college)
        staff_type = UserType.objects.get_or_create(code="employee", defaults={"name": "موظف"})[0]
        make = lambda name: create_account(username=name, user_types=[staff_type], actor=SETUP)  # noqa: E731
        self.registrar, self.head, self.alice, self.bob, self.carol, self.outsider = (
            make(name) for name in ("registrar", "head", "alice", "bob", "carol", "outsider"))
        self.since = D.today() - datetime.timedelta(days=400)
        primary = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True, allows_multiple=False)
        for person in (self.registrar, self.head, self.alice, self.bob):
            memberships.add_membership(actor=SETUP, profile=person.profile, organisation_unit=self.finance,
                                       membership_type=primary, start_date=self.since)
        memberships.add_membership(actor=SETUP, profile=self.carol.profile, organisation_unit=self.it,
                                   membership_type=primary, start_date=self.since)
        self.head_position = organisation_services.create_position(code="finance-head", name_en="Finance head",
                                                                   unit=self.finance, is_leadership=True)
        organisation_services.assign_position(actor=SETUP, profile=self.head.profile, position=self.head_position, start_date=self.since)

        wanted = set(COMMENDATION_CODES) | {"workflow.start", "workflow.act", "workflow.view", "workflow.manage_definition",
                                             "workflow.publish_definition", "workflow.cancel_instance"}
        self.codes = {entry.code: authorization_services.create_permission(actor=SETUP, code=entry.code, name_en=entry.name_en)
                      for entry in BUSINESS_CODES if entry.code in wanted}
        self.grant(self.registrar, self.role("registrar", [REGISTER, VIEW]), "UNIT", organisation_unit=self.finance)
        self.grant(self.registrar, self.role("self-flow", ["workflow.start", "workflow.act", "workflow.view"]), "SELF")
        self.grant(self.head, self.role("reviewer", ["workflow.act"]), "UNIT", organisation_unit=self.finance)
        self.kind = CommendationKind.objects.create(code="thanks", name_en="Thanks", name_ar="شكر", seniority_months=1)
        self.party = CommendationIssuer.objects.create(code="mohe", name_ar="وزارة التعليم العالي")
        self.flow = self.review_flow()

    def role(self, code, names):
        role = authorization_services.create_role(actor=SETUP, code=code, name_en=code)
        for name in names:
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes[name])
        return role

    def grant(self, account, role, scope_type, **anchor):
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope, valid_from=self.since)

    def review_flow(self):
        flow = definition(code=WORKFLOW_CODE, subject_type=COMMENDATION.key)
        drafted = step(flow, "registered", StepType.START)
        review = step(flow, "review", StepType.APPROVAL, assignment_strategy=AssignmentStrategy.SUBJECT_UNIT_HEAD, due_days=3)
        approved, rejected, withdrawn = (step(flow, code, StepType.END) for code in ("approved", "rejected", "withdrawn"))
        transition(drafted, review, A.SUBMIT)
        transition(drafted, withdrawn, A.CANCEL)
        transition(review, approved, A.APPROVE)
        transition(review, rejected, A.REJECT, requires_comment=True)
        transition(review, drafted, A.RETURN, requires_comment=True)
        return publish_definition(definition=flow, actor=self.root_user)

    def values(self, **extra):
        base = {"kind": self.kind, "title": "شكر على الجهود", "reason": "إنجاز التدقيق السنوي", "issuer_party": self.party,
                "issuer_unit": None, "reference_number": "١٢٣/ب-٤", "letter_date": D.today() - datetime.timedelta(days=10),
                "registering_unit": self.finance}
        base.update(extra)
        return base

    def create(self, actor=None, users=None, **extra):
        upload = extra.pop("upload", None)
        acknowledge, note = extra.pop("acknowledge", False), extra.pop("note", "")
        return services.create(actor=actor or self.registrar, values=self.values(**extra), user_ids=[u.pk for u in (users or [self.alice])],
                               upload=upload, acknowledge=acknowledge, note=note)

    def review_task(self, item):
        return services.run_of(item).tasks.get(status="OPEN", step__code="review")


class NormalizeTests(TestCase):
    def test_arabic_and_latin_digits_spaces_and_separators_give_one_key(self):
        for raw in ("١٢٣/ب-٤", " 123 / ب - 4 ", "123\\ب.4", "۱۲۳_ب_۴", "123/ب/4"):
            self.assertEqual(reference_key(raw), "123/ب/4", raw)
        self.assertEqual(reference_key("0045"), "0045")
        self.assertEqual(reference_key("abc-1"), "ABC/1")
        self.assertEqual(reference_key(""), "")


class RegisterTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def test_one_letter_for_several_staff_with_their_unit_on_the_day_and_no_repeated_person(self):
        item = self.create(users=[self.alice, self.bob], upload=pdf())
        self.assertEqual((item.state, item.reference_number, item.reference_key, item.issuer_key),
                         ("DRAFT", "١٢٣/ب-٤", "123/ب/4", f"P:{self.party.pk}"))
        self.assertEqual(len(item.sha256), 64)
        self.assertEqual(sorted(item.recipients.values_list("user_id", "unit_at_issue_id")),
                         sorted([(self.alice.pk, self.finance.pk), (self.bob.pk, self.finance.pk)]))
        with self.assertRaises(IntegrityError), transaction.atomic():
            CommendationRecipient.objects.create(commendation=item, user=self.alice)
        log = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_content_type__model="commendation", target_object_id=item.pk)
        self.assertEqual(log.changes["recipients"], sorted([self.alice.pk, self.bob.pk]))

    def test_the_archive_reference_is_optional_text_without_any_link(self):
        plain = self.create(upload=pdf())
        self.assertEqual(plain.archive_reference, "")
        linked = self.create(users=[self.bob], reference_number="555", archive_reference=" IN/2026/55 ", upload=pdf(extra=b"2"),
                             letter_date=D.today() - datetime.timedelta(days=90))
        self.assertEqual(linked.archive_reference, "IN/2026/55")
        self.assertEqual(Commendation._meta.get_field("archive_reference").get_internal_type(), "CharField")

    def test_one_issuer_only_and_at_least_one_staff_member(self):
        with self.assertRaises(ValidationError):
            self.create(issuer_unit=self.college)
        with self.assertRaises(ValidationError):
            self.create(users=[self.outsider.__class__.objects.get(username="root")])

    def test_outside_the_registrar_scope_is_refused_audited_and_writes_nothing(self):
        before = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=self.registrar).count()
        with self.assertRaises(PermissionDenied):
            self.create(users=[self.carol])
        with self.assertRaises(PermissionDenied):
            self.create(registering_unit=self.it)
        with self.assertRaises(PermissionDenied):
            self.create(actor=self.outsider)
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=self.registrar).count(), before + 2)
        self.assertFalse(Commendation.objects.exists())


class DuplicateTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.first = self.create(upload=pdf())

    def test_same_issuer_number_and_date_is_certain_and_never_acknowledgeable(self):
        for number in ("123/ب/4", " ١٢٣ - ب - ٤ "):
            with self.assertRaises(services.DuplicateFound) as found:
                self.create(reference_number=number, users=[self.bob], acknowledge=True, note="مختلف")
            self.assertEqual(found.exception.kind, services.DUPLICATE)
            self.assertEqual(found.exception.rows[0]["id"], self.first.pk)
        self.assertEqual(Commendation.objects.count(), 1)

    def test_the_same_file_is_certain_even_with_another_number(self):
        with self.assertRaises(services.DuplicateFound) as found:
            self.create(reference_number="999", upload=pdf())
        self.assertEqual(found.exception.rows[0]["code"], duplicates.CONFIRMED_FILE)

    def test_the_database_refuses_a_certain_duplicate_even_without_the_service(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            Commendation.objects.create(kind=self.kind, title="x", reason="y", issuer_party=self.party, issuer_key=self.first.issuer_key,
                                        reference_key=self.first.reference_key, letter_date=self.first.letter_date,
                                        registering_unit=self.finance, registrar=self.registrar.profile)

    def test_a_cancelled_letter_no_longer_blocks(self):
        services.cancel(actor=self.root_user, commendation=self.first, reason="أُدخل خطأً")
        again = self.create(upload=pdf())
        self.assertEqual(again.reference_key, self.first.reference_key)

    def test_same_number_elsewhere_is_possible_and_needs_acknowledgement_note_and_permission(self):
        other_party = CommendationIssuer.objects.create(code="presidency", name_ar="رئاسة الجامعة")
        with self.assertRaises(services.DuplicateFound) as found:
            self.create(issuer_party=other_party, users=[self.bob])
        self.assertEqual((found.exception.kind, found.exception.rows[0]["code"]), (services.POSSIBLE, duplicates.SAME_NUMBER))
        with self.assertRaises(ValidationError):
            self.create(issuer_party=other_party, users=[self.bob], acknowledge=True, note=" ")
        with self.assertRaises(PermissionDenied):
            self.create(issuer_party=other_party, users=[self.bob], acknowledge=True, note="جهة أخرى بالرقم نفسه")
        self.grant(self.registrar, self.role("ack", [ACKNOWLEDGE]), "GLOBAL")
        item = self.create(issuer_party=other_party, users=[self.bob], acknowledge=True, note="جهة أخرى بالرقم نفسه")
        self.assertEqual((item.duplicate_acknowledged, item.duplicate_note), (True, "جهة أخرى بالرقم نفسه"))
        log = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=item.pk, target_content_type__model="commendation")
        self.assertEqual(log.changes["duplicate_acknowledged"], [self.first.pk])

    def test_without_a_number_only_file_and_similarity_are_checked(self):
        item = self.create(reference_number="", users=[self.bob], letter_date=D.today() - datetime.timedelta(days=200))
        self.assertEqual(item.reference_key, "")
        with self.assertRaises(services.DuplicateFound) as found:
            self.create(reference_number="", users=[self.bob], letter_date=D.today() - datetime.timedelta(days=195))
        self.assertEqual(found.exception.kind, services.POSSIBLE)
        self.assertEqual(found.exception.rows[0]["code"], duplicates.NEAR_DATE)

    def test_the_check_endpoint_reports_without_writing(self):
        client = APIClient()
        client.force_authenticate(self.registrar)
        body = client.post(f"{API}check/", {"kind": self.kind.pk, "issuer_party": self.party.pk, "reference_number": "123-ب-4",
                                            "letter_date": str(self.first.letter_date), "registering_unit": self.finance.pk,
                                            "recipients": [self.bob.pk], "title": "t", "reason": "r"}, format="json").json()
        self.assertEqual([row["id"] for row in body["confirmed"]], [self.first.pk])
        self.assertEqual(Commendation.objects.count(), 1)


class ReviewTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.item = self.create(users=[self.alice], upload=pdf())

    def test_submit_review_approve_and_the_letter_reaches_my_achievements(self):
        self.assertFalse(services.mine(self.alice).exists())
        services.submit(actor=self.registrar, commendation=self.item)
        self.item.refresh_from_db()
        self.assertEqual(self.item.state, "IN_REVIEW")
        self.assertFalse(services.mine(self.alice).exists())
        take_action(task=self.review_task(self.item), action=A.APPROVE, actor=self.head)
        self.item.refresh_from_db()
        self.assertEqual(self.item.state, "APPROVED")
        self.assertEqual(list(services.mine(self.alice)), [self.item])
        self.assertFalse(services.mine(self.bob).exists())
        self.assertTrue(AuditLog.objects.filter(target_content_type__model="commendation", target_object_id=self.item.pk,
                                                changes__state__new="APPROVED").exists())

    def test_a_beneficiary_who_holds_the_seat_cannot_approve_and_the_registrar_neither(self):
        own = self.create(users=[self.head], reference_number="77", upload=pdf(extra=b"own"))
        services.submit(actor=self.registrar, commendation=own)
        with self.assertRaises(PermissionDenied):
            take_action(task=self.review_task(own), action=A.APPROVE, actor=self.head)
        denial = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=self.head).latest("pk")
        self.assertEqual(denial.changes["reason"], "EXCLUDED_PROFILE")
        own.refresh_from_db()
        self.assertEqual(own.state, "IN_REVIEW")
        self.grant(self.registrar, self.role("act-finance", ["workflow.act"]), "UNIT", organisation_unit=self.finance)
        with self.assertRaises(PermissionDenied):
            take_action(task=self.review_task(own), action=A.APPROVE, actor=self.registrar)

    def test_reject_needs_a_comment_and_return_lets_the_registrar_fix_and_resubmit(self):
        services.submit(actor=self.registrar, commendation=self.item)
        take_action(task=self.review_task(self.item), action=A.RETURN, actor=self.head, comment="صحّح التاريخ")
        self.assertTrue(services.editable(self.item, self.registrar))
        services.update(actor=self.registrar, commendation=self.item, values={"title": "شكر مصحّح"})
        services.submit(actor=self.registrar, commendation=self.item)
        with self.assertRaises(ValidationError):
            take_action(task=self.review_task(self.item), action=A.REJECT, actor=self.head)
        take_action(task=self.review_task(self.item), action=A.REJECT, actor=self.head, comment="غير مستوفٍ")
        self.item.refresh_from_db()
        self.assertEqual((self.item.state, self.item.title), ("REJECTED", "شكر مصحّح"))
        with self.assertRaises(ValidationError):
            services.update(actor=self.registrar, commendation=self.item, values={"title": "x"})

    def test_withdrawing_the_run_returns_the_letter_to_draft(self):
        services.submit(actor=self.registrar, commendation=self.item)
        withdraw_instance(instance=services.run_of(self.item), actor=self.registrar)
        self.item.refresh_from_db()
        self.assertEqual(self.item.state, "DRAFT")

    def test_no_published_workflow_refuses_submission(self):
        from unittest import mock

        other = self.create(reference_number="88", users=[self.bob], upload=pdf(extra=b"88"),
                            letter_date=D.today() - datetime.timedelta(days=120))
        with mock.patch.object(services, "WORKFLOW_CODE", "missing"), self.assertRaises(ValidationError):
            services.submit(actor=self.registrar, commendation=other)
        other.refresh_from_db()
        self.assertEqual(other.state, "DRAFT")


class ClosingGapsTests(World, TestCase):
    """الفجوتان المغلقتان: الصندوق لا يعرض للمستفيد مهمة كتابه، ورفض التقديم يُسجَّل في التدقيق."""

    def setUp(self):
        self.make_world()

    def inbox(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return [row["id"] for row in client.get("/api/workflow/tasks/", {"inbox": "true"}).json()["results"]]

    def test_the_beneficiary_does_not_see_the_review_of_their_letter_but_sees_others(self):
        own = self.create(users=[self.head], reference_number="1", upload=pdf(extra=b"1"))
        other = self.create(users=[self.alice], reference_number="2", upload=pdf(extra=b"2"),
                            letter_date=D.today() - datetime.timedelta(days=200))
        for item in (own, other):
            services.submit(actor=self.registrar, commendation=item)
        self.assertEqual(self.inbox(self.head), [self.review_task(other).pk])

    def test_a_refused_submission_is_audited_and_changes_nothing(self):
        stranger = create_account(username="stranger-registrar", user_types=[UserType.objects.get(code="employee")], actor=SETUP)
        memberships.add_membership(actor=SETUP, profile=stranger.profile, organisation_unit=self.finance,
                                   membership_type=MembershipType.objects.get(code="primary"), start_date=self.since)
        # يسجّل (له التسجيل والعرض) لكنه لا يملك workflow.start ولا workflow.act.
        self.grant(stranger, authorization_services.create_role(actor=SETUP, code="reg-only", name_en="x"), "UNIT",
                   organisation_unit=self.finance)
        from apps.authorization.models import Role

        role = Role.objects.get(code="reg-only")
        for name in (REGISTER, VIEW):
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes[name])
        item = self.create(actor=stranger, users=[self.alice], upload=pdf())
        before = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=stranger).count()
        with self.assertRaises(PermissionDenied):
            services.submit(actor=stranger, commendation=item)
        denial = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=stranger).order_by("-pk")
        self.assertEqual(denial.count(), before + 1)
        self.assertEqual(denial.first().changes["code"], "workflow.start")
        item.refresh_from_db()
        self.assertEqual(item.state, "DRAFT")
        self.assertIsNone(services.run_of(item))


class CorrectionCancelTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.item = self.create(users=[self.alice], upload=pdf())
        services.submit(actor=self.registrar, commendation=self.item)
        take_action(task=self.review_task(self.item), action=A.APPROVE, actor=self.head)
        self.item.refresh_from_db()

    def test_an_approved_letter_is_never_edited_but_corrected_by_a_replacement_that_cancels_it_when_approved(self):
        with self.assertRaises(ValidationError):
            services.update(actor=self.registrar, commendation=self.item, values={"title": "x"})
        fix = services.correct(actor=self.registrar, commendation=self.item)
        self.assertEqual((fix.supersedes_id, fix.reference_key, fix.sha256, fix.state),
                         (self.item.pk, self.item.reference_key, self.item.sha256, "DRAFT"))
        with self.assertRaises(ValidationError):
            services.correct(actor=self.registrar, commendation=self.item)
        services.update(actor=self.registrar, commendation=fix, values={"reason": "السبب الصحيح"})
        services.submit(actor=self.registrar, commendation=fix)
        take_action(task=self.review_task(fix), action=A.APPROVE, actor=self.head)
        self.item.refresh_from_db()
        fix.refresh_from_db()
        self.assertEqual((fix.state, self.item.state), ("APPROVED", "CANCELLED"))
        self.assertIn(f"#{fix.pk}", self.item.cancel_reason)
        self.assertEqual(list(services.mine(self.alice)), [fix])

    def test_cancel_needs_a_reason_and_the_permission_and_is_recorded(self):
        with self.assertRaises(ValidationError):
            services.cancel(actor=self.root_user, commendation=self.item, reason=" ")
        with self.assertRaises(PermissionDenied):
            services.cancel(actor=self.registrar, commendation=self.item, reason="خطأ")
        self.grant(self.registrar, self.role("canceller", [CANCEL]), "UNIT", organisation_unit=self.finance)
        services.cancel(actor=self.registrar, commendation=self.item, reason="خطأ في الإدخال")
        self.item.refresh_from_db()
        self.assertEqual((self.item.state, self.item.cancelled_by, self.item.cancel_reason), ("CANCELLED", self.registrar, "خطأ في الإدخال"))
        self.assertTrue(Commendation.objects.filter(pk=self.item.pk).exists())
        self.assertFalse(services.mine(self.alice).exists())


class ApiAndPrivacyTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def test_create_through_the_api_list_with_stats_and_duplicates_come_back_structured(self):
        client = self.client_for(self.registrar)
        body = {"kind": self.kind.pk, "title": "شكر", "reason": "سبب", "issuer_party": self.party.pk, "reference_number": "5/1",
                "letter_date": str(D.today()), "registering_unit": self.finance.pk, "recipients": f"[{self.alice.pk},{self.bob.pk}]",
                "file": pdf()}
        created = client.post(API, body, format="multipart")
        self.assertEqual(created.status_code, 201, created.content)
        self.assertEqual(len(created.json()["recipients"]), 2)
        again = client.post(API, {**body, "file": pdf(extra=b"2")}, format="multipart")
        self.assertEqual(again.status_code, 400)
        self.assertEqual(again.json()["code"], "duplicate")
        listed = client.get(API).json()
        self.assertEqual((listed["count"], listed["stats"]["DRAFT"]), (1, 1))
        self.assertEqual(client.get(f"{API}options/").status_code, 200)

    def test_outsiders_and_beneficiaries_before_approval_see_nothing_and_cannot_download(self):
        item = self.create(users=[self.alice], upload=pdf())
        for account in (self.outsider, self.carol, self.alice):
            client = self.client_for(account)
            self.assertEqual(client.get(f"{API}{item.pk}/").status_code, 404)
            self.assertEqual(client.get(f"{API}{item.pk}/file/").status_code, 404)
            self.assertEqual(client.get(API).json()["count"], 0)
        self.assertEqual(self.client_for(self.outsider).get(f"{API}options/").status_code, 403)
        with self.assertRaises(ValueError):
            item.file.storage.url(item.file.name)

    def test_a_beneficiary_sees_and_downloads_only_their_approved_letter(self):
        item = self.create(users=[self.alice], upload=pdf())
        services.submit(actor=self.registrar, commendation=item)
        take_action(task=self.review_task(item), action=A.APPROVE, actor=self.head)
        alice = self.client_for(self.alice)
        mine = alice.get(f"{API}mine/").json()
        self.assertEqual(([row["id"] for row in mine["results"]], mine["stats"]["recorded_months"]), ([item.pk], 1))
        detail = alice.get(f"{API}{item.pk}/").json()
        self.assertNotIn("run", detail)
        download = alice.get(f"{API}{item.pk}/file/")
        self.assertEqual(download.status_code, 200)
        self.assertEqual(download["Cache-Control"], "private, no-store")
        self.assertEqual(self.client_for(self.bob).get(f"{API}{item.pk}/file/").status_code, 404)
        self.assertEqual(self.client_for(self.bob).get(f"{API}mine/").json()["results"], [])

    def test_a_beneficiary_sees_only_their_own_name_on_a_shared_letter(self):
        item = self.create(users=[self.alice, self.bob], upload=pdf())
        services.submit(actor=self.registrar, commendation=item)
        take_action(task=self.review_task(item), action=A.APPROVE, actor=self.head)
        detail = self.client_for(self.alice).get(f"{API}{item.pk}/").json()
        self.assertEqual([person["id"] for person in detail["recipients"]], [self.alice.pk])
        mine = self.client_for(self.bob).get(f"{API}mine/").json()["results"][0]
        self.assertEqual([person["id"] for person in mine["recipients"]], [self.bob.pk])
        full = self.client_for(self.registrar).get(f"{API}{item.pk}/").json()
        self.assertEqual(len(full["recipients"]), 2)

    def test_the_handler_sees_the_letter_while_it_waits_for_them(self):
        item = self.create(users=[self.alice], upload=pdf())
        services.submit(actor=self.registrar, commendation=item)
        response = self.client_for(self.head).get(f"{API}{item.pk}/")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.json()["run"]["status"], "ACTIVE")


class RedactionTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def test_a_match_outside_my_scope_is_reported_without_its_details(self):
        hidden = self.create(actor=self.root_user, users=[self.carol], registering_unit=self.it, upload=pdf())
        client = APIClient()
        client.force_authenticate(self.registrar)
        body = client.post(f"{API}check/", {"kind": self.kind.pk, "issuer_party": self.party.pk, "reference_number": hidden.reference_number,
                                            "letter_date": str(hidden.letter_date), "registering_unit": self.finance.pk,
                                            "recipients": [self.alice.pk], "title": "t", "reason": "r"}, format="json").json()
        self.assertEqual(len(body["confirmed"]), 1)
        self.assertEqual((body["confirmed"][0]["id"], body["confirmed"][0]["title"], body["confirmed"][0]["reference_number"]), (None, "", ""))


class RaceTests(World, TransactionTestCase):
    """طلبان متزامنان بالكتاب نفسه: ينجح واحد فقط (القفل الاستشاري ثم القيد الفريد)."""

    serialized_rollback = True

    def setUp(self):
        self.make_world()

    def test_two_simultaneous_registrations_of_the_same_letter_never_both_succeed(self):
        results, barrier = [], threading.Barrier(2)

        def attempt(users):
            try:
                barrier.wait(timeout=10)
                self.create(users=users)
                results.append("ok")
            except services.DuplicateFound:
                results.append("duplicate")
            except Exception as error:  # noqa: BLE001
                results.append(repr(error))
            finally:
                connection.close()

        threads = [threading.Thread(target=attempt, args=([person],)) for person in (self.alice, self.bob)]
        for thread in threads:
            thread.start()
        for thread in threads:
            thread.join(timeout=30)
        self.assertEqual(sorted(results), ["duplicate", "ok"])
        self.assertEqual(Commendation.objects.count(), 1)


class NotifyTests(ReviewTests):
    """الاعتماد يُشعر المكرَّم مرة واحدة؛ وغير المكرَّم لا يصله شيء."""

    test_submit_review_approve_and_the_letter_reaches_my_achievements = None
    test_a_beneficiary_who_holds_the_seat_cannot_approve_and_the_registrar_neither = None

    def test_approval_notifies_the_recipient(self):
        from apps.notifications.models import NotificationDelivery

        services.submit(actor=self.registrar, commendation=self.item)
        with self.captureOnCommitCallbacks(execute=True):
            take_action(task=self.review_task(self.item), action=A.APPROVE, actor=self.head)
        titles = list(NotificationDelivery.objects.filter(recipient=self.alice).values_list("notification__title", flat=True))
        self.assertEqual(titles.count("صدر لك كتاب شكر وتقدير"), 1)
        self.assertFalse(NotificationDelivery.objects.filter(recipient=self.bob).exists())
