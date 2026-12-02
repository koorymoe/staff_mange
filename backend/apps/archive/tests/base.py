import datetime

from django.utils import timezone

from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.organisation.tests import make_organisation
from core.system_actor import system_actor

from ..models import ArchiveLetter, ConfidentialityLevel
from ..services import numbering

SETUP = system_actor("archive test setup")


class ArchiveFixture:

    # --- بيانات الاختبار ---
    def make_world(self):
        self.organisation = make_organisation()
        self.normal = ConfidentialityLevel.objects.get(code="normal")
        self.clerk = create_account(username="archive.clerk")
        self.root = create_account(username="archive.root", is_staff=True, is_superuser=True, actor=SETUP)
        self.permissions = {}
        self.roles = 0

    def permission(self, code):
        if code not in self.permissions:
            self.permissions[code] = authorization_services.create_permission(actor=SETUP, code=code, name_en=code)
        return self.permissions[code]

    def grant(self, account, *codes_, scope_type="GLOBAL"):
        self.roles += 1
        role = authorization_services.create_role(actor=SETUP, code=f"archive-role-{self.roles}", name_en="Role")
        for code in codes_:
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.permission(code))
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope,
                                           valid_from=datetime.date(2026, 1, 1))

    def register(self, direction="IN", *, number=None, manual=False, policy=None, **extra):
        values = {
            "direction": direction, "state": ArchiveLetter.State.REGISTERED, "subject": "كتاب",
            "confidentiality": self.normal, "organisation": self.organisation, "created_by": self.clerk,
            "registered_by": self.clerk, "registered_at": timezone.now(), "manual_number": manual, **extra,
        }
        if number is None:
            number, policy = numbering.issue(direction)
        return ArchiveLetter.objects.create(registry_number=number, numbering_policy=None if manual else policy,
                                            **values)
