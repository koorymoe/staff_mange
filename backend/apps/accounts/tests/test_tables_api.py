from rest_framework.test import APIClient

from apps.accounts.models import Extension, PhoneCountry, PhoneNumber, PhoneOperator, PhonePrefix, UserType
from apps.accounts.services.account import create_account

from .test_management_api import STRONG, USERS, ManagementTestCase


def client_for(user):
    client = APIClient()
    client.force_authenticate(user)
    return client


class TableTests(ManagementTestCase):
    def test_only_superusers_manage_tables(self):
        for url in ("/api/accounts/tables/user-types/", "/api/accounts/tables/extensions/", "/api/accounts/tables/phone-prefixes/"):
            with self.subTest(url=url):
                self.assertEqual(client_for(self.clerk).get(url).status_code, 403)
                self.assertEqual(client_for(self.root).get(url).status_code, 200)

    def test_user_type_crud_and_protected_delete(self):
        client = client_for(self.root)
        created = client.post("/api/accounts/tables/user-types/", {"code": "visitor", "name": "زائر"}, format="json")
        self.assertEqual(created.status_code, 201, created.data)
        renamed = client.patch(f"/api/accounts/tables/user-types/{created.data['id']}/", {"name": "زائر خارجي"}, format="json")
        self.assertEqual(renamed.data["name"], "زائر خارجي")
        self.assertEqual(client.delete(f"/api/accounts/tables/user-types/{created.data['id']}/").status_code, 204)
        used = UserType.objects.get(code="student")
        self.assertEqual(client.delete(f"/api/accounts/tables/user-types/{used.pk}/").status_code, 400)
        self.assertTrue(UserType.objects.filter(pk=used.pk).exists())

    def test_prefix_must_follow_country_and_extension_unique(self):
        client = client_for(self.root)
        iraq = PhoneCountry.objects.get(code="IQ")
        other = client.post("/api/accounts/tables/phone-countries/",
                            {"code": "JO", "name": "الأردن", "calling_code": "962", "min_length": 9, "max_length": 9}, format="json")
        self.assertEqual(other.status_code, 201, other.data)
        operator = PhoneOperator.objects.filter(country=iraq).first()
        bad = client.post("/api/accounts/tables/phone-prefixes/", {"country": other.data["id"], "operator": operator.pk, "prefix": "77"},
                          format="json")
        self.assertEqual(bad.status_code, 400)
        ok = client.post("/api/accounts/tables/phone-prefixes/", {"country": iraq.pk, "operator": operator.pk, "prefix": "77"}, format="json")
        self.assertEqual(ok.status_code, 201, ok.data)
        self.assertEqual(client.post("/api/accounts/tables/extensions/", {"extension_number": "101"}, format="json").status_code, 201)
        self.assertEqual(client.post("/api/accounts/tables/extensions/", {"extension_number": "101"}, format="json").status_code, 400)
        self.assertEqual(Extension.objects.count(), 1)

    def test_create_user_requires_type_and_phone_and_detects_operator(self):
        iraq = PhoneCountry.objects.get(code="IQ")
        operator = PhoneOperator.objects.filter(country=iraq).first()
        PhonePrefix.objects.create(country=iraq, operator=operator, prefix="77")
        client = client_for(self.root)
        base = {"username": "with.phone", "password": STRONG, "user_types": ["employee"], "employee_number": "E-9"}
        self.assertEqual(client.post(USERS, base, format="json").status_code, 400)
        self.assertEqual(client.post(USERS, {**base, "phone": "07701112233", "user_types": []}, format="json").status_code, 400)
        self.assertEqual(client.post(USERS, {**base, "phone": "123"}, format="json").status_code, 400)
        created = client.post(USERS, {**base, "phone": "07701112233", "phone_country": iraq.pk}, format="json")
        self.assertEqual(created.status_code, 201, created.data)
        phone = PhoneNumber.objects.get(user_id=created.data["id"])
        self.assertEqual((phone.normalized_number, phone.is_primary, phone.operator_id), ("+9647701112233", True, operator.pk))
        again = client.post(USERS, {**base, "username": "other", "employee_number": "E-10", "phone": "07701112233"}, format="json")
        self.assertEqual(again.status_code, 400)

    def test_user_phones_add_primary_deactivate(self):
        account = create_account(username="phones.owner")
        client = client_for(self.root)
        url = f"/api/accounts/users/{account.pk}/phones/"
        first = client.post(url, {"number": "07801234567"}, format="json")
        second = client.post(url, {"number": "07501234567"}, format="json")
        self.assertEqual((first.status_code, second.status_code), (201, 201))
        self.assertTrue(first.data["is_primary"])
        client.post(f"{url}{second.data['id']}/primary/")
        self.assertEqual(PhoneNumber.objects.get(is_primary=True, user=account).pk, second.data["id"])
        off = client.post(f"{url}{second.data['id']}/deactivate/")
        self.assertFalse(off.data["is_active"])
        self.assertEqual(PhoneNumber.objects.get(is_primary=True, user=account).pk, first.data["id"])
        self.assertEqual(client_for(self.clerk).get(url).status_code, 403)

    def test_phone_edit_has_its_own_standalone_permission(self):
        from apps.authorization import services as authz
        from core.system_actor import system_actor

        setup = system_actor("phone edit test")
        scope = authz.get_or_create_scope(actor=setup, scope_type="GLOBAL")[0]

        from apps.authorization.models import Permission

        def grant(user, code):
            permission = Permission.objects.filter(code=code).first() or authz.create_permission(actor=setup, code=code, name_en=code)
            role = authz.create_role(actor=setup, code=f"role-{code.replace('.', '-')}", name_en=code)
            authz.grant_role_permission(actor=setup, role=role, permission=permission)
            authz.assign_role(actor=setup, profile=user.profile, role=role, scope=scope)

        account = create_account(username="phone.target")
        add_url = f"/api/accounts/users/{account.pk}/phones/"
        phone = client_for(self.root).post(add_url, {"number": "07801234567"}, format="json").data
        edit_url = f"{add_url}{phone['id']}/"

        # يملك «تعديل رقم الهاتف» + رؤية الحساب (ليصل إليه)، لا إدارة الحسابات: التعديل ينجح
        editor = create_account(username="phone.editor")
        grant(editor, "accounts.change_phone")
        grant(editor, "accounts.view_user")
        ok = client_for(editor).patch(edit_url, {"number": "07501234567"}, format="json")
        self.assertEqual(ok.status_code, 200, ok.data)
        self.assertEqual(ok.data["normalized_number"], "+9647501234567")
        # لكنه لا يملك الإضافة (إدارة الحسابات العريضة)
        self.assertEqual(client_for(editor).post(add_url, {"number": "07801112233"}, format="json").status_code, 403)
        # من لا يملك أي صلاحية: ممنوع
        nobody = create_account(username="phone.nobody")
        self.assertEqual(client_for(nobody).patch(edit_url, {"number": "07801119999"}, format="json").status_code, 403)
        # المدير العام يعدّل أيضاً (الصلاحية العريضة تشمل التعديل)
        self.assertEqual(client_for(self.root).patch(edit_url, {"number": "07801115566"}, format="json").status_code, 200)

    def test_statistics_and_acceptances_are_manager_only(self):
        self.assertEqual(client_for(self.clerk).get("/api/accounts/tables/statistics/").status_code, 403)
        self.assertEqual(client_for(self.clerk).get("/api/accounts/tables/policy-acceptances/").status_code, 403)
        stats = client_for(self.root).get("/api/accounts/tables/statistics/")
        self.assertEqual(stats.status_code, 200)
        for key in ("user-types", "phone-countries", "phone-operators", "phone-prefixes", "extensions", "user-phones",
                    "login-codes", "policy-acceptances"):
            self.assertIn(key, stats.data)
        self.assertNotIn("code_hash", str(stats.data))
        listing = client_for(self.root).get("/api/accounts/tables/policy-acceptances/")
        self.assertEqual(listing.status_code, 200)
        self.assertIn("results", listing.data)

    def test_granted_codes_open_settings(self):
        from apps.authorization import services as authz
        from core.system_actor import system_actor

        setup = system_actor("tables test")
        scope = authz.get_or_create_scope(actor=setup, scope_type="GLOBAL")[0]

        def grant(user, code, role_code):
            permission = authz.create_permission(actor=setup, code=code, name_en=code)
            role = authz.create_role(actor=setup, code=role_code, name_en=role_code)
            authz.grant_role_permission(actor=setup, role=role, permission=permission)
            authz.assign_role(actor=setup, profile=user.profile, role=role, scope=scope)

        viewer, manager = create_account(username="settings.viewer"), create_account(username="settings.manager")
        grant(viewer, "accounts.view_settings", "settings-view")
        grant(manager, "accounts.manage_settings", "settings-manage")
        url = "/api/accounts/tables/extensions/"
        self.assertEqual(client_for(viewer).get(url).status_code, 200)
        self.assertEqual(client_for(viewer).post(url, {"extension_number": "301"}, format="json").status_code, 403)
        self.assertEqual(client_for(viewer).get("/api/accounts/tables/statistics/").status_code, 200)
        self.assertEqual(client_for(manager).post(url, {"extension_number": "301"}, format="json").status_code, 201)
