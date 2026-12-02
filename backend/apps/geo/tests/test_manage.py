from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.geo.models import AdministrativeDivision, CountryAdministrativeLevel
from core.system_actor import system_actor

from .helpers import continent, country, division, division_type

BASE = "/api/geo/manage/"


def client_for(user):
    client = APIClient()
    client.force_authenticate(user)
    return client


class ManageFixture(TestCase):
    def setUp(self):
        self.root = create_account(username="geo.root", is_staff=True, is_superuser=True, actor=system_actor("geo tests"))
        self.clerk = create_account(username="geo.clerk")
        self.iq = country(continent("AS", "آسيا"), "IQ", "العراق")
        self.gov, self.dist, self.sub = division_type("governorate", "محافظة"), division_type("district", "قضاء"), division_type("subdistrict", "ناحية")
        for depth, kind in enumerate((self.gov, self.dist, self.sub)):
            CountryAdministrativeLevel.objects.create(country=self.iq, depth=depth, division_type=kind)
        self.baghdad = division(self.iq, "IQG08", "بغداد", kind=self.gov)
        self.karkh = division(self.iq, "IQG08Q01", "الكرخ", parent=self.baghdad, kind=self.dist)
        self.mansour = division(self.iq, "IQG08Q01N01", "المنصور", parent=self.karkh, kind=self.sub)
        self.basra = division(self.iq, "IQG02", "البصرة", kind=self.gov)
        self.api = client_for(self.root)


class TreeTests(ManageFixture):
    def test_permissions(self):
        self.assertEqual(client_for(self.clerk).get(BASE + "tree/").status_code, 403)
        self.assertEqual(client_for(self.clerk).post(BASE + "divisions/", {"name_ar": "x"}, format="json").status_code, 403)
        self.assertFalse(client_for(self.clerk).get(BASE + "access/").data["can_manage"])
        self.assertTrue(self.api.get(BASE + "access/").data["can_manage"])

    def test_tree_levels(self):
        top = self.api.get(BASE + "tree/").data
        self.assertEqual({row["name_ar"] for row in top["results"]}, {"بغداد", "البصرة"})
        baghdad = next(row for row in top["results"] if row["code"] == "IQG08")
        self.assertEqual(baghdad["children"], 1)
        under = self.api.get(BASE + "tree/", {"parent": self.baghdad.pk}).data
        self.assertEqual([row["name_ar"] for row in under["results"]], ["الكرخ"])
        self.assertEqual(under["trail"][0]["name_ar"], "بغداد")

    def test_add_district_gets_type_and_next_code(self):
        response = self.api.post(BASE + "divisions/", {"parent": self.baghdad.pk, "name_ar": "الرصافة", "name_en": "Rusafa"}, format="json")
        self.assertEqual(response.status_code, 201, response.data)
        created = AdministrativeDivision.objects.get(pk=response.data["id"])
        self.assertEqual((created.code, created.division_type, created.parent), ("IQG08Q02", self.dist, self.baghdad))
        self.assertEqual(self.api.post(BASE + "divisions/", {"parent": self.baghdad.pk, "name_ar": "الرصافة"}, format="json").status_code, 400)
        self.assertTrue(AuditLog.objects.filter(changes__event="division_created").exists())

    def test_cannot_add_below_last_level(self):
        self.assertEqual(self.api.post(BASE + "divisions/", {"parent": self.mansour.pk, "name_ar": "x"}, format="json").status_code, 400)

    def test_rename_and_deactivate_cascades(self):
        self.assertEqual(self.api.patch(f"{BASE}divisions/{self.karkh.pk}/", {"name_ar": "الكرخ الجديد"}, format="json").status_code, 200)
        off = self.api.patch(f"{BASE}divisions/{self.baghdad.pk}/", {"is_active": False}, format="json")
        self.assertEqual(off.data["affected"], 3)
        self.assertFalse(AdministrativeDivision.objects.get(pk=self.mansour.pk).is_active)
        self.assertEqual(self.api.patch(f"{BASE}divisions/{self.karkh.pk}/", {"is_active": True}, format="json").status_code, 400)

    def test_inactive_hidden_from_pickers(self):
        self.api.patch(f"{BASE}divisions/{self.basra.pk}/", {"is_active": False}, format="json")
        picker = client_for(self.clerk).get("/api/geo/administrative-divisions/", {"country": self.iq.pk}).data
        names = [row["name_ar"] for row in (picker["results"] if isinstance(picker, dict) else picker)]
        self.assertEqual(names, ["بغداد"])
        self.assertEqual(client_for(self.clerk).get(f"/api/geo/administrative-divisions/{self.basra.pk}/").status_code, 200)

    def test_move_subdistrict_up_to_district(self):
        moved = self.api.post(f"{BASE}divisions/{self.mansour.pk}/move/", {"parent": self.baghdad.pk}, format="json")
        self.assertEqual(moved.status_code, 200, moved.data)
        mansour = AdministrativeDivision.objects.get(pk=self.mansour.pk)
        self.assertEqual((mansour.parent, mansour.division_type), (self.baghdad, self.dist))
        self.assertEqual(self.api.post(f"{BASE}divisions/{self.baghdad.pk}/move/", {"parent": self.karkh.pk}, format="json").status_code, 400)


class ImportTests(ManageFixture):
    def upload(self, stage, text, name="d.csv"):
        return self.api.post(f"{BASE}import/{stage}/", {"file": SimpleUploadedFile(name, text.encode("utf-8"))}, format="multipart")

    CSV = "code,name_ar,name_en,parent_code\nIQG08Q01,الكرخ المحدّث,Karkh,IQG08\n,الرصافة,Rusafa,IQG08\nIQG02Q09,الزبير,Zubair,IQG02\n"

    def test_preview_changes_nothing(self):
        plan = self.upload("preview", self.CSV).data
        self.assertEqual((len(plan["new"]), len(plan["renamed"]), plan["errors"]), (2, 1, []))
        self.assertFalse(AdministrativeDivision.objects.filter(name_ar="الرصافة").exists())

    def test_apply_is_atomic_and_audited(self):
        self.assertEqual(self.upload("apply", self.CSV).status_code, 200)
        self.assertTrue(AdministrativeDivision.objects.filter(name_ar="الرصافة", parent=self.baghdad, division_type=self.dist).exists())
        self.assertEqual(AdministrativeDivision.objects.get(code="IQG08Q01").name_ar, "الكرخ المحدّث")
        self.assertTrue(AuditLog.objects.filter(changes__event="divisions_import_applied").exists())

    def test_errors_block_everything(self):
        bad = self.CSV + "IQX,مجهول,X,NOPE\n"
        self.assertEqual(len(self.upload("preview", bad).data["errors"]), 1)
        self.assertEqual(self.upload("apply", bad).status_code, 400)
        self.assertFalse(AdministrativeDivision.objects.filter(name_ar="الرصافة").exists())

    def test_rejects_other_formats(self):
        self.assertEqual(self.upload("preview", "x", name="d.txt").status_code, 400)


def _xlsx(rows):
    import io
    import zipfile

    def cell(ref, text):
        return f'<c r="{ref}" t="inlineStr"><is><t>{text}</t></is></c>'

    body = "".join(
        f'<row r="{r}">' + "".join(cell(f"{chr(65 + c)}{r}", value) for c, value in enumerate(row)) + "</row>"
        for r, row in enumerate(rows, start=1))
    sheet = ('<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
             f"<sheetData>{body}</sheetData></worksheet>")
    buffer = io.BytesIO()
    with zipfile.ZipFile(buffer, "w") as book:
        book.writestr("xl/worksheets/sheet1.xml", sheet)
    return buffer.getvalue()


class ExcelTests(ManageFixture):
    def test_reads_xlsx(self):
        data = _xlsx([["name_ar", "parent_code"], ["الأعظمية", "IQG08"]])
        plan = self.api.post(f"{BASE}import/preview/", {"file": SimpleUploadedFile("d.xlsx", data)}, format="multipart").data
        self.assertEqual([item["name_ar"] for item in plan["new"]], ["الأعظمية"])
        self.assertEqual(plan["missing"], [{"code": "IQG08Q01", "name_ar": "الكرخ"}])
