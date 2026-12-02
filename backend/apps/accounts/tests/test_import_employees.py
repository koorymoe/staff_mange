import io
import tempfile
from pathlib import Path

from django.contrib.auth import get_user_model
from django.core.files.uploadedfile import SimpleUploadedFile
from django.core.management import call_command
from django.test import TestCase, override_settings
from rest_framework.test import APIClient

from apps.accounts.models import UserType
from apps.authorization import services as authorization_services
from apps.organisation.models import UnitMembership
from apps.requests.tests import SETUP, RequestsWorld

CSV = ("الاسم الكامل,الرقم الوظيفي,البريد الإلكتروني,الموبايل,النوع,الوحدة\n"
       "أحمد علي,5001,,,موظف,المالية\n"
       "سارة حسن,,sara@asbat.edu,,تدريسي,\n"
       "زيد فقط,,,,,وحدة غير موجودة\n"
       ",,,,,\n"
       "مكرر,5001,,,,\n")


@override_settings(ENFORCE_POLICY_ACCEPTANCE=False)
class ImportAccountsTests(RequestsWorld, TestCase):
    def setUp(self):
        self.make_world()
        for code, name in (("employee", "موظف"), ("teaching_staff", "تدريسي")):
            UserType.objects.get_or_create(code=code, defaults={"name": name})
        authorization_services.create_permission(actor=SETUP, code="accounts.add_user", name_en="add user")
        self.client = APIClient()
        self.client.force_authenticate(self.root_user)

    def upload(self, confirm=False, text=CSV):
        data = {"file": SimpleUploadedFile("employees.csv", ("﻿" + text).encode("utf-8"), content_type="text/csv")}
        if confirm:
            data["confirm"] = "1"
        return self.client.post("/api/accounts/import/", data, format="multipart")

    def test_only_the_name_is_required_and_gaps_are_notes_not_errors(self):
        response = self.upload()
        self.assertEqual(response.status_code, 200, response.content)
        body = response.json()
        self.assertEqual(body["counts"], {"ready": 3, "skip": 1})
        self.assertNotIn("password", body["rows"][0])  # الفحص لا يعطي كلمات مرور

    def test_confirm_creates_everyone_with_a_password_to_change(self):
        body = self.upload(confirm=True).json()
        rows = {row["name"]: row for row in body["rows"]}
        import base64

        from apps.accounts.xlsx_read import read_rows

        sheet = Path(tempfile.mkdtemp()) / "results.xlsx"
        sheet.write_bytes(base64.b64decode(body["file"]))
        self.assertIn(rows["أحمد علي"]["password"], [cell for row in read_rows(sheet) for cell in row])
        User = get_user_model()
        ahmed = User.objects.get(employee_number="5001")
        self.assertTrue(ahmed.must_change_password)
        self.assertTrue(ahmed.check_password(rows["أحمد علي"]["password"]))
        self.assertTrue(UnitMembership.objects.filter(profile=ahmed.profile, organisation_unit=self.finance).exists())
        sara = User.objects.get(email="sara@asbat.edu")
        self.assertEqual(set(sara.user_types.values_list("code", flat=True)), {"teaching_staff"})
        zaid = rows["زيد فقط"]
        self.assertEqual(zaid["status"], "created")
        self.assertIn("غير موجودة", zaid["notes"])
        self.assertEqual(zaid["login"], zaid["username"])  # بلا رقم ولا بريد: يدخل باسم المستخدم
        self.assertEqual(rows["مكرر"]["status"], "skip")

    def test_people_sign_in_with_number_email_or_username(self):
        rows = {row["name"]: row for row in self.upload(confirm=True).json()["rows"]}
        login = APIClient()
        for kind, who, identifier in (("employee", "أحمد علي", "5001"), ("teaching_staff", "سارة حسن", "sara@asbat.edu"),
                                      ("employee", "زيد فقط", rows["زيد فقط"]["username"])):
            answer = login.post("/api/auth/token/", {"login_method": "identifier", "user_type": kind,
                                                     "identifier": identifier, "password": rows[who]["password"]})
            self.assertEqual(answer.status_code, 200, (who, answer.content))

    def test_a_second_upload_creates_nobody_again(self):
        self.upload(confirm=True)
        self.assertEqual(self.upload(confirm=True).json()["counts"].get("created", 0), 0)

    def test_only_a_superuser_may_import(self):
        self.client.force_authenticate(self.employee)
        self.assertEqual(self.upload().status_code, 403)
        self.assertEqual(self.client.get("/api/accounts/import/template/").status_code, 403)

    def test_the_command_writes_a_results_file(self):
        folder = Path(tempfile.mkdtemp())
        source = folder / "staff.csv"
        source.write_text(CSV, encoding="utf-8-sig")
        call_command("import_employees", str(source), "--confirm", "--actor", "root", stdout=io.StringIO())
        results = (folder / "staff-نتائج.csv").read_text(encoding="utf-8-sig")
        self.assertIn("كلمة المرور", results)
        self.assertIn("أُنشئ", results)
