import threading
import uuid

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, TransactionTestCase
from rest_framework.test import APIClient

from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.models import Permission
from apps.organisation.tests import RaceWorker

from .. import codes
from ..models import ArchiveLetter, AttachmentPolicy, Category, ConfidentialityLevel, ExternalParty, NumberingPolicy
from ..services import files, letters, lifecycle
from .base import SETUP
from .test_files import image_bytes, isolate_media, pdf_bytes, upload
from .test_letters import LettersFixture

ATTACHMENTS = "/api/archive/settings/attachments/"
NUMBERING = "/api/archive/settings/numbering/"


def catalog_url(kind, row_id=None):
    return f"/api/archive/settings/{kind}/" + (f"{row_id}/" if row_id else "")


class SettingsFixture(LettersFixture):
    def make_settings_world(self):
        isolate_media(self, policy=False)
        self.make_letters_world()
        self.admin = self.person("settings.admin", "GLOBAL", codes.MANAGE_SETTINGS, codes.MANAGE_PARTIES)
        self.clerk = self.person("dept.clerk", "UNIT", codes.REGISTER_INCOMING, codes.VIEW_LETTER, codes.ADD_FILE,
                                 codes.ARCHIVE_LETTER, codes.RESTORE_LETTER, codes.REPLACE_FILE, at=self.dept)
        self.stranger = self.person("stranger")

    def client_for(self, user):
        client = APIClient()
        client.force_authenticate(user)
        return client

    def put_policy(self, user=None, **data):
        data = {"max_file_bytes": 20_000, "max_pages": 5, **data}
        return self.client_for(user or self.admin).put(ATTACHMENTS, data, format="json")

    def denials(self, code):
        return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, changes__code=code).count()


class AttachmentPolicyApiTests(SettingsFixture, TestCase):
    def setUp(self):
        self.make_settings_world()

    # --- القراءة ---
    def test_reading_before_configuration_is_409(self):
        self.assertEqual(self.client_for(self.admin).get(ATTACHMENTS).status_code, 409)

    def test_uploaders_and_managers_read_others_are_refused(self):
        self.put_policy()
        for user in (self.admin, self.clerk):
            with self.subTest(user=user.username):
                response = self.client_for(user).get(ATTACHMENTS)
                self.assertEqual(response.status_code, 200)
                self.assertEqual(set(response.data), {"max_file_bytes", "max_pages", "accept_images", "updated_at"})
        before = self.denials(codes.MANAGE_SETTINGS)
        self.assertEqual(self.client_for(self.stranger).get(ATTACHMENTS).status_code, 403)
        self.assertEqual(self.denials(codes.MANAGE_SETTINGS), before + 1)
        self.assertEqual(APIClient().get(ATTACHMENTS).status_code, 401)

    # --- الكتابة ---
    def test_put_creates_then_updates_one_audited_record(self):
        self.assertEqual(self.put_policy().status_code, 200)
        self.assertEqual(self.put_policy(max_pages=9).data["max_pages"], 9)
        self.put_policy(max_pages=9)
        self.assertEqual(AttachmentPolicy.objects.count(), 1)
        entries = list(AuditLog.objects.filter(changes__event="attachment_policy_saved").order_by("pk"))
        self.assertEqual([entry.action for entry in entries], [AuditLog.Action.CREATE, AuditLog.Action.UPDATE])
        self.assertEqual(entries[1].changes["changed"], {"max_pages": {"old": 5, "new": 9}})

    def test_only_global_managers_write(self):
        self.assertEqual(self.put_policy(user=self.clerk).status_code, 403)
        unit_manager = self.person("unit.manager", "UNIT", codes.MANAGE_SETTINGS, at=self.dept)
        self.assertEqual(self.put_policy(user=unit_manager).status_code, 403)
        authorization_services.set_permission_active(actor=SETUP, permission=Permission.objects.get(
            code=codes.MANAGE_SETTINGS), is_active=False)
        self.assertEqual(self.put_policy(user=self.root).status_code, 403)
        self.assertFalse(AttachmentPolicy.objects.exists())

    def test_invalid_input_is_400(self):
        for data in ({"max_file_bytes": 0}, {"max_file_bytes": -5}, {"max_file_bytes": None}, {"max_file_bytes": "x"},
                     {"max_file_bytes": True}, {"max_pages": 1.5}, {"max_pages": None}, {"key": "second"}):
            with self.subTest(data=data):
                self.assertEqual(self.put_policy(**data).status_code, 400)
        self.assertEqual(self.client_for(self.admin).put(ATTACHMENTS, {"max_pages": 3}, format="json").status_code, 400)
        self.assertFalse(AttachmentPolicy.objects.exists())

    def test_patch_is_not_offered(self):
        self.assertEqual(self.client_for(self.admin).patch(ATTACHMENTS, {"max_pages": 3}, format="json").status_code,
                         405)

    def test_the_response_has_no_internal_key(self):
        self.assertNotIn("key", self.put_policy().data)

    # --- التكامل مع الرفع ---
    def test_new_limits_apply_to_uploads(self):
        self.put_policy(max_file_bytes=3_000, accept_images=False)
        letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))
        client = self.client_for(self.clerk)
        url = f"/api/archive/letters/{letter.pk}/files/"
        big = client.post(url, {"file": SimpleUploadedFile("a.pdf", b"%PDF-1.4\n" + b"0" * 9_000),
                                "upload_id": str(uuid.uuid4())}, format="multipart")
        image = client.post(url, {"file": SimpleUploadedFile("s.png", image_bytes()), "upload_id": str(uuid.uuid4())},
                            format="multipart")
        self.assertEqual((big.status_code, image.status_code), (413, 400))


class NumberingApiTests(SettingsFixture, TestCase):
    def setUp(self):
        self.make_settings_world()

    # --- سياسات الترقيم ---
    def test_managers_read_the_history_and_publish_a_new_version(self):
        client = self.client_for(self.admin)
        self.assertEqual([(row["direction"], row["version"]) for row in client.get(NUMBERING).data],
                         [("IN", 1), ("OUT", 1)])
        response = client.post(f"{NUMBERING}IN/", {"prefix": "WARID", "separator": "/", "padding": 6}, format="json")
        self.assertEqual((response.status_code, response.data["version"], response.data["prefix"]), (201, 2, "WARID"))
        versions = client.get(NUMBERING).data
        self.assertEqual([(row["version"], row["is_current"]) for row in versions if row["direction"] == "IN"],
                         [(2, True), (1, False)])

    def test_publishing_rules(self):
        client = self.client_for(self.admin)
        for data in ({"parts": ["PREFIX", "SEQUENCE"]}, {"padding": 0}, {"separator": "|"}, {"colour": "red"},
                     {"parts": ["NOPE"]}):
            with self.subTest(data=data):
                self.assertEqual(client.post(f"{NUMBERING}IN/", data, format="json").status_code, 400)
        self.assertEqual(NumberingPolicy.objects.filter(direction="IN").count(), 1)
        self.assertEqual(client.post(f"{NUMBERING}UP/", {}, format="json").status_code, 404)

    def test_others_are_refused(self):
        for method in ("get", "post"):
            path = NUMBERING if method == "get" else f"{NUMBERING}IN/"
            with self.subTest(method=method):
                self.assertEqual(getattr(self.client_for(self.clerk), method)(path, {}, format="json").status_code, 403)
                self.assertEqual(getattr(APIClient(), method)(path, {}, format="json").status_code, 401)


class CatalogApiTests(SettingsFixture, TestCase):
    def setUp(self):
        self.make_settings_world()

    # --- القراءة ---
    def test_archive_users_read_active_rows_and_managers_see_all(self):
        ExternalParty.objects.create(name_ar="جهة فعّالة")
        ExternalParty.objects.create(name_ar="جهة قديمة", is_active=False)
        self.assertEqual(len(self.client_for(self.clerk).get(catalog_url("parties")).data), 1)
        self.assertEqual(self.client_for(self.clerk).get(catalog_url("parties"), {"include_inactive": 1}).status_code,
                         403)
        self.assertEqual(len(self.client_for(self.admin).get(catalog_url("parties"), {"include_inactive": 1}).data), 2)
        self.assertEqual(self.client_for(self.stranger).get(catalog_url("parties")).status_code, 403)
        self.assertEqual(APIClient().get(catalog_url("parties")).status_code, 401)
        self.assertEqual(self.client_for(self.clerk).get("/api/archive/settings/unknown/").status_code, 404)

    # --- الإنشاء والتعديل ---
    def test_parties_are_managed_by_manage_parties(self):
        client = self.client_for(self.admin)
        created = client.post(catalog_url("parties"), {"name_ar": "وزارة التعليم", "kind": "MINISTRY"}, format="json")
        self.assertEqual(created.status_code, 201)
        child = client.post(catalog_url("parties"), {"name_ar": "دائرة", "parent": created.data["id"]}, format="json")
        cycle = client.patch(catalog_url("parties", created.data["id"]), {"parent": child.data["id"]}, format="json")
        self.assertEqual(cycle.status_code, 400)
        retired = client.patch(catalog_url("parties", child.data["id"]), {"is_active": False}, format="json")
        self.assertEqual((retired.status_code, retired.data["is_active"]), (200, False))
        settings_only = self.person("settings.only", "GLOBAL", codes.MANAGE_SETTINGS)
        self.assertEqual(self.client_for(settings_only).post(catalog_url("parties"), {"name_ar": "x"},
                                                              format="json").status_code, 403)
        audit = AuditLog.objects.filter(changes__event="catalog_saved", changes__catalog="parties")
        self.assertEqual(audit.count(), 3)

    def test_codes_are_unique_and_fixed(self):
        client = self.client_for(self.admin)
        first = client.post(catalog_url("letter-types"), {"code": "circular", "name_ar": "تعميم"}, format="json")
        self.assertEqual(first.status_code, 201)
        self.assertEqual(client.post(catalog_url("letter-types"), {"code": "circular", "name_ar": "x"},
                                     format="json").status_code, 400)
        self.assertEqual(client.patch(catalog_url("letter-types", first.data["id"]), {"code": "other"},
                                      format="json").status_code, 400)
        renamed = client.patch(catalog_url("letter-types", first.data["id"]), {"name_ar": "تعميم إداري"}, format="json")
        self.assertEqual(renamed.data["name_ar"], "تعميم إداري")
        self.assertEqual(client.patch(catalog_url("letter-types", 999999), {"name_ar": "x"},
                                      format="json").status_code, 404)
        self.assertEqual(client.post(catalog_url("categories"), {"code": "a", "name_ar": "أ", "id": 5},
                                     format="json").status_code, 400)

    def test_a_category_cannot_become_its_own_ancestor(self):
        client = self.client_for(self.admin)
        top = client.post(catalog_url("categories"), {"code": "top", "name_ar": "أعلى"}, format="json").data
        low = client.post(catalog_url("categories"), {"code": "low", "name_ar": "أدنى", "parent": top["id"]},
                          format="json").data
        self.assertEqual(client.patch(catalog_url("categories", top["id"]), {"parent": low["id"]},
                                      format="json").status_code, 400)
        self.assertIsNone(Category.objects.get(pk=top["id"]).parent_id)

    # --- درجات السرية ---
    def test_confidentiality_changes_cannot_hide_every_letter(self):
        client = self.client_for(self.admin)
        normal = ConfidentialityLevel.objects.get(code="normal")
        self.assertEqual(client.patch(catalog_url("confidentiality", normal.pk), {"required_code": codes.VIEW_SECRET},
                                      format="json").status_code, 400)
        self.assertEqual(client.patch(catalog_url("confidentiality", normal.pk), {"required_code": "accounts.view_user"},
                                      format="json").status_code, 400)
        renamed = client.patch(catalog_url("confidentiality", normal.pk), {"name_ar": "عام"}, format="json")
        self.assertEqual(renamed.data["name_ar"], "عام")
        self.assertEqual(ConfidentialityLevel.objects.get(pk=normal.pk).required_code, "")

    def test_a_level_with_letters_cannot_be_switched_off(self):
        letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))
        client = self.client_for(self.admin)
        normal = ConfidentialityLevel.objects.get(code="normal")
        secret = ConfidentialityLevel.objects.get(code="secret")
        self.assertEqual(client.patch(catalog_url("confidentiality", normal.pk), {"is_active": False},
                                      format="json").status_code, 400)
        self.assertEqual(client.patch(catalog_url("confidentiality", secret.pk), {"is_active": False},
                                      format="json").status_code, 200)

    def test_confidentiality_is_managed_by_settings_managers_only(self):
        normal = ConfidentialityLevel.objects.get(code="normal")
        parties_only = self.person("parties.only", "GLOBAL", codes.MANAGE_PARTIES)
        self.assertEqual(self.client_for(parties_only).patch(catalog_url("confidentiality", normal.pk),
                                                             {"name_ar": "x"}, format="json").status_code, 403)


class EventsApiTests(SettingsFixture, TestCase):
    def setUp(self):
        self.make_settings_world()
        AttachmentPolicy.objects.create(max_file_bytes=20_000, max_pages=5)
        self.letter = letters.register_letter(actor=self.clerk, letter=self.draft(self.clerk))
        record = files.add_file(actor=self.clerk, letter=self.letter, upload=upload(), upload_id=uuid.uuid4())
        files.replace_file(actor=self.clerk, attachment=record, upload=upload("c.pdf", pdf_bytes(2)),
                           upload_id=uuid.uuid4(), reason="تصحيح صفحة")
        lifecycle.archive_letter(actor=self.clerk, letter=self.letter)
        lifecycle.restore_letter(actor=self.clerk, letter=self.letter, reason="أُرشف خطأً")

    def events(self, user=None, letter_id=None):
        return self.client_for(user or self.clerk).get(f"/api/archive/letters/{letter_id or self.letter.pk}/events/")

    # --- سجل الأحداث ---
    def test_the_timeline_lists_every_event_in_order(self):
        response = self.events()
        self.assertEqual(response.status_code, 200)
        self.assertEqual([row["kind"] for row in response.data],
                         ["DRAFTED", "REGISTERED", "FILE_ADDED", "FILE_REPLACED", "ARCHIVED", "RESTORED"])
        self.assertEqual(response.data[-1]["details"]["reason"], "أُرشف خطأً")
        self.assertEqual(response.data[0]["actor"]["id"], self.clerk.pk)

    def test_the_timeline_follows_letter_visibility(self):
        sibling = self.person("sibling", "UNIT", codes.VIEW_LETTER, at=self.other)
        hidden, missing = self.events(user=sibling), self.events(letter_id=999999999)
        self.assertEqual((hidden.status_code, missing.status_code), (404, 404))
        self.assertEqual(hidden.content, missing.content)
        draft = self.draft(self.clerk)
        colleague = self.person("colleague", "UNIT", codes.VIEW_LETTER, at=self.dept)
        self.assertEqual(self.events(user=colleague, letter_id=draft.pk).status_code, 404)
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(confidentiality=ConfidentialityLevel.objects.get(
            code="secret"))
        self.assertEqual(self.events().status_code, 404)
        self.assertEqual(APIClient().get(f"/api/archive/letters/{self.letter.pk}/events/").status_code, 401)

    def test_reading_the_timeline_is_not_audited(self):
        before = AuditLog.objects.count()
        self.events()
        self.assertEqual(AuditLog.objects.count(), before)


class SettingsRaceTests(SettingsFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_settings_world()

    # --- التزامن ---
    def test_two_first_saves_at_once_leave_one_policy(self):
        start = threading.Barrier(2)
        values = iter([1_000, 2_000])
        lock = threading.Lock()

        def work():
            with lock:
                size = next(values)
            start.wait(10)
            return self.put_policy(max_file_bytes=size).status_code

        workers = [RaceWorker(f"w{index}", work) for index in range(2)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(30)
        self.assertEqual([worker.result for worker in workers], [200, 200])
        self.assertEqual(AttachmentPolicy.objects.count(), 1)
