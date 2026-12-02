import datetime
from decimal import Decimal

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied, ValidationError
from django.test import TestCase

from apps.organisation.tests import make_organisation, make_profile, make_structure_version, make_unit_type, unit

from ..models import Category, Item, ReceiptMethod, StockDocument, StockMove, Warehouse
from ..models.choices import DocumentState, DocumentType, ItemCondition
from ..services import balances
from ..services.documents import approve_document, cancel_document

TODAY = datetime.date(2026, 10, 19)


def ensure_inventory_codes():
    """رموز المخزن والمشتريات من كتالوج الأسباط (لا تُزرع في الهجرات)."""
    from apps.authorization.codes import BUSINESS_CODES
    from apps.authorization.models import Permission

    for entry in BUSINESS_CODES:
        if entry.code.startswith(("inventory.", "procurement.")):
            Permission.objects.get_or_create(
                code=entry.code, defaults={"name_en": entry.name_en, "name_ar": entry.name_ar}
            )


class InventoryTestCase(TestCase):
    @classmethod
    def setUpTestData(cls):
        ensure_inventory_codes()

    def setUp(self):
        self.admin = get_user_model().objects.create_user(username="keeper", password="pass12345", is_superuser=True)
        version = make_structure_version(make_organisation())
        college = unit(version, make_unit_type(), "eng", "Engineering", "الهندسة")
        self.store = Warehouse.objects.create(code="WH-01", name_ar="المخزن الرئيسي", organisation_unit=college)
        self.other_store = Warehouse.objects.create(code="WH-02", name_ar="مخزن الكلية", organisation_unit=college)
        category = Category.objects.get(code="13401")
        self.chair = Item.objects.create(code="13401-001", name_ar="كرسي مكتبي", category=category)
        self.ali = make_profile("ali")
        self.sara = make_profile("sara")
        self.method = ReceiptMethod.objects.create(code="TEST", name_ar="إدخال للاختبار")

    def document(self, doc_type, *lines, **extra):
        if doc_type == DocumentType.RECEIPT:
            extra.setdefault("receipt_method", self.method)
        document = StockDocument.objects.create(
            doc_type=doc_type, date=TODAY, warehouse=self.store, created_by=self.admin, **extra
        )
        for line in lines:
            document.lines.create(item=self.chair, **line)
        return document

    def receive(self, quantity, cost="100"):
        document = self.document(DocumentType.RECEIPT, {"quantity": Decimal(quantity), "unit_cost": Decimal(cost)})
        return approve_document(document=document, actor=self.admin)


class DocumentServiceTests(InventoryTestCase):
    def test_receipt_numbers_the_document_and_adds_stock(self):
        document = self.receive("5")
        self.assertEqual(document.state, DocumentState.APPROVED)
        self.assertEqual(document.number, "IN/2026/0001")
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("5"))
        self.assertEqual(self.receive("1").number, "IN/2026/0002")

    def test_average_cost_follows_receipts(self):
        self.receive("2", cost="100")
        self.receive("2", cost="200")
        self.chair.refresh_from_db()
        self.assertEqual(self.chair.average_cost, Decimal("150.00"))

    def test_issue_moves_stock_into_custody(self):
        self.receive("5")
        issue = self.document(DocumentType.ISSUE, {"quantity": Decimal("3"), "holder": self.ali})
        approve_document(document=issue, actor=self.admin)
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("2"))
        self.assertEqual(balances.custody_of(self.ali, self.chair), Decimal("3"))

    def test_issue_beyond_stock_is_refused_and_writes_nothing(self):
        self.receive("1")
        issue = self.document(DocumentType.ISSUE, {"quantity": Decimal("2"), "holder": self.ali})
        with self.assertRaises(ValidationError):
            approve_document(document=issue, actor=self.admin)
        issue.refresh_from_db()
        self.assertEqual(issue.state, DocumentState.DRAFT)
        self.assertIsNone(issue.number)
        self.assertEqual(StockMove.objects.filter(document=issue).count(), 0)

    def test_transfer_and_return(self):
        self.receive("4")
        approve_document(
            document=self.document(DocumentType.ISSUE, {"quantity": Decimal("4"), "holder": self.ali}), actor=self.admin
        )
        approve_document(
            document=self.document(
                DocumentType.CUSTODY_TRANSFER, {"quantity": Decimal("1"), "holder": self.ali, "to_holder": self.sara}
            ),
            actor=self.admin,
        )
        approve_document(
            document=self.document(
                DocumentType.RETURN,
                {"quantity": Decimal("2"), "holder": self.ali, "condition": ItemCondition.INTACT},
                {"quantity": Decimal("1"), "holder": self.ali, "condition": ItemCondition.DAMAGED},
            ),
            actor=self.admin,
        )
        self.assertEqual(balances.custody_of(self.ali, self.chair), Decimal("0"))
        self.assertEqual(balances.custody_of(self.sara, self.chair), Decimal("1"))
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("2"))

    def test_return_beyond_custody_is_refused(self):
        self.receive("1")
        returned = self.document(DocumentType.RETURN, {"quantity": Decimal("1"), "holder": self.ali})
        with self.assertRaises(ValidationError):
            approve_document(document=returned, actor=self.admin)

    def test_stock_transfer_between_warehouses(self):
        self.receive("3")
        moved = self.document(DocumentType.STOCK_TRANSFER, {"quantity": Decimal("2")}, to_warehouse=self.other_store)
        approve_document(document=moved, actor=self.admin)
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("1"))
        self.assertEqual(balances.on_hand(self.chair, self.other_store), Decimal("2"))

    def test_cancel_reverses_and_refuses_once_stock_moved_on(self):
        receipt = self.receive("2")
        approve_document(
            document=self.document(DocumentType.ISSUE, {"quantity": Decimal("2"), "holder": self.ali}), actor=self.admin
        )
        with self.assertRaises(ValidationError):
            cancel_document(document=receipt, actor=self.admin, reason="خطأ")
        second = self.receive("3")
        reversal = cancel_document(document=second, actor=self.admin, reason="إدخال مكرر")
        second.refresh_from_db()
        self.assertEqual(second.state, DocumentState.CANCELLED)
        self.assertEqual(reversal.reversal_of, second)
        self.assertEqual(balances.on_hand(self.chair, self.store), Decimal("0"))

    def test_ledger_rows_cannot_change(self):
        self.receive("1")
        move = StockMove.objects.first()
        with self.assertRaises(ValueError):
            move.save()
        with self.assertRaises(ValueError):
            StockMove.objects.all().delete()

    def test_user_without_grant_is_refused(self):
        clerk = get_user_model().objects.create_user(username="clerk", password="pass12345")
        document = self.document(DocumentType.RECEIPT, {"quantity": Decimal("1")})
        with self.assertRaises(PermissionDenied):
            approve_document(document=document, actor=clerk)


class DocumentAdminTests(InventoryTestCase):
    def test_approve_action_from_admin(self):
        self.admin.is_staff = True
        self.admin.save()
        self.client.force_login(self.admin)
        document = self.document(DocumentType.RECEIPT, {"quantity": Decimal("2")})
        response = self.client.post(
            "/admin/inventory/stockdocument/",
            {"action": "approve_selected", "_selected_action": [document.pk]},
            follow=True,
        )
        self.assertEqual(response.status_code, 200)
        document.refresh_from_db()
        self.assertEqual(document.state, DocumentState.APPROVED)


class ItemCodeTests(InventoryTestCase):
    def test_new_items_get_the_next_code_of_their_category(self):
        category = Category.objects.get(code="13402")
        first = Item.objects.create(name_ar="مادة أولى", category=category)
        second = Item.objects.create(name_ar="مادة ثانية", category=category)
        self.assertEqual((first.code, second.code), ("13402-001", "13402-002"))
        first.name_ar = "مادة معدلة"
        first.save()
        first.refresh_from_db()
        self.assertEqual(first.code, "13402-001")

    def test_codes_typed_by_hand_are_skipped(self):
        # setUp typed 13401-001 for the chair by hand, so the counter goes on to 002.
        self.assertEqual(Item.objects.create(name_ar="طاولة", category=self.chair.category).code, "13401-002")


class DraftPermissionTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.clerk = get_user_model().objects.create_user(username="clerk", password="pass12345", is_staff=True)

    def test_service_refuses_a_user_without_the_grant(self):
        from ..services.documents import create_draft

        with self.assertRaises(PermissionDenied):
            create_draft(
                actor=self.clerk,
                lines=[{"item": self.chair, "quantity": Decimal("1")}],
                doc_type=DocumentType.RECEIPT, date=TODAY, warehouse=self.store, receipt_method=self.method,
            )
        self.assertFalse(StockDocument.objects.exists())

    def test_api_answers_403(self):
        from rest_framework.test import APIClient

        api = APIClient()
        api.force_authenticate(self.clerk)
        response = api.post(
            "/api/inventory/documents/",
            {
                "doc_type": DocumentType.RECEIPT, "date": str(TODAY), "warehouse": self.store.pk,
                "receipt_method": self.method.pk, "lines": [{"item": self.chair.pk, "quantity": "1"}],
            },
            format="json",
        )
        self.assertEqual(response.status_code, 403)

    def test_admin_form_shows_the_refusal_under_the_warehouse(self):
        from django.contrib.auth.models import Permission as DjangoPermission

        self.clerk.user_permissions.add(DjangoPermission.objects.get(codename="add_stockdocument"))
        self.client.force_login(self.clerk)
        response = self.client.post(
            "/admin/inventory/stockdocument/add/",
            {
                "doc_type": DocumentType.RECEIPT, "date": str(TODAY), "warehouse": self.store.pk,
                "lines-TOTAL_FORMS": "0", "lines-INITIAL_FORMS": "0",
            },
        )
        self.assertEqual(response.status_code, 200)
        self.assertContains(response, "لا تملك صلاحية إنشاء مستند لهذا المخزن")
        self.assertFalse(StockDocument.objects.exists())
