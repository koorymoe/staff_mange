import io
import shutil
import tempfile
from decimal import Decimal

from django.contrib.auth import get_user_model
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import override_settings
from PIL import Image
from rest_framework.test import APIClient

from ..models import StockDocumentAttachment
from ..models.choices import DocumentType
from ..services.documents import cancel_document
from .test_documents import InventoryTestCase

MEDIA = tempfile.mkdtemp()


def pdf(name="receipt.pdf"):
    return SimpleUploadedFile(name, b"%PDF-1.4\n%fake but starts right\n", content_type="application/pdf")


def png(name="scan.png"):
    buffer = io.BytesIO()
    Image.new("RGB", (4, 4), "white").save(buffer, format="PNG")
    return SimpleUploadedFile(name, buffer.getvalue(), content_type="image/png")


@override_settings(MEDIA_ROOT=MEDIA)
class AttachmentApiTests(InventoryTestCase):
    @classmethod
    def tearDownClass(cls):
        super().tearDownClass()
        shutil.rmtree(MEDIA, ignore_errors=True)

    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)

    def url(self, document, tail=""):
        return f"/api/inventory/documents/{document.pk}/attachments/{tail}"

    def draft(self):
        return self.document(DocumentType.RECEIPT, {"quantity": Decimal("1"), "unit_cost": Decimal("10")})

    def test_upload_list_and_open(self):
        document = self.draft()
        response = self.api.post(self.url(document), {"file": pdf(), "note": "وصل المورد"}, format="multipart")
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["original_name"], "receipt.pdf")
        self.assertEqual(response.data["content_type"], "application/pdf")

        listed = self.api.get(self.url(document))
        self.assertEqual([row["note"] for row in listed.data], ["وصل المورد"])

        opened = self.api.get(self.url(document, f"{response.data['id']}/file/"))
        self.assertEqual(opened.status_code, 200)
        self.assertEqual(opened["Content-Type"], "application/pdf")
        self.assertTrue(b"".join(opened.streaming_content).startswith(b"%PDF-"))

    def test_image_is_accepted(self):
        response = self.api.post(self.url(self.draft()), {"file": png()}, format="multipart")
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["content_type"], "image/png")

    def test_scan_can_be_added_after_approval_but_not_removed(self):
        document = self.receive("2")
        response = self.api.post(self.url(document), {"file": pdf()}, format="multipart")
        self.assertEqual(response.status_code, 201, response.data)
        response = self.api.delete(self.url(document, f"{response.data['id']}/"))
        self.assertEqual(response.status_code, 400)
        self.assertEqual(StockDocumentAttachment.objects.count(), 1)

    def test_draft_scan_can_be_removed(self):
        document = self.draft()
        attachment_id = self.api.post(self.url(document), {"file": pdf()}, format="multipart").data["id"]
        response = self.api.delete(self.url(document, f"{attachment_id}/"))
        self.assertEqual(response.status_code, 204)
        self.assertFalse(StockDocumentAttachment.objects.exists())

    def test_cancelled_document_takes_no_scan(self):
        document = self.receive("1")
        cancel_document(document=document, actor=self.admin, reason="خطأ")
        document.refresh_from_db()
        response = self.api.post(self.url(document), {"file": pdf()}, format="multipart")
        self.assertEqual(response.status_code, 400)

    def test_fake_or_wrong_files_are_refused(self):
        document = self.draft()
        fake = SimpleUploadedFile("receipt.pdf", b"not a pdf", content_type="application/pdf")
        self.assertEqual(self.api.post(self.url(document), {"file": fake}, format="multipart").status_code, 400)
        script = SimpleUploadedFile("run.exe", b"MZ....", content_type="application/octet-stream")
        self.assertEqual(self.api.post(self.url(document), {"file": script}, format="multipart").status_code, 400)
        self.assertEqual(self.api.post(self.url(document), {}, format="multipart").status_code, 400)
        self.assertFalse(StockDocumentAttachment.objects.exists())

    def test_user_without_the_warehouse_sees_nothing(self):
        document = self.draft()
        attachment_id = self.api.post(self.url(document), {"file": pdf()}, format="multipart").data["id"]
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        self.api.force_authenticate(clerk)
        self.assertEqual(self.api.get(self.url(document)).status_code, 404)
        self.assertEqual(self.api.get(self.url(document, f"{attachment_id}/file/")).status_code, 404)
        self.assertEqual(self.api.post(self.url(document), {"file": pdf()}, format="multipart").status_code, 404)


@override_settings(MEDIA_ROOT=MEDIA)
class ScannerAttachmentTests(AttachmentApiTests):
    """مسح بالسكنر الحقيقي (معالج الأرشيف نفسه): يُرفق PDF ومعه تفاصيل المسح المنظَّفة."""

    def scan(self, document, details, file=None):
        import json

        return self.api.post(self.url(document), {"file": file or pdf("scan.pdf"), "source": "SCAN", "scan": json.dumps(details)},
                             format="multipart")

    def test_a_scan_keeps_its_clean_details(self):
        document = self.draft()
        response = self.scan(document, {"connector": "wia", "dpi": 200, "color": "gray", "paper": "A4", "pages": 2})
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["source"], "SCAN")
        self.assertEqual(response.data["source_details"]["pages"], 2)
        self.assertEqual(response.data["source_details"]["connector"], "wia")

    def test_a_linux_scan_is_accepted(self):
        response = self.scan(self.draft(), {"connector": "sane", "dpi": 300, "color": "color", "paper": "A4", "pages": 1})
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["source_details"]["connector"], "sane")

    def test_forged_details_or_an_image_are_refused(self):
        document = self.draft()
        self.assertEqual(self.scan(document, {"connector": "wia", "path": "C:/secret"}).status_code, 400)
        self.assertEqual(self.scan(document, {"connector": "evil"}).status_code, 400)
        self.assertEqual(self.scan(document, {"connector": "wia"}, file=png()).status_code, 400)
        self.assertFalse(document.attachments.exists())

    def test_a_plain_upload_stays_an_upload(self):
        response = self.api.post(self.url(self.draft()), {"file": pdf()}, format="multipart")
        self.assertEqual(response.data["source"], "UPLOAD")
        self.assertEqual(response.data["source_details"], {})
