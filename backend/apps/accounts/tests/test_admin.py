from django.test import TestCase
from django.urls import reverse

from apps.accounts.models import (
    Extension,
    PhoneCountry,
    PhoneNumber,
    PhoneOperator,
    PhonePrefix,
    Policy,
    PolicyAcceptance,
    User,
    UserType,
)
from apps.profile.models import Profile
from apps.accounts.services.account import create_account
from apps.accounts.services.phone import add_phone_number
from apps.accounts.services.policy import accept_policy

MODELS = [User, UserType, Profile, Policy, PolicyAcceptance, PhoneCountry, PhoneOperator, PhonePrefix, PhoneNumber, Extension]


class AdminPagesTests(TestCase):
    def setUp(self):
        self.admin = User.objects.create_superuser(username="admin", email="admin@asbat.edu", password="Asbat-Admin-2026")
        self.client.force_login(self.admin)

        member = create_account(username="member", first_name="سارة")
        iraq = PhoneCountry.objects.get(code="IQ")
        PhonePrefix.objects.create(country=iraq, operator=iraq.operators.first(), prefix="78")
        add_phone_number(member, "07801234567")
        accept_policy(member, Policy.objects.get(code="privacy"))
        Extension.objects.create(extension_number="2105")

    def admin_url(self, model, view, *args):
        return reverse(f"admin:{model._meta.app_label}_{model._meta.model_name}_{view}", args=args)

    def test_changelist_and_change_pages_render(self):
        for model in MODELS:
            with self.subTest(model=model.__name__):
                self.assertEqual(self.client.get(self.admin_url(model, "changelist")).status_code, 200)
                obj = model.objects.first()
                self.assertEqual(self.client.get(self.admin_url(model, "change", obj.pk)).status_code, 200)

    def test_add_pages_render_except_acceptances(self):
        for model in MODELS:
            expected = 403 if model is PolicyAcceptance else 200
            with self.subTest(model=model.__name__):
                self.assertEqual(self.client.get(self.admin_url(model, "add")).status_code, expected)

    def test_add_account_through_admin_creates_profile(self):
        response = self.client.post(
            self.admin_url(User, "add"),
            {
                "username": "from.admin",
                "email": "from.admin@asbat.edu",
                "types": [UserType.objects.get(code="employee").pk, UserType.objects.get(code="student").pk],
                "usable_password": "true",
                "password1": "Asbat-Admin-Created-2026",
                "password2": "Asbat-Admin-Created-2026",
            },
        )
        self.assertEqual(response.status_code, 302)
        user = User.objects.get(username="from.admin")
        self.assertEqual(sorted(user.user_types.values_list("code", flat=True)), ["employee", "student"])
        self.assertTrue(Profile.objects.filter(user=user).exists())

    def test_admin_add_form_offers_active_user_types_only(self):
        UserType.objects.filter(code="other").update(is_active=False)
        response = self.client.get(self.admin_url(User, "add"))
        choices = list(response.context["adminform"].form.fields["types"].queryset.values_list("code", flat=True))
        self.assertNotIn("other", choices)
        self.assertIn("student", choices)

    def change_account(self, user, **data):
        form = self.client.get(self.admin_url(User, "change", user.pk)).context["adminform"].form
        payload = {name: value for name, value in form.initial.items() if value is not None and name not in ("password", "types")}
        payload.update(
            {
                "groups": [],
                "user_permissions": [],
                "profile-TOTAL_FORMS": "1",
                "profile-INITIAL_FORMS": "1",
                "profile-MIN_NUM_FORMS": "0",
                "profile-MAX_NUM_FORMS": "1",
                "profile-0-id": user.profile.pk,
                "profile-0-user": user.pk,
                **data,
            }
        )
        return self.client.post(self.admin_url(User, "change", user.pk), payload)

    def test_change_account_user_types(self):
        user = create_account(username="changing", user_types=[UserType.objects.get(code="student")])
        employee = UserType.objects.get(code="employee")

        response = self.change_account(user, types=[employee.pk])
        self.assertEqual(response.status_code, 302)
        self.assertEqual(list(user.user_types.values_list("code", flat=True)), ["employee"])

    def test_change_form_keeps_deactivated_type_of_account(self):
        student = UserType.objects.get(code="student")
        user = create_account(username="kept.type", user_types=[student])
        UserType.objects.filter(pk=student.pk).update(is_active=False)

        form = self.client.get(self.admin_url(User, "change", user.pk)).context["adminform"].form
        self.assertIn(student, form.fields["types"].queryset)
        self.assertEqual(list(form.fields["types"].initial), [student])

        self.assertEqual(self.change_account(user, types=[student.pk]).status_code, 302)
        self.assertEqual(list(user.user_types.all()), [student])

    def test_changelist_shows_account_types(self):
        create_account(username="listed", user_types=[UserType.objects.get(code="employee"), UserType.objects.get(code="student")])
        response = self.client.get(self.admin_url(User, "changelist"), {"user_types__id__exact": UserType.objects.get(code="student").pk})
        self.assertContains(response, "طالب، موظف")
        self.assertContains(response, "listed")
        self.assertNotContains(response, ">member<")

    def test_user_type_in_use_cannot_be_deleted_through_admin(self):
        student = UserType.objects.get(code="student")
        create_account(username="holder", user_types=[student])

        response = self.client.post(self.admin_url(UserType, "delete", student.pk), {"post": "yes"})
        self.assertEqual(response.status_code, 200)
        self.assertTrue(UserType.objects.filter(pk=student.pk).exists())

    def test_add_phone_number_through_admin_normalizes(self):
        other = create_account(username="other")
        response = self.client.post(self.admin_url(PhoneNumber, "add"), {"user": other.pk, "number": "0780 765 4321"})

        self.assertEqual(response.status_code, 302)
        phone = PhoneNumber.objects.get(user=other)
        self.assertEqual(phone.normalized_number, "+9647807654321")
        self.assertTrue(phone.is_primary)
        self.assertFalse(phone.is_verified)

    def test_add_invalid_phone_number_through_admin_shows_error(self):
        response = self.client.post(self.admin_url(PhoneNumber, "add"), {"user": self.admin.pk, "number": "12"})
        self.assertEqual(response.status_code, 200)
        self.assertFalse(PhoneNumber.objects.filter(user=self.admin).exists())

    def test_accepted_policy_text_is_read_only(self):
        policy = Policy.objects.get(code="privacy")
        response = self.client.get(self.admin_url(Policy, "change", policy.pk))
        self.assertNotIn('name="content"', response.content.decode())
