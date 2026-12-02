import datetime
import shutil
import tempfile

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import override_settings
from django.utils import timezone

from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.document.models import Document, DocumentType
from apps.organisation import services as organisation_services
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit
from core.system_actor import system_actor

from ..codes import WORKFLOW_CODES
from ..models import AssignmentStrategy, StepType, TransitionAction
from ..services.publishing import publish_definition
from .fixtures import definition, step, transition

SETUP = system_actor("test setup")
PDF = b"%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n"
A = TransitionAction


class WorkflowWorld:

    def make_world(self):
        self._media()
        self.root_user = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        unit_type = make_unit_type()
        self.root = unit(self.version, unit_type, "root", "Root", "الجذر")
        self.college = unit(self.version, unit_type, "college", "College", "الكلية", self.root)
        self.dean = organisation_services.create_position(code="dean", name_en="Dean", unit=self.college)
        self.codes = {
            entry.code: authorization_services.create_permission(actor=SETUP, code=entry.code, name_en=entry.name_en)
            for entry in WORKFLOW_CODES
        }
        self.student = create_account(username="student")
        self.dean_user = create_account(username="dean.user")
        self.registrar = create_account(username="registrar")
        self.outsider = create_account(username="outsider")
        self.since = timezone.localdate() - datetime.timedelta(days=30)
        seated(actor=SETUP, profile=self.dean_user.profile, position=self.dean, start_date=self.since)
        self.grant(self.student, ["workflow.start", "workflow.act", "workflow.view"], "SELF", code="applicant")
        self.actor_role = self.grant(self.dean_user, ["workflow.act"], "SUBTREE", organisation_unit=self.root, code="actor")
        self.grant(self.registrar, ["workflow.act"], "SUBTREE", organisation_unit=self.root, role=self.actor_role)
        self.document = self.make_document(self.student)
        self.flow = self.review_flow()

    def _media(self):
        root = tempfile.mkdtemp(prefix="workflow-tests-")
        self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        media = override_settings(MEDIA_ROOT=root)
        media.enable()
        self.addCleanup(media.disable)

    def make_document(self, owner):
        kind = DocumentType.objects.get_or_create(code="certificate", defaults={"name_en": "Certificate", "name_ar": "شهادة"})[0]
        return Document.objects.create(
            profile=owner.profile, document_type=kind, file=SimpleUploadedFile("c.pdf", PDF, content_type="application/pdf"),
        )

    def grant(self, account, codes, scope_type, *, code=None, role=None, **anchor):
        if role is None:
            role = authorization_services.create_role(actor=SETUP, code=code, name_en=code.title())
            for name in codes:
                authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes[name])
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope, valid_from=self.since)
        return role

    def review_flow(self, code="document-review", version=1, publish=True, **extra):
        flow = definition(code=code, version=version, **extra)
        self.submitted = step(flow, "submitted", StepType.START)
        self.review = step(flow, "review", StepType.REVIEW, assignment_strategy=AssignmentStrategy.POSITION,
                           position=self.dean, due_days=7)
        self.approved = step(flow, "approved", StepType.END)
        self.rejected = step(flow, "rejected", StepType.END)
        self.withdrawn = step(flow, "withdrawn", StepType.END)
        transition(self.submitted, self.review, A.SUBMIT)
        transition(self.submitted, self.withdrawn, A.CANCEL)
        transition(self.review, self.approved, A.APPROVE)
        transition(self.review, self.rejected, A.REJECT, requires_comment=True)
        transition(self.review, self.submitted, A.RETURN)
        if publish:
            flow = publish_definition(definition=flow, actor=self.root_user)
        return flow
