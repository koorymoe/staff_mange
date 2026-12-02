"""مسار موافقات المستند المخزني: يُرسم في مسارات العمل (المعاون ثم العميد)، وآخر موافقة تعتمد وترحّل."""

import datetime
from decimal import Decimal

from django.core.exceptions import ValidationError
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.organisation import memberships
from apps.organisation import services as organisation_services
from apps.organisation.models import MembershipType
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit
from apps.workflow.models import AssignmentStrategy, StepType, TransitionAction
from apps.workflow.services.publishing import publish_definition
from apps.workflow.services.runtime import take_action
from apps.workflow.tests.fixtures import definition, step, transition
from core.system_actor import system_actor

from ..models import Category, Item, ReceiptMethod, StockDocument, Warehouse
from ..models.choices import DocumentState, DocumentType
from ..services import approval, balances
from ..workflow_subject import STOCK_DOCUMENT
from .test_documents import TODAY, ensure_inventory_codes

SETUP = system_actor("inventory approval tests")
A = TransitionAction


class ApprovalFlowTests(TestCase):
    @classmethod
    def setUpTestData(cls):
        ensure_inventory_codes()

    def setUp(self):
        wanted = {"workflow.start", "workflow.act", "workflow.view", "workflow.manage_definition", "workflow.publish_definition"}
        self.codes = {entry.code: authorization_services.create_permission(actor=SETUP, code=entry.code, name_en=entry.name_en)
                      for entry in BUSINESS_CODES if entry.code in wanted}
        self.keeper = create_account(username="keeper", is_superuser=True, actor=SETUP)
        self.assistant = create_account(username="assistant", actor=SETUP)
        self.dean = create_account(username="dean", actor=SETUP)
        since = TODAY - datetime.timedelta(days=30)
        version = make_structure_version(make_organisation())
        college = unit(version, make_unit_type(), "eng", "Engineering", "الهندسة")
        self.store = Warehouse.objects.create(code="WH-01", name_ar="المخزن الرئيسي", organisation_unit=college)
        seats = {}
        primary = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True, allows_multiple=False)
        for code, person in (("admin-assistant", self.assistant), ("dean", self.dean)):
            memberships.add_membership(actor=SETUP, profile=person.profile, organisation_unit=college,
                                       membership_type=primary, start_date=since)
            seats[code] = organisation_services.create_position(code=code, name_en=code, unit=college)
            organisation_services.assign_position(actor=SETUP, profile=person.profile, position=seats[code], start_date=since)
        role = authorization_services.create_role(actor=SETUP, code="approver", name_en="approver")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes["workflow.act"])
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type="GLOBAL")[0]
        for person in (self.assistant, self.dean):
            authorization_services.assign_role(actor=SETUP, profile=person.profile, role=role, scope=scope, valid_from=since)

        flow = definition(code="inventory_document", subject_type=STOCK_DOCUMENT.key)
        draft = step(flow, "draft", StepType.START)
        first = step(flow, "assistant", StepType.APPROVAL, assignment_strategy=AssignmentStrategy.POSITION,
                     position=seats["admin-assistant"])
        last = step(flow, "dean", StepType.APPROVAL, assignment_strategy=AssignmentStrategy.POSITION, position=seats["dean"])
        approved, rejected = step(flow, "approved", StepType.END), step(flow, "rejected", StepType.END)
        transition(draft, first, A.SUBMIT)
        transition(first, last, A.APPROVE)
        transition(first, draft, A.RETURN, requires_comment=True)
        transition(last, approved, A.APPROVE)
        transition(last, rejected, A.REJECT, requires_comment=True)
        publish_definition(definition=flow, actor=self.keeper)

        self.chair = Item.objects.create(code="13401-001", name_ar="كرسي مكتبي", category=Category.objects.get(code="13401"))
        self.document = StockDocument.objects.create(
            doc_type=DocumentType.RECEIPT, date=TODAY, warehouse=self.store, created_by=self.keeper,
            receipt_method=ReceiptMethod.objects.create(code="TEST", name_ar="اختبار"),
        )
        self.document.lines.create(item=self.chair, quantity=Decimal("4"), unit_cost=Decimal("10"))

    def task(self, code):
        return approval.run_of(self.document).tasks.get(status="OPEN", step__code=code)

    def test_assistant_then_dean_approves_and_posts_the_stock(self):
        approval.submit_document(document=self.document, actor=self.keeper)
        self.document.refresh_from_db()
        self.assertEqual(self.document.state, DocumentState.SUBMITTED)
        take_action(task=self.task("assistant"), action=A.APPROVE, actor=self.assistant)
        self.document.refresh_from_db()
        self.assertEqual(self.document.state, DocumentState.SUBMITTED)
        self.assertEqual(balances.total_stock(self.chair), 0)
        take_action(task=self.task("dean"), action=A.APPROVE, actor=self.dean)
        self.document.refresh_from_db()
        self.assertEqual(self.document.state, DocumentState.APPROVED)
        self.assertEqual(self.document.approved_by, self.dean)
        self.assertTrue(self.document.number)
        self.assertEqual(balances.total_stock(self.chair), 4)

    def test_the_wrong_seat_cannot_act_and_direct_approval_is_refused(self):
        with self.assertRaises(ValidationError):
            approval.refuse_direct_approval(self.document)
        approval.submit_document(document=self.document, actor=self.keeper)
        with self.assertRaises(Exception):
            take_action(task=self.task("assistant"), action=A.APPROVE, actor=self.dean)

    def test_return_then_resubmit_and_rejection_brings_back_a_draft(self):
        approval.submit_document(document=self.document, actor=self.keeper)
        take_action(task=self.task("assistant"), action=A.RETURN, actor=self.assistant, comment="صحّح الكمية")
        self.assertTrue(approval.approval_state(self.document)["run"])
        approval.submit_document(document=self.document, actor=self.keeper)
        take_action(task=self.task("assistant"), action=A.APPROVE, actor=self.assistant)
        take_action(task=self.task("dean"), action=A.REJECT, actor=self.dean, comment="غير مطلوب")
        self.document.refresh_from_db()
        self.assertEqual(self.document.state, DocumentState.DRAFT)
        self.assertEqual(balances.total_stock(self.chair), 0)

    def test_api_submit_shows_the_waiting_step(self):
        api = APIClient()
        api.force_authenticate(self.keeper)
        response = api.post(f"/api/inventory/documents/{self.document.pk}/submit/")
        self.assertEqual(response.status_code, 200, response.content)
        self.assertEqual(response.json()["state"], "SUBMITTED")
        self.assertEqual(response.json()["approval"]["waiting"][0]["step"], "Assistant")
        self.assertEqual(api.post(f"/api/inventory/documents/{self.document.pk}/approve/").status_code, 400)
