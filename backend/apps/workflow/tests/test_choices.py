from django.apps import apps
from django.test import SimpleTestCase, TestCase

from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.authorization.models import Permission, RoleAssignment, RolePermission
from apps.authorization.models.catalog import CODE_PATTERN

from ..codes import WORKFLOW_CODES
from ..models import AssignmentStrategy, DefinitionStatus, StepType, TransitionAction
from ..subjects import registered_subjects
from .world import SETUP


class ChoicesTests(SimpleTestCase):
    def test_the_agreed_values(self):
        self.assertEqual(DefinitionStatus.values, ["DRAFT", "ACTIVE", "ARCHIVED"])
        self.assertEqual(StepType.values, ["START", "NORMAL", "REVIEW", "APPROVAL", "SYSTEM", "END"])
        self.assertEqual(AssignmentStrategy.values, ["NONE", "UNIT", "POSITION", "SUBJECT_UNIT", "SUBJECT_HEAD", "SUBJECT_SEAT",
                                                     "SUBJECT_KIND"])
        self.assertEqual(TransitionAction.values, ["SUBMIT", "APPROVE", "REJECT", "RETURN", "CANCEL", "COMPLETE"])

    def test_every_registered_subject_type_is_a_real_model_named_by_its_label(self):
        subjects = registered_subjects()
        self.assertIn("document.document", subjects)
        for key in subjects:
            with self.subTest(key=key):
                self.assertEqual(apps.get_model(key)._meta.label_lower, key)


class CodesTests(SimpleTestCase):
    def test_the_workflow_codes_are_in_the_one_catalogue_once_each_and_well_formed(self):
        codes = [code.code for code in WORKFLOW_CODES]
        self.assertEqual(codes, [
            "workflow.manage_definition", "workflow.publish_definition", "workflow.start", "workflow.act", "workflow.view",
            "workflow.reassign_task", "workflow.cancel_instance",
        ])
        catalogue = [entry.code for entry in BUSINESS_CODES]
        for code in codes:
            self.assertRegex(code, CODE_PATTERN)
            self.assertEqual(catalogue.count(code), 1, code)
        self.assertEqual(len(catalogue), len(set(catalogue)))
        for entry in WORKFLOW_CODES:
            self.assertTrue(entry.name_en and entry.name_ar, entry.code)


class CatalogueSyncTests(TestCase):

    def test_sync_writes_each_workflow_code_once_and_grants_nothing(self):
        root = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        created = authorization_services.sync_catalog(actor=root)
        written = {permission.code for permission in created}
        self.assertTrue({entry.code for entry in WORKFLOW_CODES} <= written)
        rows = Permission.objects.filter(code__startswith="workflow.")
        self.assertEqual(sorted(rows.values_list("code", flat=True)), sorted(entry.code for entry in WORKFLOW_CODES))
        self.assertTrue(all(rows.values_list("is_active", flat=True)))
        self.assertEqual(authorization_services.sync_catalog(actor=root), [])
        self.assertFalse(RolePermission.objects.exists())
        self.assertFalse(RoleAssignment.objects.exists())
