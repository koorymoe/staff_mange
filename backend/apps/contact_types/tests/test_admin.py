from django.contrib.auth.models import Permission as DjangoPermission
from django.urls import reverse

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog

from .. import codes
from ..models import ContactMethod, ContactMethodType
from .helpers import GLOBAL, SETUP, ContactTestCase, grant, refusals


def staff(username):
    user = create_account(username=username, is_staff=True, actor=SETUP)
    user.user_permissions.add(*DjangoPermission.objects.filter(content_type__app_label="contact_types"))
    return user


class AdminTests(ContactTestCase):
    def setUp(self):
        super().setUp()
        self.clerk = staff("clerk")
        self.client.force_login(self.clerk)

    def add_form(self, **data):
        return {"profile": self.other.profile.pk, "contact_method_type": self.telegram.pk, "value": "@admin",
                "phone_number": "", "is_active": "on", **data}

    def test_django_permissions_alone_reach_nothing_and_a_refused_add_is_recorded(self):
        self.add(value="@owners")
        changelist = self.client.get(reverse("admin:contact_types_contactmethod_changelist"))
        self.assertEqual(changelist.context["cl"].result_count, 0)
        response = self.client.post(reverse("admin:contact_types_contactmethod_add"), self.add_form())
        self.assertEqual(response.status_code, 403)
        self.assertFalse(ContactMethod.objects.filter(profile=self.other.profile).exists())
        refusal = refusals(codes.ADD).get()
        self.assertEqual((refusal.actor, refusal.target_object_id), (self.clerk, None))

    def test_with_engine_grants_the_admin_adds_and_corrects_through_the_services(self):
        grant(self.clerk, [codes.VIEW, codes.ADD, codes.CHANGE, codes.DELETE], GLOBAL)
        self.assertEqual(self.client.post(reverse("admin:contact_types_contactmethod_add"), self.add_form()).status_code, 302)
        method = ContactMethod.objects.get(profile=self.other.profile)
        url = reverse("admin:contact_types_contactmethod_change", args=[method.pk])
        self.assertEqual(self.client.post(url, {"contact_method_type": self.telegram.pk, "value": "@fixed", "phone_number": ""}).status_code, 302)
        method.refresh_from_db()
        self.assertEqual((method.value, method.is_active, method.profile), ("@fixed", False, self.other.profile))
        actions = list(AuditLog.objects.filter(target_object_id=method.pk, target_content_type__app_label="contact_types")
                       .order_by("pk").values_list("action", flat=True))
        self.assertEqual(actions, ["CREATE", "UPDATE", "SOFT_DELETE"])
        self.assertEqual(self.client.post(reverse("admin:contact_types_contactmethod_delete", args=[method.pk]), {"post": "yes"}).status_code, 403)

    def test_types_are_an_active_superusers(self):
        self.assertEqual(self.client.get(reverse("admin:contact_types_contactmethodtype_changelist")).status_code, 403)
        root = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.client.force_login(root)
        response = self.client.post(reverse("admin:contact_types_contactmethodtype_add"),
                                    {"code": "linkedin", "name_en": "LinkedIn", "name_ar": "لينكدإن", "is_active": "on"})
        self.assertEqual(response.status_code, 302)
        created = ContactMethodType.objects.get(code="linkedin")
        self.assertEqual(AuditLog.objects.get(action="CREATE", target_object_id=created.pk,
                                              target_content_type__model="contactmethodtype").actor, root)
