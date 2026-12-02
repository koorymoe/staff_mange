from pathlib import Path

from django.core.files.uploadedfile import SimpleUploadedFile
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization.models import Scope
from apps.document import codes, services
from apps.document.models import Document

from .helpers import MediaTestCase, document_type, pdf_file

GLOBAL = Scope.Type.GLOBAL
LIST = "/api/documents/"


def detail(document, action=""):
    return f"/api/documents/{document.pk}/" + (f"{action}/" if action else "")


class ApiTestCase(MediaTestCase):

    def setUp(self):
        super().setUp()
        self.mine = self.upload(self.owner)
        self.other = create_account(username="other.person")
        self.grant(self.other, [codes.ADD])
        self.theirs = self.upload(self.other)

    def upload(self, account):
        return services.create_document(profile=account.profile, document_type=self.passport, file=pdf_file(), actor=account, request=None)

    def as_(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def refusal_codes(self):
        return list(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).order_by("pk").values_list("changes__code", flat=True))


class ReadingTests(ApiTestCase):
    def test_signing_in_is_required(self):
        client = APIClient()
        for path in (LIST, detail(self.mine), detail(self.mine, "file"), "/api/documents/types/"):
            with self.subTest(path=path):
                self.assertEqual(client.get(path).status_code, 401)
        self.assertEqual(client.post(LIST, {}).status_code, 401)

    def test_a_list_holds_only_what_the_engine_lets_the_account_view(self):
        ids = lambda response: {row["id"] for row in response.json()["results"]}
        self.assertEqual(ids(self.as_(self.owner).get(LIST)), {self.mine.pk})
        self.assertEqual(ids(self.as_(self.other).get(LIST)), set())
        reviewer = create_account(username="reviewer")
        self.grant(reviewer, [codes.VIEW], GLOBAL)
        self.assertEqual(ids(self.as_(reviewer).get(LIST)), {self.mine.pk, self.theirs.pk})
        self.assertEqual(ids(self.as_(reviewer).get(LIST, {"mine": "true"})), set())

    def test_filters(self):
        services.archive_document(document=self.mine, actor=self.owner, request=None)
        client = self.as_(self.owner)
        self.assertEqual(client.get(LIST, {"is_active": "false"}).json()["count"], 1)
        self.assertEqual(client.get(LIST, {"is_active": "true"}).json()["count"], 0)
        self.assertEqual(client.get(LIST, {"verification_status": "PENDING"}).json()["count"], 1)
        self.assertEqual(client.get(LIST, {"verification_status": "nope"}).status_code, 400)
        self.assertEqual(client.get(LIST, {"is_active": "maybe"}).status_code, 400)

    def test_someone_elses_document_is_not_found(self):
        client = self.as_(self.owner)
        for path in (detail(self.theirs), detail(self.theirs, "file")):
            with self.subTest(path=path):
                self.assertEqual(client.get(path).status_code, 404)
        self.assertEqual(client.get(detail(self.mine)).json()["profile"], self.profile.pk)

    def test_the_file_is_served_only_through_the_endpoint(self):
        response = self.as_(self.owner).get(detail(self.mine, "file"))
        self.assertEqual(response.status_code, 200)
        self.assertTrue(b"".join(response.streaming_content).startswith(b"%PDF-"))
        self.assertEqual(response["Content-Type"], "application/pdf")
        self.assertIn("attachment", response["Content-Disposition"])
        self.assertEqual((response["Cache-Control"], response["X-Content-Type-Options"]), ("private, no-store", "nosniff"))
        self.assertNotIn("file", self.as_(self.owner).get(detail(self.mine)).json())
        self.assertEqual(self.as_(self.owner).get(f"/media/{self.mine.file.name}").status_code, 404)

    def test_a_missing_file_is_not_found(self):
        Path(self.media_root, self.mine.file.name).unlink()
        self.assertEqual(self.as_(self.owner).get(detail(self.mine, "file")).status_code, 404)

    def test_an_inactive_account_sees_nothing(self):
        self.owner.is_active = False
        self.owner.save(update_fields=["is_active"])
        client = self.as_(self.owner)
        self.assertEqual(client.get(LIST).json()["count"], 0)
        self.assertEqual(client.get(detail(self.mine, "file")).status_code, 404)

    def test_document_types_are_the_active_ones(self):
        retired = document_type(code="retired", name_en="Retired")
        retired.is_active = False
        retired.save(update_fields=["is_active"])
        codes_listed = [row["code"] for row in self.as_(self.other).get("/api/documents/types/").json()]
        self.assertEqual(codes_listed, ["passport"])


class UploadTests(ApiTestCase):
    def form(self, **changes):
        return {"document_type": self.passport.pk, "file": pdf_file(), "document_number": "N-1", **changes}

    def test_an_upload_is_the_callers_own_whatever_the_request_names(self):
        response = self.as_(self.owner).post(LIST, self.form(profile=self.other.profile.pk), format="multipart")
        self.assertEqual(response.status_code, 201)
        document = Document.objects.get(pk=response.json()["id"])
        self.assertEqual((document.profile, document.verification_status, document.document_number), (self.profile, "PENDING", "N-1"))

    def test_without_the_code_nothing_is_kept_and_the_refusal_is_recorded(self):
        stranger = create_account(username="stranger")
        before = (Document.objects.count(), len(self.stored_files()))
        self.assertEqual(self.as_(stranger).post(LIST, self.form(), format="multipart").status_code, 403)
        self.assertEqual((Document.objects.count(), len(self.stored_files())), before)
        self.assertEqual(self.refusal_codes(), [codes.ADD])

    def test_invalid_uploads_are_400_and_keep_nothing(self):
        retired = document_type(code="retired", name_en="Retired")
        retired.is_active = False
        retired.save(update_fields=["is_active"])
        before = (Document.objects.count(), len(self.stored_files()))
        for changes in (
            {"file": SimpleUploadedFile("fake.pdf", b"not a pdf", content_type="application/pdf")},
            {"file": SimpleUploadedFile("run.exe", b"MZ", content_type="application/octet-stream")},
            {"issue_date": "2025-01-01", "expiry_date": "2024-01-01"},
            {"document_type": retired.pk},
            {"document_type": 999999},
        ):
            with self.subTest(changes=list(changes)):
                self.assertEqual(self.as_(self.owner).post(LIST, self.form(**changes), format="multipart").status_code, 400)
        self.assertEqual((Document.objects.count(), len(self.stored_files())), before)


class ActionTests(ApiTestCase):
    def setUp(self):
        super().setUp()
        self.reviewer = create_account(username="reviewer")

    def test_a_reviewer_with_the_codes_verifies_and_rejects(self):
        self.grant(self.reviewer, [codes.VIEW, codes.VERIFY, codes.REJECT], GLOBAL)
        client = self.as_(self.reviewer)
        response = client.post(detail(self.theirs, "verify"), {"note": "مطابق"}, format="json")
        self.assertEqual(response.status_code, 200)
        self.assertEqual((response.json()["verification_status"], response.json()["verified_by"]["id"]), ("VERIFIED", self.reviewer.pk))
        rejected = client.post(detail(self.mine, "reject"), {"note": "غير واضح"}, format="json").json()
        self.assertEqual((rejected["verification_status"], rejected["verification_note"]), ("REJECTED", "غير واضح"))
        self.assertEqual(client.post(detail(self.mine, "verify"), {}, format="json").status_code, 400)

    def test_viewing_without_the_actions_code_is_refused_and_recorded(self):
        self.grant(self.reviewer, [codes.VIEW], GLOBAL)
        client = self.as_(self.reviewer)
        for action in ("verify", "reject", "archive"):
            with self.subTest(action=action):
                self.assertEqual(client.post(detail(self.theirs, action), {}, format="json").status_code, 403)
        self.assertEqual(self.refusal_codes(), [codes.VERIFY, codes.REJECT, codes.ARCHIVE])
        self.theirs.refresh_from_db()
        self.assertEqual((self.theirs.verification_status, self.theirs.is_active), ("PENDING", True))

    def test_an_action_on_a_document_one_cannot_view_is_not_found(self):
        self.grant(self.reviewer, [codes.VERIFY], GLOBAL)
        self.assertEqual(self.as_(self.reviewer).post(detail(self.theirs, "verify"), {}, format="json").status_code, 404)

    def test_archive_and_restore(self):
        client = self.as_(self.owner)
        self.assertFalse(client.post(detail(self.mine, "archive")).json()["is_active"])
        self.assertEqual(client.post(detail(self.mine, "archive")).status_code, 400)
        self.assertTrue(client.post(detail(self.mine, "restore")).json()["is_active"])
        self.assertEqual(client.post(detail(self.mine, "restore")).status_code, 400)

    def test_a_note_is_bounded(self):
        self.assertEqual(self.as_(self.owner).post(detail(self.mine, "reject"), {"note": "x" * 501}, format="json").status_code, 400)
