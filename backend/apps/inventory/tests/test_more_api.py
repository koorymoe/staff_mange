from decimal import Decimal

from rest_framework.test import APIClient

from ..models import Category, LocationType, StockDocument
from ..models.choices import DocumentType
from .test_documents import TODAY, InventoryTestCase


class MoreApiTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)

    def test_a_draft_can_be_changed_then_deleted(self):
        draft = self.document(DocumentType.RECEIPT, {"quantity": Decimal("2"), "unit_cost": Decimal("10")})
        response = self.api.patch(
            f"/api/inventory/documents/{draft.pk}/",
            {"notes": "مصحح", "lines": [{"item": self.chair.pk, "quantity": "7", "unit_cost": "10"}]},
            format="json",
        )
        self.assertEqual(response.status_code, 200, response.data)
        self.assertEqual(response.data["notes"], "مصحح")
        self.assertEqual([line["quantity"] for line in response.data["lines"]], ["7.000"])

        response = self.api.delete(f"/api/inventory/documents/{draft.pk}/")
        self.assertEqual(response.status_code, 204)
        self.assertFalse(StockDocument.objects.filter(pk=draft.pk).exists())

    def test_an_approved_document_is_not_changed_or_deleted(self):
        document = self.receive("1")
        response = self.api.patch(f"/api/inventory/documents/{document.pk}/", {"notes": "x"}, format="json")
        self.assertEqual(response.status_code, 400)
        response = self.api.delete(f"/api/inventory/documents/{document.pk}/")
        self.assertEqual(response.status_code, 400)

    def test_documents_filter_by_date_and_type(self):
        self.receive("1")
        response = self.api.get(f"/api/inventory/documents/?from={TODAY}&to={TODAY}&doc_type=RECEIPT")
        self.assertEqual(response.data["count"], 1)
        response = self.api.get("/api/inventory/documents/?from=2000-01-01&to=2000-01-02")
        self.assertEqual(response.data["count"], 0)
        response = self.api.get("/api/inventory/documents/?from=bad")
        self.assertEqual(response.status_code, 400)

    def test_summary_totals_every_warehouse(self):
        self.receive("3", cost="20")
        response = self.api.get("/api/inventory/warehouses/summary/")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data["total_value"], Decimal("60.00"))

    def test_warehouse_and_location_can_be_added(self):
        response = self.api.post(
            "/api/inventory/warehouses/",
            {"code": "WH-09", "name_ar": "مخزن جديد", "organisation_unit": self.store.organisation_unit_id},
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        kind = LocationType.objects.first() or LocationType.objects.create(code="SHELF", name_ar="رف")
        response = self.api.post(
            "/api/inventory/locations/",
            {"warehouse": self.store.pk, "code": "R1", "name": "رف 1", "kind": kind.pk},
            format="json",
        )
        self.assertEqual(response.status_code, 201, response.data)
        response = self.api.get(f"/api/inventory/locations/?warehouse={self.store.pk}")
        self.assertEqual(response.data["count"], 1)

    def test_people_search(self):
        response = self.api.get("/api/inventory/people/?search=ali")
        self.assertEqual(response.status_code, 200)
        self.assertEqual([row["id"] for row in response.data["results"]], [self.ali.pk])

    def test_bad_query_id_is_a_400(self):
        response = self.api.get("/api/inventory/items/?category=abc")
        self.assertEqual(response.status_code, 400)

    def test_framework_messages_are_in_arabic(self):
        response = self.api.post("/api/inventory/items/", {}, format="json")
        self.assertEqual(response.status_code, 400)
        self.assertEqual(response.data["name_ar"], ["هذا الحقل مطلوب."])


class ItemDetailsApiTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)
        from ..models import AttributeValueType

        self.number = AttributeValueType.objects.get(code="NUMBER")
        self.choice = AttributeValueType.objects.get(code="CHOICE")

    def attribute(self, **data):
        return self.api.post("/api/inventory/category-attributes/", {"category": self.chair.category_id, **data}, format="json")

    def test_pack_unit_can_be_added_used_and_then_not_deleted(self):
        response = self.api.post("/api/inventory/pack-units/", {"item": self.chair.pk, "name": "كرتون", "quantity": "12"}, format="json")
        self.assertEqual(response.status_code, 201, response.data)
        pack = response.data["id"]
        self.assertEqual(self.api.get(f"/api/inventory/pack-units/?item={self.chair.pk}").data["count"], 1)
        self.document(DocumentType.RECEIPT, {"pack_unit_id": pack, "pack_count": Decimal("2"), "unit_cost": Decimal("1")})
        response = self.api.delete(f"/api/inventory/pack-units/{pack}/")
        self.assertEqual(response.status_code, 400)

    def test_a_choice_attribute_needs_options_and_checks_the_value(self):
        self.assertEqual(self.attribute(name="اللون", value_type=self.choice.pk).status_code, 400)
        attribute = self.attribute(name="اللون", value_type=self.choice.pk, options="أسود\nأبيض").data["id"]
        bad = self.api.post("/api/inventory/item-attributes/", {"item": self.chair.pk, "attribute": attribute, "value": "أحمر"}, format="json")
        self.assertEqual(bad.status_code, 400)
        self.assertIn("أسود", str(bad.data["value"]))
        good = self.api.post("/api/inventory/item-attributes/", {"item": self.chair.pk, "attribute": attribute, "value": "أسود"}, format="json")
        self.assertEqual(good.status_code, 201, good.data)

    def test_a_number_attribute_refuses_text(self):
        attribute = self.attribute(name="الوزن", value_type=self.number.pk, unit="كغم").data["id"]
        response = self.api.post("/api/inventory/item-attributes/", {"item": self.chair.pk, "attribute": attribute, "value": "ثقيل"}, format="json")
        self.assertEqual(response.status_code, 400)

    def test_an_attribute_of_another_category_is_refused(self):
        other = Category.objects.exclude(pk=self.chair.category_id).filter(parent__isnull=True).first()
        response = self.api.post(
            "/api/inventory/category-attributes/", {"category": other.pk, "name": "الدقة", "value_type": self.number.pk}, format="json"
        )
        response = self.api.post("/api/inventory/item-attributes/", {"item": self.chair.pk, "attribute": response.data["id"], "value": "5"}, format="json")
        self.assertEqual(response.status_code, 400)


class JournalApiTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)

    def url(self):
        return f"/api/inventory/warehouses/{self.store.pk}/journal/?from={TODAY}&to={TODAY}"

    def test_journal_lists_the_moves_and_their_fingerprint_is_stable(self):
        self.receive("5", cost="10")
        first = self.api.get(self.url())
        self.assertEqual(first.status_code, 200, first.data)
        self.assertEqual(first.data["count"], 1)
        self.assertEqual(first.data["total_in"], Decimal("5"))
        self.assertEqual(first.data["value_in"], Decimal("50"))
        self.assertEqual(self.api.get(self.url()).data["fingerprint"], first.data["fingerprint"])

    def test_a_changed_record_changes_the_fingerprint(self):
        from ..models import StockMove

        self.receive("5", cost="10")
        before = self.api.get(self.url()).data["fingerprint"]
        # What someone tampering with the database directly would do; the app itself refuses to.
        StockMove.objects.filter(pk=StockMove.objects.get().pk)._raw_delete(StockMove.objects.db)
        self.assertNotEqual(self.api.get(self.url()).data["fingerprint"], before)

    def test_the_period_is_required(self):
        response = self.api.get(f"/api/inventory/warehouses/{self.store.pk}/journal/")
        self.assertEqual(response.status_code, 400)
