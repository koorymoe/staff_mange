import uuid

from django.test import TestCase
from django.utils import timezone
from rest_framework.test import APIClient

from apps.audit.models import AuditLog

from .. import codes
from ..models import ArchiveLetter, ExternalParty, NumberingSequence
from ..services import numbering
from .test_files import isolate_media
from .test_letters import LettersFixture

LIST = "/api/archive/letters/"
SECRET_SUBJECT = "موضوع حساس جداً"


def detail(pk):
    return f"{LIST}{pk}/"


def register(pk):
    return f"{LIST}{pk}/register/"


def preview(direction):
    return f"/api/archive/numbering/{direction}/preview/"


class WriteFixture(LettersFixture):
    def make_write_world(self):
        isolate_media(self)
        self.make_letters_world()
        self.clerk = self.person("dept.clerk", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER,
                                 codes.CHANGE_LETTER, at=self.dept)
        self.year = timezone.localdate().year

    def client_for(self, user):
        client = APIClient()
        client.force_authenticate(user)
        return client

    def payload(self, **extra):
        return {"direction": "IN", "client_request_id": str(uuid.uuid4()), "organisation": self.organisation.pk,
                "owning_unit": self.dept.pk, "confidentiality": "normal", "subject": SECRET_SUBJECT, **extra}

    def create(self, user=None, **extra):
        return self.client_for(user or self.clerk).post(LIST, self.payload(**extra), format="json")

    def audit_text(self):
        return " ".join(str(changes) for changes in AuditLog.objects.values_list("changes", flat=True))


class CreateTests(WriteFixture, TestCase):
    def setUp(self):
        self.make_write_world()

    # --- إنشاء المسودة ---
    def test_a_draft_is_created_and_returned(self):
        response = self.create()
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual((response.data["state"], response.data["registry_number"]), ("DRAFT", None))
        self.assertEqual(response.data["files"], [])
        self.assertNotIn(SECRET_SUBJECT, self.audit_text())

    def test_the_same_key_from_the_same_user_returns_the_same_draft(self):
        key = str(uuid.uuid4())
        first = self.create(client_request_id=key)
        again = self.create(client_request_id=key)
        self.assertEqual((first.status_code, again.status_code), (201, 200))
        self.assertEqual(first.data["id"], again.data["id"])
        self.assertEqual(ArchiveLetter.objects.count(), 1)

    def test_another_user_cannot_recover_someone_elses_draft_by_key(self):
        key = str(uuid.uuid4())
        self.create(client_request_id=key)
        colleague = self.person("colleague", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, at=self.dept)
        response = self.create(user=colleague, client_request_id=key)
        self.assertEqual(response.status_code, 400)
        self.assertNotIn("id", response.data)
        self.assertEqual(ArchiveLetter.objects.count(), 1)

    def test_scope_and_direction_and_confidentiality_are_enforced(self):
        self.assertEqual(self.create(owning_unit=self.other.pk).status_code, 403)
        self.assertEqual(self.create(direction="OUT").status_code, 403)
        self.assertEqual(self.create(confidentiality="confidential").status_code, 403)
        self.assertEqual(ArchiveLetter.objects.count(), 0)

    def test_invalid_and_forbidden_fields_are_400(self):
        cases = [
            {"subject": ""}, {"direction": "UP"}, {"confidentiality": "unknown"}, {"client_request_id": "x"},
            {"owning_unit": 999999}, {"letter_date": "yesterday"},
            {"state": "REGISTERED"}, {"registry_number": "IN-1"}, {"created_by": 1}, {"registered_at": "2026-01-01"},
            {"archived_at": "2026-01-01"}, {"manual_number": True}, {"numbering_policy": 1},
        ]
        for extra in cases:
            with self.subTest(extra=extra):
                response = self.create(**extra)
                self.assertEqual(response.status_code, 400)
                self.assertTrue(set(extra) & set(response.data))
        self.assertEqual(ArchiveLetter.objects.count(), 0)

    def test_needs_a_signed_in_account(self):
        self.assertEqual(APIClient().post(LIST, self.payload(), format="json").status_code, 401)


class UpdateTests(WriteFixture, TestCase):
    def setUp(self):
        self.make_write_world()
        self.letter_id = self.create().data["id"]

    def patch(self, data, user=None, pk=None):
        return self.client_for(user or self.clerk).patch(detail(pk or self.letter_id), data, format="json")

    # --- التعديل ---
    def test_allowed_fields_are_updated(self):
        party = ExternalParty.objects.create(name_ar="جهة")
        response = self.patch({"summary": "ملخص", "party": party.pk, "letter_date": "2026-01-05"})
        self.assertEqual(response.status_code, 200, response.data)
        self.assertEqual((response.data["summary"], response.data["party"]["id"]), ("ملخص", party.pk))
        self.assertNotIn(SECRET_SUBJECT, self.audit_text())

    def test_system_fields_are_refused(self):
        for field, value in (("state", "ARCHIVED"), ("registry_number", "X"), ("created_by", 1), ("direction", "OUT"),
                             ("organisation", self.bare.pk), ("archived_by", 1), ("registered_by", 1),
                             ("client_request_id", str(uuid.uuid4()))):
            with self.subTest(field=field):
                response = self.patch({field: value})
                self.assertEqual(response.status_code, 400)
                self.assertIn(field, response.data)

    def test_hidden_foreign_draft_and_missing_answer_identically(self):
        sibling = self.person("sibling", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.CHANGE_LETTER,
                              at=self.other)
        colleague = self.person("colleague", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.CHANGE_LETTER,
                                at=self.dept)
        responses = [self.patch({"summary": "x"}, user=sibling), self.patch({"summary": "x"}, user=colleague),
                     self.patch({"summary": "x"}, pk=999999999)]
        self.assertEqual({response.status_code for response in responses}, {404})
        self.assertEqual(len({response.content for response in responses}), 1)

    def test_scope_and_confidentiality_after_the_change(self):
        self.assertEqual(self.patch({"owning_unit": self.other.pk}).status_code, 403)
        self.assertEqual(self.patch({"confidentiality": "secret"}).status_code, 403)
        self.assertEqual(ArchiveLetter.objects.get(pk=self.letter_id).owning_unit, self.dept)

    def test_an_archived_letter_is_not_editable(self):
        ArchiveLetter.objects.filter(pk=self.letter_id).update(
            state="ARCHIVED", registry_number="A-1", registered_by=self.clerk, registered_at=timezone.now(),
            manual_number=True, archived_at=timezone.now(), archived_by=self.clerk, archived_from_state="REGISTERED")
        response = self.patch({"summary": "x"})
        self.assertEqual(response.status_code, 400)
        self.assertEqual(ArchiveLetter.objects.get(pk=self.letter_id).summary, "")

    def test_put_is_not_offered(self):
        response = self.client_for(self.clerk).put(detail(self.letter_id), self.payload(), format="json")
        self.assertEqual(response.status_code, 405)


class RegisterTests(WriteFixture, TestCase):
    def setUp(self):
        self.make_write_world()
        self.letter_id = self.create().data["id"]

    def post(self, data=None, user=None, pk=None):
        return self.client_for(user or self.clerk).post(register(pk or self.letter_id), data or {}, format="json")

    def allow_manual(self):
        admin = self.person("settings.admin", "GLOBAL", codes.MANAGE_SETTINGS)
        numbering.publish_policy(actor=admin, direction="IN", entry_mode="AUTO_OR_MANUAL")

    # --- التسجيل ---
    def test_registration_issues_a_number_once(self):
        first = self.post()
        self.assertEqual((first.status_code, first.data["registry_number"]), (200, f"IN-{self.year}-0001"))
        again = self.post()
        self.assertEqual(again.data["registry_number"], first.data["registry_number"])
        self.assertEqual(NumberingSequence.objects.get(direction="IN").next_value, 2)

    def test_hidden_foreign_draft_and_missing_answer_identically(self):
        colleague = self.person("colleague", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, at=self.dept)
        responses = [self.post(user=colleague), self.post(pk=999999999)]
        self.assertEqual([response.status_code for response in responses], [404, 404])
        self.assertEqual(responses[0].content, responses[1].content)
        self.assertFalse(NumberingSequence.objects.exists())

    def test_manual_number_needs_policy_and_code(self):
        self.assertEqual(self.post({"manual_number": "W/1"}).status_code, 400)
        self.allow_manual()
        self.assertEqual(self.post({"manual_number": "W/1"}).status_code, 403)
        self.scoped(self.clerk, "UNIT", codes.ENTER_MANUAL_NUMBER, organisation_unit=self.dept)
        self.assertEqual(self.post({"manual_number": "  "}).status_code, 400)
        response = self.post({"manual_number": "W/1"})
        self.assertEqual((response.status_code, response.data["registry_number"], response.data["manual_number"]),
                         (200, "W/1", True))

    def test_a_taken_manual_number_is_409_with_a_code(self):
        self.allow_manual()
        self.scoped(self.clerk, "UNIT", codes.ENTER_MANUAL_NUMBER, organisation_unit=self.dept)
        self.post({"manual_number": "W/1"})
        second = self.create().data["id"]
        response = self.post({"manual_number": "W/1"}, pk=second)
        self.assertEqual(response.status_code, 409)
        self.assertEqual(response.data["code"], "duplicate_registry_number")
        self.assertIn("manual_number", response.data)
        self.assertEqual(ArchiveLetter.objects.get(pk=second).state, "DRAFT")

    def test_unknown_fields_are_400(self):
        self.assertEqual(self.post({"registry_number": "X"}).status_code, 400)

    def test_without_the_direction_code_it_is_refused(self):
        viewer = self.person("viewer", "UNIT", codes.VIEW_LETTER, at=self.dept)
        own = ArchiveLetter.objects.create(direction="IN", subject="s", confidentiality=self.levels["normal"],
                                           organisation=self.organisation, owning_unit=self.dept, created_by=viewer)
        self.assertEqual(self.post(user=viewer, pk=own.pk).status_code, 403)


class PreviewTests(WriteFixture, TestCase):
    def setUp(self):
        self.make_write_world()

    def get(self, direction="IN", user=None, **params):
        return self.client_for(user or self.clerk).get(preview(direction), params)

    # --- معاينة الرقم ---
    def test_preview_for_the_users_direction_and_unit(self):
        response = self.get(owning_unit=self.dept.pk)
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data, {"direction": "IN", "next": f"IN-{self.year}-0001", "reserved": False})
        self.assertEqual(self.get(owning_unit=self.dept.pk).data["next"], f"IN-{self.year}-0001")
        self.assertFalse(NumberingSequence.objects.exists())

    def test_other_direction_other_unit_or_no_unit_is_refused(self):
        self.assertEqual(self.get("OUT", owning_unit=self.dept.pk).status_code, 403)
        self.assertEqual(self.get(owning_unit=self.other.pk).status_code, 403)
        self.assertEqual(self.get().status_code, 403)
        global_clerk = self.person("global.clerk", "GLOBAL", codes.REGISTER_OUTGOING)
        self.assertEqual(self.get("OUT", user=global_clerk).status_code, 200)

    def test_bad_input_and_unknown_direction(self):
        self.assertEqual(self.get(owning_unit="x").status_code, 400)
        self.assertEqual(self.get(letter_date="soon", owning_unit=self.dept.pk).status_code, 400)
        self.assertEqual(self.client_for(self.clerk).get("/api/archive/numbering/UP/preview/").status_code, 404)
        self.assertEqual(APIClient().get(preview("IN")).status_code, 401)
