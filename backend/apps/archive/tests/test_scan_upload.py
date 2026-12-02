"""مرفقات المسح الضوئي عبر مسار الرفع الحالي: صلاحيتان معاً، وتفاصيل مصدر محددة، والفحص والحدود كما هي.
لا سكنر هنا: الملف PDF مولَّد في الاختبار (بلا وثائق حقيقية)."""

import json
import uuid

from django.core.exceptions import ValidationError
from django.test import TestCase
from rest_framework.test import APIClient

from .. import codes
from ..models import ArchiveEvent, ArchiveFile
from ..services import files, scan
from .test_files import FilesFixture, pdf_bytes, upload

DETAILS = {"connector": "mock", "dpi": 300, "color": "gray", "duplex": True, "paper": "A4", "pages": 2,
           "session": "s3ss10n-abcdef", "model": "Mock Scanner 1.0", "adf": True}


class ScanDetailsTests(TestCase):

    def test_only_known_keys_and_bounded_values_are_kept(self):
        self.assertEqual(scan.clean_details(json.dumps(DETAILS)), DETAILS)
        for connector in ("wia", "sane"):  # ويندوز ولينكس
            self.assertEqual(scan.clean_details(json.dumps({**DETAILS, "connector": connector}))["connector"], connector)
        for bad in ({**DETAILS, "path": "C:/x"}, {**DETAILS, "connector": "usb"}, {**DETAILS, "dpi": 5000},
                    {**DETAILS, "pages": 0}, {**DETAILS, "color": "red"}, {**DETAILS, "session": "../etc"},
                    {**DETAILS, "model": "x" * 200}, {**DETAILS, "duplex": "yes"}, "not json", [1]):
            with self.subTest(bad=bad), self.assertRaises(ValidationError):
                scan.clean_details(bad if isinstance(bad, str) else json.dumps(bad))


class ScanUploadTests(FilesFixture, TestCase):

    def setUp(self):
        self.make_files_world()
        self.station = self.person("scan.clerk", "UNIT", codes.VIEW_LETTER, codes.ADD_FILE, codes.USE_STATION,
                                   codes.REPLACE_FILE, at=self.dept)

    def scan(self, actor, **extra):
        return files.add_file(actor=actor, letter=self.letter, upload=upload("مسح.pdf", pdf_bytes(pages=2)),
                              upload_id=uuid.uuid4(), source=ArchiveFile.Source.SCAN, source_details=DETAILS, **extra)

    def test_a_scan_needs_both_add_file_and_use_station(self):
        with self.assertRaises(Exception):
            self.scan(self.clerk)  # يملك add_file فقط
        self.assertFalse(ArchiveFile.objects.filter(source="SCAN").exists())
        record = self.scan(self.station)
        self.assertEqual((record.source, record.page_count, record.source_details["connector"]), ("SCAN", 2, "mock"))
        event = ArchiveEvent.objects.get(letter=self.letter, kind="FILE_ADDED")
        self.assertEqual(event.details["source"], "SCAN")
        self.assertNotIn("session", json.dumps(event.details))

    def test_api_accepts_a_scan_with_details_and_rejects_bad_ones(self):
        api = APIClient()
        api.force_authenticate(self.station)
        url = f"/api/archive/letters/{self.letter.pk}/files/"
        ok = api.post(url, {"file": upload("مسح.pdf", pdf_bytes(pages=2)), "upload_id": str(uuid.uuid4()),
                            "source": "SCAN", "scan": json.dumps(DETAILS)}, format="multipart")
        self.assertEqual(ok.status_code, 201, ok.data)
        self.assertEqual(ok.data["source"], "SCAN")
        bad = api.post(url, {"file": upload("x.pdf", pdf_bytes(marker="b")), "upload_id": str(uuid.uuid4()),
                             "source": "SCAN", "scan": json.dumps({**DETAILS, "path": "C:/secret"})}, format="multipart")
        self.assertEqual(bad.status_code, 400)
        mixed = api.post(url, {"file": upload("y.pdf", pdf_bytes(marker="c")), "upload_id": str(uuid.uuid4()),
                               "scan": json.dumps(DETAILS)}, format="multipart")
        self.assertEqual(mixed.status_code, 400)
        api.force_authenticate(self.clerk)
        denied = api.post(url, {"file": upload("z.pdf", pdf_bytes(marker="d")), "upload_id": str(uuid.uuid4()),
                                "source": "SCAN", "scan": json.dumps(DETAILS)}, format="multipart")
        self.assertEqual(denied.status_code, 403)

    def test_the_usual_file_checks_still_apply_to_scans(self):
        with self.assertRaises(ValidationError):
            files.add_file(actor=self.station, letter=self.letter, upload=upload("مسح.pdf", b"not a pdf"),
                           upload_id=uuid.uuid4(), source=ArchiveFile.Source.SCAN, source_details=DETAILS)

    def test_a_scan_can_replace_an_attachment(self):
        old = self.add()
        record = files.replace_file(actor=self.station, attachment=old, upload=upload("مسح.pdf", pdf_bytes(pages=3)),
                                    upload_id=uuid.uuid4(), reason="نسخة ممسوحة أوضح", source=ArchiveFile.Source.SCAN,
                                    source_details={**DETAILS, "pages": 3})
        self.assertEqual((record.source, record.supersedes_id), ("SCAN", old.pk))


class ScanReviewTests(FilesFixture, TestCase):
    """مراجعة نهائية: الوصول للوثيقة الممسوحة، وإعادة المحاولة، والتدقيق."""

    def setUp(self):
        self.make_files_world()
        self.station = self.person("scan.clerk", "UNIT", codes.VIEW_LETTER, codes.ADD_FILE, codes.USE_STATION, at=self.dept)

    def test_a_viewer_without_download_cannot_open_the_scanned_file(self):
        from apps.audit.models import AuditLog

        upload_id = uuid.uuid4()
        record = files.add_file(actor=self.station, letter=self.letter, upload=upload("مسح.pdf", pdf_bytes(pages=2)),
                                upload_id=upload_id, source=ArchiveFile.Source.SCAN, source_details=DETAILS)
        viewer = self.person("viewer.only", "UNIT", codes.VIEW_LETTER, at=self.dept)
        api = APIClient()
        api.force_authenticate(viewer)
        self.assertEqual(api.get(f"/api/archive/files/{record.pk}/content/").status_code, 403)
        outsider = self.person("outsider", "UNIT", codes.VIEW_LETTER, codes.DOWNLOAD_FILE, at=self.other)
        api.force_authenticate(outsider)
        self.assertEqual(api.get(f"/api/archive/files/{record.pk}/content/").status_code, 404)
        # إعادة المحاولة بالمعرّف نفسه تعيد المرفق نفسه، لا نسخة ثانية ولا رفض «مكرر».
        again = files.add_file(actor=self.station, letter=self.letter, upload=upload("مسح.pdf", pdf_bytes(pages=2)),
                               upload_id=upload_id, source=ArchiveFile.Source.SCAN, source_details=DETAILS)
        self.assertEqual(again.pk, record.pk)
        self.assertEqual(ArchiveFile.objects.filter(source="SCAN").count(), 1)
        audit = AuditLog.objects.filter(changes__event="file_added", changes__file=record.pk).first()
        self.assertEqual(audit.changes["source"], "SCAN")
        self.assertNotIn(DETAILS["session"], json.dumps(audit.changes))
