from django.core.exceptions import ValidationError
from django.db import IntegrityError, connection, models, transaction
from django.db.migrations.executor import MigrationExecutor
from django.db.models import ProtectedError
from django.test import TestCase, TransactionTestCase

from apps.accounts.models import User, UserType, UserTypeAssignment
from apps.accounts.services.account import create_account

SEEDED = {"student": "طالب", "teaching_staff": "تدريسي", "employee": "موظف", "other": "أخرى"}


def user_type(code):
    return UserType.objects.get(code=code)


def codes(user):
    return sorted(User.objects.get(pk=user.pk).user_types.values_list("code", flat=True))


class UserTypeModelTests(TestCase):
    def test_basic_user_types_are_seeded(self):
        self.assertEqual(dict(UserType.objects.values_list("code", "name")), SEEDED)
        self.assertTrue(all(UserType.objects.values_list("is_active", flat=True)))

    def test_create_user_type(self):
        new_type = UserType.objects.create(code="visitor", name="زائر", description="حساب مؤقت")
        self.assertTrue(new_type.is_active)
        self.assertEqual(str(new_type), "زائر")

    def test_code_is_unique(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            UserType.objects.create(code="student", name="طالب آخر")

    def test_user_type_can_be_deactivated(self):
        student = user_type("student")
        student.is_active = False
        student.save()
        self.assertFalse(user_type("student").is_active)


class UserTypeAssignmentTests(TestCase):
    def setUp(self):
        self.student = user_type("student")
        self.employee = user_type("employee")

    def test_account_is_linked_to_user_type(self):
        user = create_account(username="student.one", user_types=[self.student])

        self.assertEqual(codes(user), ["student"])
        self.assertIn(user, self.student.users.all())

    def test_account_can_hold_several_user_types(self):
        user = create_account(username="student.employee", user_types=[self.student, self.employee])

        self.assertEqual(codes(user), ["employee", "student"])
        self.assertEqual(UserTypeAssignment.objects.filter(user=user).count(), 2)

    def test_other_can_be_combined_with_any_type(self):
        user = create_account(username="mixed", user_types=[user_type("other"), self.student, self.employee])
        self.assertEqual(codes(user), ["employee", "other", "student"])

    def test_user_types_are_optional(self):
        self.assertEqual(codes(create_account(username="unclassified")), [])

    def test_same_type_is_not_assigned_twice(self):
        user = create_account(username="repeated", user_types=[self.student, self.student])
        self.assertEqual(UserTypeAssignment.objects.filter(user=user).count(), 1)

        with self.assertRaises(IntegrityError), transaction.atomic():
            UserTypeAssignment.objects.create(user=user, user_type=self.student)

    def test_user_types_can_be_changed(self):
        user = create_account(username="moving", user_types=[self.student])
        user.user_types.add(self.employee)
        self.assertEqual(codes(user), ["employee", "student"])

        user.user_types.remove(self.student)
        self.assertEqual(codes(user), ["employee"])

    def test_inactive_user_type_cannot_be_assigned_to_new_account(self):
        self.student.is_active = False
        self.student.save()
        with self.assertRaises(ValidationError):
            create_account(username="late", user_types=[self.employee, self.student])
        self.assertFalse(User.objects.filter(username="late").exists())

    def test_existing_accounts_keep_deactivated_user_type(self):
        user = create_account(username="kept", user_types=[self.student, self.employee])
        self.student.is_active = False
        self.student.save()
        self.assertEqual(codes(user), ["employee", "student"])

    def test_user_type_in_use_cannot_be_deleted(self):
        user = create_account(username="protected", user_types=[self.student])
        with self.assertRaises(ProtectedError):
            self.student.delete()
        self.assertTrue(UserType.objects.filter(pk=self.student.pk).exists())
        self.assertEqual(codes(user), ["student"])

    def test_unused_user_type_can_still_be_deleted(self):
        UserType.objects.create(code="visitor", name="زائر").delete()
        self.assertFalse(UserType.objects.filter(code="visitor").exists())


class UserTypeDesignTests(TestCase):
    def test_user_types_is_a_relation_through_assignments(self):
        field = User._meta.get_field("user_types")

        self.assertIsInstance(field, models.ManyToManyField)
        self.assertIs(field.related_model, UserType)
        self.assertIs(field.remote_field.through, UserTypeAssignment)

    def test_single_user_type_field_is_gone(self):
        self.assertNotIn("user_type", [field.name for field in User._meta.get_fields()])

    def test_assignment_protects_user_type(self):
        on_delete = UserTypeAssignment._meta.get_field("user_type").remote_field.on_delete
        self.assertIs(on_delete, models.PROTECT)

    def test_user_has_no_hard_coded_choices(self):
        for field in User._meta.concrete_fields:
            with self.subTest(field=field.name):
                self.assertFalse(field.choices)


class UserTypesMigrationTests(TransactionTestCase):
    serialized_rollback = True
    before = [("accounts", "0008_user_email_verified")]
    after = [("accounts", "0009_user_types")]

    def migrate(self, target):
        executor = MigrationExecutor(connection)
        executor.loader.build_graph()
        executor.migrate(target)
        return executor.loader.project_state(target).apps

    def tearDown(self):
        self.migrate(MigrationExecutor(connection).loader.graph.leaf_nodes())
        super().tearDown()

    def test_forward_copies_single_type_and_backward_restores_it(self):
        old_apps = self.migrate(self.before)
        OldUser = old_apps.get_model("accounts", "User")
        OldUserType = old_apps.get_model("accounts", "UserType")
        student = OldUserType.objects.get(code="student")
        employee = OldUserType.objects.get(code="employee")
        OldUser.objects.create(username="m.student", password="!", user_type=student)
        OldUser.objects.create(username="m.employee", password="!", user_type=employee)
        OldUser.objects.create(username="m.none", password="!")

        new_apps = self.migrate(self.after)
        Assignment = new_apps.get_model("accounts", "UserTypeAssignment")
        moved = dict(Assignment.objects.values_list("user__username", "user_type__code"))
        self.assertEqual(moved, {"m.student": "student", "m.employee": "employee"})

        NewUser = new_apps.get_model("accounts", "User")
        NewUserType = new_apps.get_model("accounts", "UserType")
        Assignment.objects.create(
            user=NewUser.objects.get(username="m.student"), user_type=NewUserType.objects.get(code="employee")
        )

        old_apps = self.migrate(self.before)
        restored = dict(old_apps.get_model("accounts", "User").objects.values_list("username", "user_type__code"))
        self.assertEqual(restored, {"m.student": "student", "m.employee": "employee", "m.none": None})
