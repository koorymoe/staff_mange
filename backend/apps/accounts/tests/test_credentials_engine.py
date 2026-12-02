from django.db import transaction
from django.core.cache import cache
from django.test import TestCase
from django.urls import reverse

from apps.accounts.admin import AccountChangeForm
from apps.accounts.models import User, UserType
from apps.accounts.services import privileges
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services

from .test_privileges import CLERK_PERMISSIONS, PASSWORD, SETUP, administrator, engine_grant, refusals, set_password, staff

SET_PASSWORD = "accounts.set_user_password"
CHANGE_TYPES = "accounts.change_user_types"
CHANGE_IDENTITY = "accounts.change_user_identity"


def types_of(user):
    return sorted(User.objects.get(pk=user.pk).user_types.values_list("code", flat=True))


def changed_password_events(user):
    return AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=user.pk, changes__event="password_set")


class CredentialsEngineTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.root = administrator("root")
        self.clerk_user = staff("clerk", *CLERK_PERMISSIONS)
        self.member = create_account(username="member", password=PASSWORD, email="member@asbat.edu", student_number="S-100",
                                     user_types=[UserType.objects.get(code="student")])
        self.colleague = create_account(username="colleague", password=PASSWORD, is_staff=True, actor=SETUP)
        self.clerk = self.client_class()
        self.clerk.force_login(self.clerk_user)
        for code in (SET_PASSWORD, CHANGE_TYPES, CHANGE_IDENTITY):
            authorization_services.create_permission(actor=SETUP, code=code, name_en=code)

    def change_form(self, actor, target, **data):
        target = User.objects.get(pk=target.pk)
        meta = type("Meta", (AccountChangeForm.Meta,), {"fields": ("username", "email", "student_number", "employee_number")})
        form_class = type("Form", (AccountChangeForm,), {"privilege_actor": actor, "privilege_request": None, "Meta": meta})
        initial = form_class(instance=target).initial
        payload = {name: value for name, value in initial.items() if value is not None and name not in ("password", "types")}
        payload["types"] = list(target.user_types.values_list("pk", flat=True))
        payload.update(data)
        return form_class(data=payload, instance=target)


class PasswordTests(CredentialsEngineTestCase):
    def test_change_user_alone_is_refused_recorded_and_changes_nothing(self):
        self.assertEqual(self.clerk.get(reverse("admin:auth_user_password_change", args=[self.member.pk])).status_code, 403)
        self.assertEqual(set_password(self.clerk, self.member, "New-Pass-4417").status_code, 403)
        self.assertTrue(User.objects.get(pk=self.member.pk).check_password(PASSWORD))
        self.assertFalse(changed_password_events(self.member).exists())
        entries = refusals(SET_PASSWORD)
        self.assertEqual(entries.count(), 2)
        self.assertEqual((entries.last().actor, entries.last().target_object_id, entries.last().changes["reason"]),
                         (self.clerk_user, self.member.pk, "NO_GRANT"))

    def test_with_the_engines_code_it_is_set_and_audited(self):
        engine_grant(self.clerk_user, SET_PASSWORD)
        self.assertEqual(set_password(self.clerk, self.member, "New-Pass-4417").status_code, 302)
        self.assertTrue(User.objects.get(pk=self.member.pk).check_password("New-Pass-4417"))
        self.assertEqual(changed_password_events(self.member).get().actor, self.clerk_user)
        self.assertFalse(refusals().exists())

    def test_the_types_code_does_not_set_a_password(self):
        engine_grant(self.clerk_user, CHANGE_TYPES)
        self.assertEqual(set_password(self.clerk, self.member, "New-Pass-4417").status_code, 403)

    def test_a_revoked_grant_or_an_inactive_code_sets_nothing(self):
        assignment = engine_grant(self.clerk_user, SET_PASSWORD)
        authorization_services.revoke_role(actor=SETUP, assignment=assignment, reason="Left the office.")
        self.assertEqual(set_password(self.clerk, self.member, "New-Pass-4417").status_code, 403)
        engine_grant(self.clerk_user, SET_PASSWORD)
        from apps.authorization.models import Permission

        authorization_services.set_permission_active(actor=SETUP, permission=Permission.objects.get(code=SET_PASSWORD), is_active=False)
        self.assertEqual(set_password(self.clerk, self.member, "New-Pass-4417").status_code, 403)
        self.assertTrue(User.objects.get(pk=self.member.pk).check_password(PASSWORD))

    def test_a_staff_or_superuser_account_stays_protected_whatever_the_grant(self):
        engine_grant(self.clerk_user, SET_PASSWORD, CHANGE_TYPES)
        for target in (self.colleague, self.root):
            with self.subTest(target=target.username):
                self.assertEqual(set_password(self.clerk, target, "New-Pass-4417").status_code, 403)
                self.assertFalse(User.objects.get(pk=target.pk).check_password("New-Pass-4417"))
        self.assertEqual(refusals(SET_PASSWORD).filter(changes__reason=privileges.PROTECTED_ACCOUNT).count(), 2)

    def test_the_owner_and_a_superuser_keep_their_paths(self):
        self.assertEqual(set_password(self.clerk, self.clerk_user, "Own-Pass-5521").status_code, 302)
        own = self.clerk.post(reverse("admin:password_change"), {
            "old_password": "Own-Pass-5521", "new_password1": "Own-Pass-6632", "new_password2": "Own-Pass-6632"})
        self.assertEqual(own.status_code, 302)
        self.assertTrue(User.objects.get(pk=self.clerk_user.pk).check_password("Own-Pass-6632"))
        root = self.client_class()
        root.force_login(self.root)
        self.assertEqual(set_password(root, self.member, "Root-Pass-7743").status_code, 302)
        self.assertFalse(refusals().exists())

    def test_signing_in_is_unaffected(self):
        response = self.client_class().post("/api/auth/token/", {
            "login_method": "identifier", "user_type": "student", "identifier": "S-100", "password": PASSWORD},
            content_type="application/json")
        self.assertEqual(response.status_code, 200, response.content)
        self.assertIn("access", response.json())


class UserTypesTests(CredentialsEngineTestCase):
    def test_without_the_code_the_types_are_read_only_and_a_forged_post_changes_nothing(self):
        url = reverse("admin:accounts_user_change", args=[self.member.pk])
        self.assertNotIn("types", self.clerk.get(url).context["adminform"].form.fields)
        employee = UserType.objects.get(code="employee").pk
        form = self.clerk.get(url).context["adminform"].form
        payload = {name: value for name, value in form.initial.items() if value is not None and name not in ("password", "types")}
        payload.update({"profile-TOTAL_FORMS": "1", "profile-INITIAL_FORMS": "1", "profile-MIN_NUM_FORMS": "0",
                        "profile-MAX_NUM_FORMS": "1", "profile-0-id": self.member.profile.pk, "profile-0-user": self.member.pk,
                        "types": [employee]})
        self.clerk.post(url, payload)
        self.assertEqual(types_of(self.member), ["student"])

    def test_a_form_that_offered_the_types_refuses_and_records_once_the_grant_is_gone(self):
        employee = UserType.objects.get(code="employee").pk
        form = self.change_form(self.clerk_user, self.member, types=[employee])
        self.assertFalse(form.is_valid())
        self.assertEqual(types_of(self.member), ["student"])
        self.assertEqual(refusals(CHANGE_TYPES).get().target_object_id, self.member.pk)

    def test_with_the_engines_code_the_types_change(self):
        engine_grant(self.clerk_user, CHANGE_TYPES)
        employee = UserType.objects.get(code="employee").pk
        form = self.change_form(self.clerk_user, self.member, types=[employee])
        self.assertTrue(form.is_valid(), form.errors)
        self.assertFalse(refusals().exists())

    def test_the_password_code_does_not_change_types(self):
        engine_grant(self.clerk_user, SET_PASSWORD)
        self.assertFalse(privileges.may_manage_credentials(self.clerk_user, self.member, ["types"]))

    def test_a_staff_accounts_types_and_identity_stay_protected(self):
        engine_grant(self.clerk_user, CHANGE_TYPES)
        for fields in (["types"], ["username"], ["email"], None):
            with self.subTest(fields=fields):
                self.assertFalse(privileges.may_manage_credentials(self.clerk_user, self.colleague, fields))
        self.assertFalse(privileges.may_manage_credentials(self.clerk_user, self.member, ["email"]))


class LockTimeTests(CredentialsEngineTestCase):
    def test_the_lock_time_refusal_is_raised_with_its_decision_and_recorded_after_the_rollback(self):
        with self.assertRaises(privileges.CredentialsRefused) as caught, transaction.atomic():
            privileges.lock_credentials(self.clerk_user, self.member, (privileges.PASSWORD,))
            User.objects.filter(pk=self.member.pk).update(first_name="changed")
        self.assertEqual(caught.exception.decision.code, SET_PASSWORD)
        self.assertFalse(refusals().exists())
        caught.exception.record(self.clerk_user)
        self.assertEqual(refusals(SET_PASSWORD).count(), 1)


IDENTIFIERS = ("username", "student_number", "employee_number")


def identity_of(user):
    stored = User.objects.get(pk=user.pk)
    return stored.username, stored.email, stored.student_number, stored.employee_number


class IdentityTests(CredentialsEngineTestCase):
    def post(self, client, target, **data):
        url = reverse("admin:accounts_user_change", args=[target.pk])
        form = client.get(url).context["adminform"].form
        payload = {name: value for name, value in form.initial.items() if value is not None and name not in ("password", "types")}
        payload.update({"profile-TOTAL_FORMS": "1", "profile-INITIAL_FORMS": "1", "profile-MIN_NUM_FORMS": "0",
                        "profile-MAX_NUM_FORMS": "1", "profile-0-id": target.profile.pk, "profile-0-user": target.pk, **data})
        return form, client.post(url, payload)

    FORGED = {"username": "taken", "student_number": "S-999", "employee_number": "E-999"}

    def test_change_user_alone_offers_no_identifier_and_a_forged_post_changes_nothing(self):
        before = identity_of(self.member)
        form, response = self.post(self.clerk, self.member, **self.FORGED)
        for name in (*IDENTIFIERS, "types", "email"):
            self.assertNotIn(name, form.fields)
        self.assertEqual(response.status_code, 302)
        self.assertEqual(identity_of(self.member), before)

    def test_the_identity_code_changes_the_identifiers_only(self):
        engine_grant(self.clerk_user, CHANGE_IDENTITY)
        form, response = self.post(self.clerk, self.member, **self.FORGED, email="attacker@example.com")
        for name in IDENTIFIERS:
            self.assertIn(name, form.fields)
        self.assertNotIn("types", form.fields)
        self.assertNotIn("email", form.fields)
        self.assertEqual(response.status_code, 302)
        self.assertEqual(identity_of(self.member), ("taken", "member@asbat.edu", "S-999", "E-999"))
        self.assertEqual(types_of(self.member), ["student"])
        self.assertEqual(set_password(self.clerk, self.member, "New-Pass-4417").status_code, 403)

    def test_the_other_codes_change_no_identifier(self):
        engine_grant(self.clerk_user, SET_PASSWORD, CHANGE_TYPES)
        for name in IDENTIFIERS:
            self.assertFalse(privileges.may_manage_credentials(self.clerk_user, self.member, [name]))
        before = identity_of(self.member)
        self.post(self.clerk, self.member, **self.FORGED)
        self.assertEqual(identity_of(self.member), before)

    def test_a_form_that_offered_the_identifiers_refuses_and_records_once_the_grant_is_gone(self):
        form = self.change_form(self.clerk_user, self.member, username="taken")
        self.assertFalse(form.is_valid())
        self.assertEqual(identity_of(self.member)[0], "member")
        self.assertEqual(refusals(CHANGE_IDENTITY).get().target_object_id, self.member.pk)

    def test_a_staff_accounts_identifiers_stay_protected_whatever_the_grant(self):
        engine_grant(self.clerk_user, CHANGE_IDENTITY)
        before = identity_of(self.colleague)
        form = self.change_form(self.clerk_user, self.colleague, username="taken")
        self.assertFalse(form.is_valid())
        self.assertEqual(identity_of(self.colleague), before)
        self.assertEqual(refusals(CHANGE_IDENTITY).get().changes["reason"], privileges.PROTECTED_ACCOUNT)

    def test_the_identity_is_decided_again_under_the_lock(self):
        with self.assertRaises(privileges.CredentialsRefused) as caught, transaction.atomic():
            privileges.lock_credentials(self.clerk_user, self.member, ("username",))
        self.assertEqual(caught.exception.decision.code, CHANGE_IDENTITY)


class OwnTypesTests(CredentialsEngineTestCase):
    def setUp(self):
        super().setUp()
        self.clerk_user.user_types.set([UserType.objects.get(code="employee")])

    def test_holding_change_user_one_does_not_change_ones_own_types(self):
        url = reverse("admin:accounts_user_change", args=[self.clerk_user.pk])
        self.assertNotIn("types", self.clerk.get(url).context["adminform"].form.fields)
        form = self.change_form(self.clerk_user, self.clerk_user, types=[UserType.objects.get(code="student").pk])
        self.assertFalse(form.is_valid())
        self.assertEqual(types_of(self.clerk_user), ["employee"])
        self.assertEqual(refusals(CHANGE_TYPES).get().target_object_id, self.clerk_user.pk)

    def test_ones_own_email_password_and_phones_stay_ones_own(self):
        for fields in (["email"], [privileges.PASSWORD], None):
            with self.subTest(fields=fields):
                self.assertTrue(privileges.may_manage_credentials(self.clerk_user, self.clerk_user, fields))
        member = self.client_class()
        self.assertTrue(member.login(username="member", password=PASSWORD))

    def test_a_grant_or_a_superuser_decides_ones_own_types(self):
        engine_grant(self.clerk_user, CHANGE_TYPES)
        self.assertFalse(privileges.may_manage_credentials(self.clerk_user, self.clerk_user, ["types"]))
        engine_grant(self.member, CHANGE_TYPES)
        self.assertTrue(privileges.may_manage_credentials(self.member, self.member, ["types"]))
        self.assertTrue(privileges.may_manage_credentials(self.root, self.root, ["types"]))


def revoke_or_disable(test, assignment, code):
    from apps.authorization.models import Permission

    authorization_services.revoke_role(actor=SETUP, assignment=assignment, reason="Left the office.")
    yield "revoked"
    engine_grant(test.clerk_user, code)
    authorization_services.set_permission_active(actor=SETUP, permission=Permission.objects.get(code=code), is_active=False)
    yield "inactive code"


class ClosingTests(CredentialsEngineTestCase):

    def test_identity_and_types_are_refused_once_the_grant_is_revoked_or_its_code_disabled(self):
        from apps.authorization.models import Permission

        for code, fields, data in ((CHANGE_IDENTITY, ["username"], {"username": "taken"}),
                                   (CHANGE_TYPES, ["types"], {"types": [UserType.objects.get(code="employee").pk]})):
            assignment = engine_grant(self.clerk_user, code)
            self.assertTrue(privileges.may_manage_credentials(self.clerk_user, self.member, fields))
            for state in revoke_or_disable(self, assignment, code):
                with self.subTest(code=code, state=state):
                    self.assertFalse(privileges.may_manage_credentials(self.clerk_user, self.member, fields))
                    self.assertFalse(self.change_form(self.clerk_user, self.member, **data).is_valid())
                    self.assertEqual((identity_of(self.member)[0], types_of(self.member)), ("member", ["student"]))
            authorization_services.set_permission_active(actor=SETUP, permission=Permission.objects.get(code=code), is_active=True)

    def test_types_are_decided_again_under_the_lock_and_the_refusal_recorded_after_the_rollback(self):
        with self.assertRaises(privileges.CredentialsRefused) as caught, transaction.atomic():
            privileges.lock_credentials(self.clerk_user, self.member, ("types",))
            self.member.user_types.set([UserType.objects.get(code="employee")])
        self.assertEqual(caught.exception.decision.code, CHANGE_TYPES)
        self.assertFalse(refusals().exists())
        caught.exception.record(self.clerk_user)
        self.assertEqual(refusals(CHANGE_TYPES).get().target_object_id, self.member.pk)
        self.assertEqual(types_of(self.member), ["student"])

    def test_a_save_refused_under_the_lock_is_recorded_after_the_admins_rollback_and_saves_nothing(self):
        from unittest import mock

        assignment = engine_grant(self.clerk_user, CHANGE_IDENTITY)
        url = reverse("admin:accounts_user_change", args=[self.member.pk])
        form = self.clerk.get(url).context["adminform"].form
        self.assertIn("username", form.fields)
        payload = {name: value for name, value in form.initial.items() if value is not None and name not in ("password", "types")}
        payload.update({"profile-TOTAL_FORMS": "1", "profile-INITIAL_FORMS": "1", "profile-MIN_NUM_FORMS": "0",
                        "profile-MAX_NUM_FORMS": "1", "profile-0-id": self.member.profile.pk, "profile-0-user": self.member.pk,
                        "profile-0-first_name": "Changed", "username": "taken",
                        "email": self.member.email, "types": list(self.member.user_types.values_list("pk", flat=True))})
        authorization_services.revoke_role(actor=SETUP, assignment=assignment, reason="Left the office.")
        with mock.patch("apps.accounts.admin.may_manage_credentials", return_value=True), \
                mock.patch("apps.accounts.admin.credentials_refused", return_value=None):
            response = self.clerk.post(url, payload)
        self.assertEqual(response.status_code, 403)
        stored = User.objects.get(pk=self.member.pk)
        self.assertEqual((stored.username, stored.profile.first_name), ("member", ""))
        refusal = refusals(CHANGE_IDENTITY).get()
        self.assertEqual((refusal.actor, refusal.target_object_id, refusal.changes["reason"]),
                         (self.clerk_user, self.member.pk, "NO_GRANT"))

    def test_an_ordinary_owner_never_changes_their_own_identifiers_even_with_a_global_grant(self):
        engine_grant(self.member, CHANGE_IDENTITY)
        for name in IDENTIFIERS:
            self.assertFalse(privileges.may_manage_credentials(self.member, self.member, [name]))
        form = self.change_form(self.member, self.member, username="renamed")
        self.assertFalse(form.is_valid())
        self.assertEqual(identity_of(self.member)[0], "member")
        refusal = refusals(CHANGE_IDENTITY).get()
        self.assertEqual((refusal.changes["reason"], refusal.target_object_id), (privileges.OWN_IDENTITY, self.member.pk))
        other = create_account(username="other.member")
        self.assertTrue(privileges.may_manage_credentials(self.member, other, ["username"]))
        self.assertTrue(privileges.may_manage_credentials(self.root, self.root, ["username"]))

    def test_one_change_decides_only_the_fields_it_changes(self):
        self.assertTrue(privileges.may_manage_credentials(self.member, self.member, ["email"]))
        self.assertTrue(self.change_form(self.member, self.member, email="new@asbat.edu").is_valid())
        self.assertFalse(refusals().exists())


class ProfileAdminTests(CredentialsEngineTestCase):
    def grant_django(self, *codenames):
        from django.contrib.auth.models import Permission as DjangoPermission

        self.clerk_user.user_permissions.add(*DjangoPermission.objects.filter(content_type__app_label="profile", content_type__model="profile", codename__in=codenames))

    def test_a_profile_stays_with_its_account(self):
        self.grant_django("view_profile", "change_profile")
        url = reverse("admin:profile_profile_change", args=[self.member.profile.pk])
        form = self.clerk.get(url).context["adminform"].form
        self.assertNotIn("user", form.fields)
        self.assertIn("display_name", form.fields)
        other = create_account(username="other.member")
        response = self.clerk.post(url, {"user": other.pk, "first_name": "Renamed", "middle_name": "", "last_name": "", "display_name": ""})
        self.assertEqual(response.status_code, 302)
        profile = User.objects.get(pk=self.member.pk).profile
        self.assertEqual((profile.user_id, profile.first_name), (self.member.pk, "Renamed"))
        self.assertEqual(User.objects.get(pk=other.pk).profile.first_name, "")

    def test_adding_a_profile_still_chooses_its_account(self):
        self.grant_django("view_profile", "add_profile")
        self.assertIn("user", self.clerk.get(reverse("admin:profile_profile_add")).context["adminform"].form.fields)


class EmailRefusalTests(CredentialsEngineTestCase):

    ATTACKER = "attacker@example.com"

    def email_refusals(self):
        return refusals().filter(changes__reason__in=[privileges.EMAIL_OWNER_OR_SUPERUSER, privileges.PROTECTED_ACCOUNT],
                                 changes__code=None)

    def assert_recorded(self, target, reason):
        entry = self.email_refusals().get()
        self.assertEqual((entry.actor, entry.target_object_id, entry.changes["code"], entry.changes["outcome"], entry.changes["reason"]),
                         (self.clerk_user, target.pk, None, "DENY", reason))
        self.assertNotIn(self.ATTACKER, str(entry.changes))
        self.assertNotIn(target.email or "@", str(entry.changes))

    def test_a_form_change_to_someone_elses_email_is_refused_recorded_and_not_saved(self):
        form = self.change_form(self.clerk_user, self.member, email=self.ATTACKER)
        self.assertFalse(form.is_valid())
        self.assertEqual(User.objects.get(pk=self.member.pk).email, "member@asbat.edu")
        self.assert_recorded(self.member, privileges.EMAIL_OWNER_OR_SUPERUSER)

    def test_no_code_reaches_the_email(self):
        engine_grant(self.clerk_user, SET_PASSWORD, CHANGE_TYPES, CHANGE_IDENTITY)
        self.assertFalse(privileges.may_manage_credentials(self.clerk_user, self.member, ["email"]))
        self.assertFalse(self.change_form(self.clerk_user, self.member, email=self.ATTACKER).is_valid())
        self.assertEqual(User.objects.get(pk=self.member.pk).email, "member@asbat.edu")
        self.assert_recorded(self.member, privileges.EMAIL_OWNER_OR_SUPERUSER)

    def test_a_staff_accounts_email_refusal_is_recorded_as_its_protection(self):
        self.assertFalse(self.change_form(self.clerk_user, self.colleague, email=self.ATTACKER).is_valid())
        self.assertNotEqual(User.objects.get(pk=self.colleague.pk).email, self.ATTACKER)
        self.assert_recorded(self.colleague, privileges.PROTECTED_ACCOUNT)

    def test_the_admins_save_refused_under_the_lock_is_recorded_after_its_rollback(self):
        from unittest import mock

        url = reverse("admin:accounts_user_change", args=[self.member.pk])
        with mock.patch("apps.accounts.admin.may_manage_credentials", return_value=True):
            form = self.clerk.get(url).context["adminform"].form
        self.assertIn("email", form.fields)
        payload = {name: value for name, value in form.initial.items() if value is not None and name not in ("password", "types")}
        payload.update({"profile-TOTAL_FORMS": "1", "profile-INITIAL_FORMS": "1", "profile-MIN_NUM_FORMS": "0",
                        "profile-MAX_NUM_FORMS": "1", "profile-0-id": self.member.profile.pk, "profile-0-user": self.member.pk,
                        "profile-0-first_name": "Changed", "email": self.ATTACKER,
                        "types": list(self.member.user_types.values_list("pk", flat=True))})
        with mock.patch("apps.accounts.admin.may_manage_credentials", return_value=True), \
                mock.patch("apps.accounts.admin.credentials_refused", return_value=None):
            response = self.clerk.post(url, payload)
        self.assertEqual(response.status_code, 403)
        stored = User.objects.get(pk=self.member.pk)
        self.assertEqual((stored.email, stored.profile.first_name), ("member@asbat.edu", ""))
        self.assert_recorded(self.member, privileges.EMAIL_OWNER_OR_SUPERUSER)

    def test_the_real_admin_page_never_offers_it_and_ignores_a_forged_value(self):
        url = reverse("admin:accounts_user_change", args=[self.member.pk])
        form = self.clerk.get(url).context["adminform"].form
        self.assertNotIn("email", form.fields)
        payload = {name: value for name, value in form.initial.items() if value is not None and name not in ("password", "types")}
        payload.update({"profile-TOTAL_FORMS": "1", "profile-INITIAL_FORMS": "1", "profile-MIN_NUM_FORMS": "0",
                        "profile-MAX_NUM_FORMS": "1", "profile-0-id": self.member.profile.pk, "profile-0-user": self.member.pk,
                        "email": self.ATTACKER})
        self.assertEqual(self.clerk.post(url, payload).status_code, 302)
        self.assertEqual(User.objects.get(pk=self.member.pk).email, "member@asbat.edu")

    def test_under_the_lock_the_refusal_waits_for_the_rollback(self):
        with self.assertRaises(privileges.CredentialsRefused) as caught, transaction.atomic():
            privileges.lock_credentials(self.clerk_user, self.member, ("email",))
        self.assertEqual(caught.exception.decision.reason, privileges.EMAIL_OWNER_OR_SUPERUSER)
        self.assertFalse(self.email_refusals().exists())
        caught.exception.record(self.clerk_user)
        self.assert_recorded(self.member, privileges.EMAIL_OWNER_OR_SUPERUSER)

    def test_the_owner_and_a_superuser_still_change_it_with_nothing_refused(self):
        self.assertTrue(self.change_form(self.member, self.member, email="mine@asbat.edu").is_valid())
        self.assertTrue(self.change_form(self.root, self.member, email="set@asbat.edu").is_valid())
        root = self.client_class()
        root.force_login(self.root)
        url = reverse("admin:accounts_user_change", args=[self.member.pk])
        form = root.get(url).context["adminform"].form
        payload = {name: value for name, value in form.initial.items()
                   if value is not None and name not in ("password", "types", "groups", "user_permissions", "last_login", "date_joined")}
        payload.update({"profile-TOTAL_FORMS": "1", "profile-INITIAL_FORMS": "1", "profile-MIN_NUM_FORMS": "0",
                        "profile-MAX_NUM_FORMS": "1", "profile-0-id": self.member.profile.pk, "profile-0-user": self.member.pk,
                        "email": "set@asbat.edu", "types": list(self.member.user_types.values_list("pk", flat=True))})
        self.assertEqual(root.post(url, payload).status_code, 302)
        self.assertEqual(User.objects.get(pk=self.member.pk).email, "set@asbat.edu")
        self.assertFalse(refusals().exists())
