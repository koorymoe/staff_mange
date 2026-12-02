"""تصنيفات أنواع المهام (التبويبات) وأمر إدخال القائمة."""

from io import StringIO

from django.core.management import call_command
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from core.system_actor import system_actor

from .models import AssignmentCategory, AssignmentType


class CategoryTests(TestCase):
    def setUp(self):
        actor = system_actor("test")
        self.root = create_account(username="root", is_superuser=True, is_staff=True, actor=actor)
        self.worker = create_account(username="worker", actor=actor)

    def test_load_dry_run_then_idempotent_and_keeps_existing(self):
        AssignmentType.objects.create(code="ADMIN_TXN", name_ar="اسم قديم")
        call_command("load_assignment_types", stdout=StringIO())
        self.assertFalse(AssignmentCategory.objects.exists())
        call_command("load_assignment_types", "--confirm", "--actor", "root", stdout=StringIO())
        self.assertEqual(AssignmentCategory.objects.count(), 6)
        self.assertEqual(AssignmentType.objects.count(), 54)
        old = AssignmentType.objects.get(code="ADMIN_TXN")
        self.assertEqual(old.name_ar, "اسم قديم")  # لا يُغيَّر الموجود
        self.assertEqual(old.category.code, "ADMIN")
        self.assertEqual(AssignmentType.objects.get(code="BUDGET_PREP").category.code, "FINANCE")
        call_command("load_assignment_types", "--confirm", "--actor", "root", stdout=StringIO())
        self.assertEqual(AssignmentType.objects.count(), 54)

    def test_api_add_category_and_move_type(self):
        client = APIClient()
        client.force_authenticate(self.worker)
        self.assertEqual(client.post("/api/assignments/categories/", {"code": "x", "name_ar": "س"}, format="json").status_code, 403)
        client.force_authenticate(self.root)
        made = client.post("/api/assignments/categories/", {"code": "legal", "name_ar": "المهام القانونية"}, format="json")
        self.assertEqual(made.status_code, 201, made.data)
        kind = AssignmentType.objects.create(code="contract", name_ar="مراجعة عقد")
        moved = client.post(f"/api/assignments/types/{kind.pk}/", {"category": made.data["id"]}, format="json")
        self.assertEqual(moved.status_code, 200, moved.data)
        self.assertEqual(moved.data["category"], made.data["id"])
        off = client.post(f"/api/assignments/categories/{made.data['id']}/", {"is_active": False}, format="json")
        self.assertFalse(off.data["is_active"])
        options = client.get("/api/assignments/options/").data
        self.assertTrue(any(row["code"] == "legal" for row in options["categories"]))
