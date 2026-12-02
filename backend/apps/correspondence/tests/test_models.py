from django.contrib import admin
from django.db import IntegrityError, transaction
from django.db.models import ProtectedError
from django.test import RequestFactory

from apps.accounts.models import User
from apps.accounts.models.user import AccountDeletionError
from apps.accounts.services.account import create_account

from ..models import Correspondence, CorrespondenceRouteStep, CorrespondenceType
from .base import SETUP, CorrespondenceFixture


class CorrespondenceModelTests(CorrespondenceFixture):
    def setUp(self):
        super().setUp()
        self.letter = self.send(self.lab_staff, self.civil_staff)

    def test_sent_fields_are_immutable(self):
        for field, value in (("subject", "changed"), ("body", "changed"), ("sender_position", self.dean),
                             ("requested_target_position", self.dean), ("created_by", self.user_of(self.dean)),
                             ("correspondence_type", CorrespondenceType.objects.create(code="memo", name_en="Memo"))):
            with self.subTest(field=field):
                letter = Correspondence.objects.get(pk=self.letter.pk)
                setattr(letter, field, value)
                with self.assertRaises(IntegrityError), transaction.atomic():
                    letter.save()
        self.letter.refresh_from_db()
        self.assertEqual((self.letter.subject, self.letter.sender_position), ("Subject", self.lab_staff))

    def test_state_fields_can_still_be_written_by_the_services(self):
        Correspondence.objects.filter(pk=self.letter.pk).update(current_recipient_position=self.civil_staff, status="DELIVERED")
        self.letter.refresh_from_db()
        self.assertEqual(self.letter.status, Correspondence.Status.DELIVERED)

    def test_a_closed_letter_never_changes(self):
        letter = self.act("close", self.send(self.lab_staff, self.cs_head))
        with self.assertRaises(IntegrityError), transaction.atomic():
            Correspondence.objects.filter(pk=letter.pk).update(status="DELIVERED", closed_at=None)

    def test_route_steps_are_append_only(self):
        step = self.letter.route_steps.get()
        with self.assertRaises(IntegrityError), transaction.atomic():
            CorrespondenceRouteStep.objects.filter(pk=step.pk).update(note="rewritten")
        with self.assertRaises(IntegrityError), transaction.atomic():
            CorrespondenceRouteStep.objects.filter(pk=step.pk).delete()
        self.assertEqual(self.letter.route_steps.get().note, "")

    def duplicate_step(self, **overrides):
        step = self.letter.route_steps.get()
        fields = {"correspondence": self.letter, "sequence": 2, "action": "FORWARD", "from_position": step.to_position,
                  "to_position": self.civil_staff, "actor": step.actor, "from_assignment": step.to_assignment,
                  "to_assignment": step.to_assignment, "note": ""}
        fields.update(overrides)
        return CorrespondenceRouteStep.objects.create(**fields)

    def test_sequence_is_unique_per_letter(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            self.duplicate_step(sequence=1)

    def test_database_constraints_on_close_and_return(self):
        for overrides in ({"action": "CLOSE"}, {"action": "RETURN", "note": ""}, {"action": "FORWARD", "to_position": None, "to_assignment": None}):
            with self.subTest(overrides=overrides), self.assertRaises(IntegrityError), transaction.atomic():
                self.duplicate_step(**overrides)

    def test_a_letter_to_itself_and_a_closed_letter_without_a_date_are_refused_by_the_database(self):
        for change in ({"requested_target_position": self.lab_staff}, {"status": "CLOSED"}):
            with self.subTest(change=change), self.assertRaises(IntegrityError), transaction.atomic():
                fields = {"subject": "s", "body": "b", "sender_position": self.lab_staff,
                          "requested_target_position": self.cs_head, "current_recipient_position": self.cs_head,
                          "structure_version": self.version, "status": "DELIVERED", "created_by": self.user_of(self.lab_staff)}
                Correspondence.objects.create(**{**fields, **change})

    def test_history_is_protected(self):
        step = self.letter.route_steps.get()
        for obj in (self.letter, self.lab_staff, step.from_assignment, self.version, self.user_of(self.lab_staff)):
            with self.subTest(obj=obj), self.assertRaises((ProtectedError, IntegrityError, AccountDeletionError)), transaction.atomic():
                obj.delete()

    def test_a_type_in_use_cannot_be_deleted(self):
        memo = CorrespondenceType.objects.create(code="memo", name_en="Memo", name_ar="مذكرة")
        self.send(self.lab_staff, self.cs_head, correspondence_type=memo)
        with self.assertRaises(ProtectedError):
            memo.delete()


class CorrespondenceAdminTests(CorrespondenceFixture):
    def test_history_is_read_only_even_for_a_superuser(self):
        request = RequestFactory().get("/")
        request.user = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        letter = self.send(self.lab_staff, self.cs_head)
        model_admin = admin.site._registry[Correspondence]
        self.assertTrue(model_admin.has_view_permission(request, letter))
        self.assertFalse(model_admin.has_add_permission(request))
        self.assertFalse(model_admin.has_change_permission(request, letter))
        self.assertFalse(model_admin.has_delete_permission(request, letter))
        self.assertNotIn("delete_selected", model_admin.get_actions(request))
        inline = model_admin.get_inline_instances(request, letter)[0]
        self.assertEqual(inline.model, CorrespondenceRouteStep)
        self.assertFalse(inline.has_delete_permission(request, letter))
        self.assertNotIn(CorrespondenceRouteStep, admin.site._registry)

    def test_letters_and_types_are_an_active_superusers_in_the_admin(self):
        from django.contrib.auth.models import Permission as DjangoPermission
        from django.urls import reverse

        clerk = create_account(username="clerk", is_staff=True, actor=SETUP)
        clerk.user_permissions.add(*DjangoPermission.objects.filter(content_type__app_label="correspondence"))
        self.client.force_login(clerk)
        for name in ("correspondence_changelist", "correspondencetype_changelist"):
            with self.subTest(page=name):
                self.assertEqual(self.client.get(reverse(f"admin:correspondence_{name}")).status_code, 403)
        root = User.objects.get(username="dean")
        self.assertFalse(admin.site._registry[Correspondence].has_view_permission(type("R", (), {"user": root})()))
        self.assertIn(CorrespondenceType, admin.site._registry)
