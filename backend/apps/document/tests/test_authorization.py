import pathlib

from django.core.exceptions import PermissionDenied, ValidationError

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.authorization.models import Permission, Scope
from apps.document import codes, services
from apps.document.codes import DOCUMENT_CODES
from apps.document.models import Document

from .helpers import SETUP, MediaTestCase, document_type, pdf_file

GLOBAL = Scope.Type.GLOBAL


def refusals():
    return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).order_by("pk")


class CatalogueTests(MediaTestCase):
    def test_the_document_codes_are_in_the_catalogue_once(self):
        catalogue = [entry.code for entry in BUSINESS_CODES]
        for code in DOCUMENT_CODES:
            self.assertEqual(catalogue.count(code), 1, code)
        self.assertEqual(len(DOCUMENT_CODES), len(set(DOCUMENT_CODES)))

    def test_a_code_in_the_catalogue_is_held_by_nobody(self):
        stranger = create_account(username="stranger")
        self.assertEqual(Permission.objects.filter(code__in=DOCUMENT_CODES, is_active=True).count(), len(DOCUMENT_CODES))
        with self.assertRaises(PermissionDenied):
            services.create_document(profile=stranger.profile, document_type=self.passport, file=pdf_file(), actor=stranger, request=None)
        self.assertFalse(services.visible_documents(stranger).exists())


class EnforcementTests(MediaTestCase):
    def setUp(self):
        super().setUp()
        self.other = create_account(username="other.person")
        self.reviewer = create_account(username="reviewer")
        self.document = self.upload()

    def upload(self, profile=None, actor=None):
        return services.create_document(profile=profile or self.profile, document_type=self.passport, file=pdf_file(),
                                        actor=actor or self.owner, request=None)

    def test_without_a_grant_nothing_is_written_and_the_refusal_is_recorded(self):
        before = Document.objects.count()
        with self.assertRaises(PermissionDenied):
            self.upload(profile=self.other.profile, actor=self.other)
        self.assertEqual(Document.objects.count(), before)
        self.assertEqual(len(self.stored_files()), 1)
        refusal = refusals().get()
        self.assertEqual((refusal.actor, refusal.changes["code"], refusal.changes["outcome"]), (self.other, codes.ADD, "DENY"))

    def test_a_self_grant_reaches_ones_own_documents_only(self):
        with self.assertRaises(PermissionDenied):
            self.upload(profile=self.other.profile, actor=self.owner)
        self.grant(self.other, [codes.ADD])
        theirs = self.upload(profile=self.other.profile, actor=self.other)
        for operation in (services.verify_document, services.reject_document, services.archive_document):
            with self.subTest(operation=operation.__name__), self.assertRaises(PermissionDenied):
                operation(document=theirs, actor=self.owner, request=None)
        theirs.refresh_from_db()
        self.assertEqual((theirs.verification_status, theirs.is_active), ("PENDING", True))
        self.assertEqual(list(services.visible_documents(self.owner)), [self.document])

    def test_each_action_needs_its_own_code(self):
        self.grant(self.reviewer, [codes.VIEW, codes.VERIFY], GLOBAL)
        with self.assertRaises(PermissionDenied):
            services.reject_document(document=self.document, actor=self.reviewer, request=None)
        with self.assertRaises(PermissionDenied):
            services.archive_document(document=self.document, actor=self.reviewer, request=None)
        self.assertEqual([entry.changes["code"] for entry in refusals()], [codes.REJECT, codes.ARCHIVE])
        verified = services.verify_document(document=self.document, actor=self.reviewer, request=None)
        self.assertEqual((verified.verification_status, verified.verified_by), ("VERIFIED", self.reviewer))

    def test_a_global_grant_reaches_everyones_documents(self):
        self.grant(self.other, [codes.ADD])
        theirs = self.upload(profile=self.other.profile, actor=self.other)
        self.grant(self.reviewer, [codes.VIEW, codes.ARCHIVE, codes.RESTORE], GLOBAL)
        self.assertEqual(set(services.visible_documents(self.reviewer)), {self.document, theirs})
        archived = services.archive_document(document=theirs, actor=self.reviewer, request=None)
        self.assertFalse(archived.is_active)
        self.assertTrue(services.restore_document(document=archived, actor=self.reviewer, request=None).is_active)

    def test_an_inactive_account_is_refused_whatever_it_holds(self):
        self.owner.is_active = False
        self.owner.save(update_fields=["is_active"])
        with self.assertRaises(PermissionDenied):
            services.archive_document(document=self.document, actor=self.owner, request=None)
        self.assertEqual(refusals().get().changes["reason"], "INACTIVE_ACCOUNT")
        self.assertFalse(services.visible_documents(self.owner).exists())

    def test_a_revoked_grant_grants_nothing(self):
        assignment = self.grant(self.reviewer, [codes.VIEW, codes.VERIFY], GLOBAL)
        authorization_services.revoke_role(actor=SETUP, assignment=assignment, reason="Moved to another office.")
        with self.assertRaises(PermissionDenied):
            services.verify_document(document=self.document, actor=self.reviewer, request=None)
        self.assertFalse(services.visible_documents(self.reviewer).exists())

    def test_an_inactive_code_refuses_everyone_a_superuser_included(self):
        root = create_account(username="root.document", is_staff=True, is_superuser=True, actor=SETUP)
        services.verify_document(document=self.upload(), actor=root, request=None)
        authorization_services.set_permission_active(actor=SETUP, permission=Permission.objects.get(code=codes.VERIFY), is_active=False)
        for actor in (root, self.owner):
            with self.subTest(actor=actor.username), self.assertRaises(PermissionDenied):
                services.verify_document(document=self.document, actor=actor, request=None)

    def test_the_decision_reads_the_stored_owner_not_the_callers_copy(self):
        self.grant(self.other, [codes.ADD])
        theirs = self.upload(profile=self.other.profile, actor=self.other)
        theirs.profile = self.profile
        with self.assertRaises(PermissionDenied):
            services.archive_document(document=theirs, actor=self.owner, request=None)

    def test_an_inactive_document_type_takes_no_new_document(self):
        retired = document_type(code="retired-card", name_en="Retired card", name_ar="بطاقة ملغاة")
        retired.is_active = False
        retired.save(update_fields=["is_active"])
        with self.assertRaises(ValidationError):
            services.create_document(profile=self.profile, document_type=retired, file=pdf_file(), actor=self.owner, request=None)
        self.assertEqual(Document.objects.count(), 1)


class FileTests(MediaTestCase):
    def setUp(self):
        super().setUp()
        self.document = services.create_document(profile=self.profile, document_type=self.passport, file=pdf_file(),
                                                 actor=self.owner, request=None)

    def test_the_owner_reads_the_file_and_it_is_recorded(self):
        handle, _document = services.open_file(document=self.document, actor=self.owner, request=None)
        with handle:
            self.assertTrue(handle.read().startswith(b"%PDF-"))
        read = AuditLog.objects.get(action=AuditLog.Action.READ)
        self.assertEqual((read.actor, read.target, read.changes["file"]), (self.owner, self.document, self.document.file.name))

    def test_someone_else_is_refused_and_recorded(self):
        stranger = create_account(username="stranger")
        with self.assertRaises(PermissionDenied):
            services.open_file(document=self.document, actor=stranger, request=None)
        self.assertEqual(refusals().get().changes["code"], codes.VIEW)
        self.assertFalse(AuditLog.objects.filter(action=AuditLog.Action.READ).exists())

    def test_a_missing_file_is_reported_not_served(self):
        pathlib.Path(self.media_root, self.document.file.name).unlink()
        with self.assertRaises(services.FileMissing):
            services.open_file(document=self.document, actor=self.owner, request=None)
        Document.objects.filter(pk=self.document.pk).update(file="")
        with self.assertRaises(services.FileMissing):
            services.open_file(document=self.document, actor=self.owner, request=None)
        self.assertFalse(AuditLog.objects.filter(action=AuditLog.Action.READ).exists())


class IndependenceTests(MediaTestCase):
    def test_no_workflow_code_changes_a_documents_status(self):
        workflow = pathlib.Path(__file__).resolve().parents[2] / "workflow"
        for path in workflow.rglob("*.py"):
            if "tests" in path.parts:
                continue
            text = path.read_text(encoding="utf-8")
            for name in ("verify_document", "reject_document", "verification_status", "archive_document", "restore_document"):
                self.assertNotIn(name, text, f"{path.name} names {name}")


class ChangeTests(MediaTestCase):
    def setUp(self):
        super().setUp()
        self.clerk = create_account(username="clerk")
        self.document = services.create_document(profile=self.profile, document_type=self.passport, file=pdf_file(),
                                                 document_number="N-1", actor=self.owner, request=None)

    def edit(self, actor, **fields):
        return services.update_document(document=self.document, actor=actor, request=None, **fields)

    def test_without_change_document_nothing_is_edited_and_the_refusal_is_recorded(self):
        self.grant(self.clerk, [codes.VIEW, codes.ADD, codes.VERIFY], GLOBAL)
        with self.assertRaises(PermissionDenied):
            self.edit(self.clerk, document_number="N-2", file=pdf_file("other.pdf"))
        stored = Document.objects.get(pk=self.document.pk)
        self.assertEqual((stored.document_number, stored.file.name), ("N-1", self.document.file.name))
        self.assertEqual(self.stored_files(), [self.document.file.name])
        refusal = refusals().get()
        self.assertEqual((refusal.actor, refusal.changes["code"], refusal.target_object_id), (self.clerk, codes.CHANGE, self.document.pk))

    def test_the_right_grant_edits(self):
        self.grant(self.clerk, [codes.CHANGE], GLOBAL)
        self.assertEqual(self.edit(self.clerk, document_number="N-2").document_number, "N-2")
        self.assertEqual(self.edit(self.owner, document_number="N-3").document_number, "N-3")

    def test_a_self_grant_does_not_edit_someone_elses_document(self):
        self.grant(self.clerk, [codes.CHANGE])
        with self.assertRaises(PermissionDenied):
            self.edit(self.clerk, document_number="N-2")

    def test_a_reviewed_document_is_not_edited_even_with_the_grant(self):
        self.grant(self.clerk, [codes.CHANGE], GLOBAL)
        services.reject_document(document=self.document, actor=self.checker, note="غير واضح", request=None)
        with self.assertRaises(ValueError):
            self.edit(self.clerk, document_number="N-2")
        self.assertEqual(Document.objects.get(pk=self.document.pk).document_number, "N-1")


class OwnReviewTests(MediaTestCase):
    def setUp(self):
        super().setUp()
        self.document = services.create_document(profile=self.profile, document_type=self.passport, file=pdf_file(),
                                                 actor=self.owner, request=None)

    def test_the_owner_never_reviews_their_own_document_whatever_they_hold(self):
        self.grant(self.owner, [codes.VERIFY, codes.REJECT], GLOBAL)
        for review in (services.verify_document, services.reject_document):
            with self.subTest(review=review.__name__), self.assertRaises(PermissionDenied):
                review(document=self.document, actor=self.owner, request=None)
        self.assertEqual(Document.objects.get(pk=self.document.pk).verification_status, "PENDING")
        self.assertEqual([(entry.changes["code"], entry.changes["reason"]) for entry in refusals()],
                         [(codes.VERIFY, services.OWN_DOCUMENT), (codes.REJECT, services.OWN_DOCUMENT)])

    def test_a_superuser_does_not_review_their_own_document_either(self):
        root = create_account(username="root.owner", is_staff=True, is_superuser=True, actor=SETUP)
        own = services.create_document(profile=root.profile, document_type=self.passport, file=pdf_file(), actor=root, request=None)
        with self.assertRaises(PermissionDenied):
            services.verify_document(document=own, actor=root, request=None)
        services.verify_document(document=self.document, actor=root, request=None)

    def test_the_stored_owner_decides_not_the_callers_copy(self):
        self.document.profile = self.checker.profile
        verified = services.verify_document(document=self.document, actor=self.checker, request=None)
        self.assertEqual((verified.profile, verified.verified_by), (self.profile, self.checker))

    def test_another_authorized_reviewer_verifies_and_rejects(self):
        second = services.create_document(profile=self.profile, document_type=self.passport, file=pdf_file(), actor=self.owner, request=None)
        self.assertEqual(services.verify_document(document=self.document, actor=self.checker, request=None).verification_status, "VERIFIED")
        self.assertEqual(services.reject_document(document=second, actor=self.checker, note="x", request=None).verification_status, "REJECTED")
        self.assertFalse(refusals().exists())


class CatalogueGrantsNothingTests(MediaTestCase):
    def test_an_active_code_in_the_catalogue_is_held_only_through_a_grant(self):
        from apps.authorization import engine

        stranger = create_account(username="stranger")
        self.assertTrue(Permission.objects.get(code=codes.CHANGE).is_active)
        self.assertEqual(engine.held_codes(stranger), [])
        self.assertEqual(sorted(engine.held_codes(self.checker)), sorted([codes.VERIFY, codes.REJECT]))
