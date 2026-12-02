from decimal import Decimal

from django.contrib.auth import get_user_model
from rest_framework.test import APIClient

from ..models.choices import DocumentType
from ..services.documents import approve_document
from .test_documents import InventoryTestCase


class CustodyHistoryApiTests(InventoryTestCase):
    def setUp(self):
        super().setUp()
        self.api = APIClient()
        self.api.force_authenticate(self.admin)
        self.receive("5")
        approve_document(
            document=self.document(DocumentType.ISSUE, {"quantity": Decimal("3"), "holder": self.ali}), actor=self.admin
        )
        approve_document(
            document=self.document(
                DocumentType.CUSTODY_TRANSFER, {"quantity": Decimal("1"), "holder": self.ali, "to_holder": self.sara}
            ),
            actor=self.admin,
        )

    def history(self, person, **params):
        return self.api.get("/api/inventory/custody/history/", {"holder": person.pk, **params})

    def test_giver_sees_issue_and_transfer_out(self):
        response = self.history(self.ali)
        self.assertEqual(response.status_code, 200)
        rows = {row["doc_type"]: row for row in response.data}
        self.assertEqual(rows[DocumentType.ISSUE]["quantity"], "3.000")
        self.assertEqual(rows[DocumentType.CUSTODY_TRANSFER]["quantity"], "-1.000")
        self.assertEqual(rows[DocumentType.CUSTODY_TRANSFER]["other"], self.sara.pk)

    def test_receiver_sees_who_it_came_from(self):
        response = self.history(self.sara)
        self.assertEqual(len(response.data), 1)
        self.assertEqual(response.data[0]["quantity"], "1.000")
        self.assertEqual(response.data[0]["other"], self.ali.pk)
        self.assertTrue(response.data[0]["document_number"])

    def test_holder_is_required(self):
        self.assertEqual(self.api.get("/api/inventory/custody/history/").status_code, 400)

    def test_user_without_the_warehouse_sees_nothing(self):
        self.api.force_authenticate(get_user_model().objects.create_user(username="clerk", password="pass12345"))
        self.assertEqual(self.history(self.ali).data, [])

    def test_each_person_sees_their_own_custody_without_a_warehouse_grant(self):
        self.api.force_authenticate(self.ali.user)
        data = self.api.get("/api/inventory/custody/mine/").data
        self.assertEqual([row["quantity"] for row in data["items"]], ["2.000"])
        self.assertEqual(len(data["history"]), 2)
        self.api.force_authenticate(self.sara.user)
        self.assertEqual([row["quantity"] for row in self.api.get("/api/inventory/custody/mine/").data["items"]], ["1.000"])
