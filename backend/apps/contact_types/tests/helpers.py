from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import PhoneCountry, PhonePrefix
from apps.accounts.services.account import create_account
from apps.accounts.services.phone import add_phone_number
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.authorization.models import Permission, Role, Scope
from core.system_actor import system_actor

from .. import services
from ..codes import CONTACT_METHOD_CODES
from ..models import ContactMethodType

SETUP = system_actor("contact_types test setup")
GLOBAL, SELF = Scope.Type.GLOBAL, Scope.Type.SELF


def permissions():
    names = {entry.code: entry.name_en for entry in BUSINESS_CODES}
    return {
        code: Permission.objects.filter(code=code).first()
        or authorization_services.create_permission(actor=SETUP, code=code, name_en=names[code])
        for code in CONTACT_METHOD_CODES
    }


def grant(account, codes, scope_type=SELF):
    rows = permissions()
    role = authorization_services.create_role(actor=SETUP, code=f"contact-role-{Role.objects.count() + 1}", name_en="Test role")
    for code in codes:
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=rows[code])
    scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type)[0]
    return authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope)


def phone_of(user, raw="07801234567"):
    iraq = PhoneCountry.objects.get(code="IQ")
    PhonePrefix.objects.get_or_create(country=iraq, prefix="78", defaults={"operator": iraq.operators.first()})
    PhonePrefix.objects.get_or_create(country=iraq, prefix="77", defaults={"operator": iraq.operators.first()})
    return add_phone_number(user, raw)


def refusals(code=None):
    entries = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).order_by("pk")
    return entries.filter(changes__code=code) if code else entries


class ContactTestCase(TestCase):

    def setUp(self):
        permissions()
        self.owner = create_account(username="owner")
        self.other = create_account(username="other")
        self.telegram = ContactMethodType.objects.create(code="telegram", name_en="Telegram", name_ar="تيليغرام")
        self.whatsapp = ContactMethodType.objects.create(code="whatsapp", name_en="WhatsApp", name_ar="واتساب")
        grant(self.owner, CONTACT_METHOD_CODES)

    def add(self, actor=None, profile=None, kind=None, **fields):
        actor = actor or self.owner
        return services.create_contact_method(actor=actor, profile=profile or actor.profile, contact_method_type=kind or self.telegram,
                                              **fields)

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client
