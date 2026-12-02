from django.contrib.auth import get_user_model
from rest_framework.test import APIClient

from apps.audit.models import AuditLog
from apps.authorization import services as authorization
from apps.authorization.models import Permission, Scope
from core.system_actor import system_actor

from .. import codes
from ..models import Category, Item, LocationType, ReceiptMethod, Supplier, UnitOfMeasure
from ..models.choices import TrackingMode
from .test_documents import InventoryTestCase

SETUP = system_actor("catalogue test setup")


class CatalogueApiTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.keeper = get_user_model().objects.create_user(username="keeper2", password="pass12345")
        role = authorization.create_role(actor=SETUP, code="catalogue-editor", name_en="Catalogue editor")
        authorization.grant_role_permission(
            actor=SETUP, role=role, permission=Permission.objects.get(code=codes.MANAGE_CATALOGUE)
        )
        scope = authorization.get_or_create_scope(actor=SETUP, scope_type=Scope.Type.GLOBAL)[0]
        authorization.assign_role(actor=SETUP, profile=self.keeper.profile, role=role, scope=scope)
        self.editor = APIClient()
        self.editor.force_authenticate(self.keeper)
        self.reader = APIClient()
        self.reader.force_authenticate(get_user_model().objects.create_user(username="reader", password="pass12345"))

    def test_editor_adds_an_item_and_gets_its_code(self):
        category = Category.objects.get(code="13402")
        response = self.editor.post(
            "/api/inventory/items/",
            {"name_ar": "خزانة", "category": category.pk, "code": "IGNORED", "average_cost": "999"},
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["code"], "13402-001")
        self.assertEqual(response.data["average_cost"], "0.00")
        self.assertEqual(response.data["unit_display"], "قطعة")
        self.assertFalse(response.data["is_approved"])
        item = Item.objects.get(pk=response.data["id"])
        self.assertTrue(AuditLog.objects.filter(target_object_id=item.pk, action=AuditLog.Action.CREATE).exists())

    def test_editor_changes_and_retires_instead_of_deleting(self):
        response = self.editor.patch(f"/api/inventory/items/{self.chair.pk}/", {"reorder_level": "4"}, format="json")
        self.assertEqual(response.status_code, 200, response.data)
        self.assertEqual(response.data["reorder_level"], "4.000")
        response = self.editor.patch(f"/api/inventory/items/{self.chair.pk}/", {"is_active": False}, format="json")
        self.assertFalse(response.data["is_active"])
        self.assertEqual(self.editor.delete(f"/api/inventory/items/{self.chair.pk}/").status_code, 405)

    def test_reader_reads_but_cannot_write(self):
        self.assertEqual(self.reader.get("/api/inventory/items/").status_code, 200)
        response = self.reader.post("/api/inventory/suppliers/", {"code": "S9", "name_ar": "مورد"}, format="json")
        self.assertEqual(response.status_code, 403)
        self.assertFalse(Supplier.objects.filter(code="S9").exists())

    def test_suppliers_and_receipt_methods(self):
        response = self.editor.post("/api/inventory/suppliers/", {"code": "S9", "name_ar": "مورد"}, format="json")
        self.assertEqual(response.status_code, 201, response.data)
        response = self.editor.post(
            "/api/inventory/receipt-methods/",
            {"code": "GRANT", "name_ar": "منحة دولية", "requires_reference": True},
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        self.assertTrue(ReceiptMethod.objects.get(code="GRANT").requires_reference)

    def test_category_rules(self):
        parent = Category.objects.get(code="13401")
        response = self.editor.post(
            "/api/inventory/categories/",
            {"code": "1340101", "name_ar": "كراسي", "parent": parent.pk, "kind": parent.kind_id, "tracking": "NONE"},
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        child = response.data["id"]
        response = self.editor.patch(f"/api/inventory/categories/{parent.pk}/", {"parent": child}, format="json")
        self.assertEqual(response.status_code, 400)

        self.receive("1")
        response = self.editor.patch(
            f"/api/inventory/categories/{parent.pk}/", {"tracking": TrackingMode.SERIAL}, format="json"
        )
        self.assertEqual(response.status_code, 400)

    def test_item_with_moves_keeps_its_tracking(self):
        self.receive("1")
        serial_category = Category.objects.get(code="13403")
        serial_category.tracking = TrackingMode.SERIAL
        serial_category.save()
        response = self.editor.patch(
            f"/api/inventory/items/{self.chair.pk}/", {"category": serial_category.pk}, format="json"
        )
        self.assertEqual(response.status_code, 400)

    def test_duplicate_name_is_a_400(self):
        response = self.editor.post(
            "/api/inventory/items/", {"name_ar": self.chair.name_ar, "category": self.chair.category_id}, format="json"
        )
        self.assertEqual(response.status_code, 400)


class LookupTableTests(CatalogueApiTests):
    def test_old_lists_became_rows(self):
        self.assertEqual(
            set(UnitOfMeasure.objects.values_list("code", flat=True)), {"PIECE", "SET", "KG", "LITER", "METER", "ROLL"}
        )
        self.assertEqual(Category.objects.get(code="13401").kind.code, "FIXED")

    def test_a_new_unit_is_added_and_used_without_code_changes(self):
        response = self.editor.post("/api/inventory/units/", {"code": "BOX", "name_ar": "علبة"}, format="json")
        self.assertEqual(response.status_code, 201, response.data)
        response = self.editor.patch(f"/api/inventory/items/{self.chair.pk}/", {"unit": response.data["id"]}, format="json")
        self.assertEqual(response.data["unit_display"], "علبة")

    def test_retired_rows_leave_the_drop_down(self):
        LocationType.objects.filter(code="BIN").update(is_active=False)
        codes = {row["code"] for row in self.reader.get("/api/inventory/location-types/?active=1").data["results"]}
        self.assertNotIn("BIN", codes)
        self.assertIn("SHELF", codes)

    def test_readers_cannot_edit_lists(self):
        response = self.reader.post("/api/inventory/category-types/", {"code": "X", "name_ar": "س"}, format="json")
        self.assertEqual(response.status_code, 403)

    def test_is_approved_is_editable_and_shown(self):
        supplier = Supplier.objects.create(code="S1", name_ar="شركة")
        response = self.editor.patch(f"/api/inventory/suppliers/{supplier.pk}/", {"is_approved": True}, format="json")
        self.assertTrue(response.data["is_approved"])
        admin = APIClient()
        admin.force_authenticate(self.admin)
        self.assertIn("is_approved", admin.get(f"/api/inventory/warehouses/{self.store.pk}/").data)


class ExtraDetailTests(CatalogueApiTests):
    def test_item_details_and_barcode_search(self):
        response = self.editor.patch(
            f"/api/inventory/items/{self.chair.pk}/",
            {"barcode": "6291041500213", "brand": "Ikea", "model_number": "MARKUS", "max_level": "20"},
            format="json",
        )
        self.assertEqual(response.status_code, 200, response.data)
        found = self.reader.get("/api/inventory/items/?search=6291041500213").data["results"]
        self.assertEqual([row["id"] for row in found], [self.chair.pk])

    def test_empty_barcodes_do_not_clash(self):
        first = Item.objects.create(name_ar="أ", category=self.chair.category, barcode="")
        second = Item.objects.create(name_ar="ب", category=self.chair.category, barcode="  ")
        self.assertIsNone(first.barcode)
        self.assertIsNone(second.barcode)

    def test_max_level_cannot_sit_below_the_reorder_level(self):
        response = self.editor.patch(
            f"/api/inventory/items/{self.chair.pk}/", {"reorder_level": "5", "max_level": "3"}, format="json"
        )
        self.assertEqual(response.status_code, 400)

    def test_reorder_report_suggests_filling_up_to_the_maximum(self):
        from ..services import reports

        self.chair.reorder_level = 5
        self.chair.max_level = 20
        self.chair.save()
        self.receive("2")
        [row] = reports.reorder_list([self.store])
        self.assertEqual(row["suggested_order"], 18)

    def test_warehouse_keeper_and_supplier_contact(self):
        self.store.keeper = self.ali
        self.store.save()
        admin = APIClient()
        admin.force_authenticate(self.admin)
        self.assertEqual(admin.get(f"/api/inventory/warehouses/{self.store.pk}/").data["keeper"], self.ali.pk)
        response = self.editor.post(
            "/api/inventory/suppliers/",
            {"code": "S7", "name_ar": "شركة الرافدين", "contact_person": "أحمد", "commercial_register": "CR-55"},
            format="json",
        )
        self.assertEqual(response.data["contact_person"], "أحمد")
