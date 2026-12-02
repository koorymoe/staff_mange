"""إشعارات الملف: طلب التعديل للموافقين، ونتيجته وتوثيق الوثيقة لصاحبها، وبلا تكرار."""

import shutil
import tempfile

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import override_settings

from apps.accounts.services.account import create_account
from apps.hr import codes
from apps.hr.models import SectionPolicy
from apps.notifications.models import NotificationDelivery

from .test_personal_record import HrFixture, record_url

PDF = b"%PDF-1.4\n%test\n"


def inbox(user):
    return list(NotificationDelivery.objects.filter(recipient=user).values_list("notification__title", flat=True))


class NotifyTests(HrFixture):
    def setUp(self):
        super().setUp()
        media = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, media, ignore_errors=True)
        self.enterContext(override_settings(MEDIA_ROOT=media))
        self.approver = create_account(username="hr.approver")
        self.grant(self.approver, codes.APPROVE_RECORD)
        self.grant(self.approver, codes.VIEW_RECORD)

    def test_change_request_reaches_approver_and_result_reaches_employee(self):
        self.client_for(self.hr_clerk).put(record_url(self.employee), {"first_name_ar": "علي"}, format="json")
        SectionPolicy.objects.create(section="names", self_mode="request")
        with self.captureOnCommitCallbacks(execute=True):
            response = self.client_for(self.employee).put("/api/hr/me/", {"first_name_ar": "عليّ"}, format="json")
        self.assertEqual(response.status_code, 200, response.data)
        self.assertIn("طلب تعديل ملف بانتظار الموافقة", inbox(self.approver))
        change = response.data["pending"]["id"]
        with self.captureOnCommitCallbacks(execute=True):
            rejected = self.client_for(self.approver).post(f"/api/hr/staff/{self.employee.pk}/record/changes/{change}/reject/", {"reason": "غير مطابق"})
        self.assertEqual(rejected.status_code, 200, rejected.data)
        self.assertIn("رُفض طلب التعديل", inbox(self.employee))

    def test_document_review_notifies_owner_once(self):
        doc = self.client_for(self.hr_clerk).post(f"/api/hr/staff/{self.employee.pk}/documents/", {
            "kind": "national_id", "file": SimpleUploadedFile("a.pdf", PDF)}).data["id"]
        reviewer = create_account(username="hr.reviewer2")
        self.grant(reviewer, codes.CHANGE_RECORD)
        with self.captureOnCommitCallbacks(execute=True):
            ok = self.client_for(reviewer).post(f"/api/hr/staff/{self.employee.pk}/documents/{doc}/review/", {"decision": "VERIFIED"})
        self.assertEqual(ok.status_code, 200, ok.data)
        self.assertEqual(inbox(self.employee).count("وُثّقت وثيقتك"), 1)
