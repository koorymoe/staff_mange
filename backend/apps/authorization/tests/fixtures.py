from apps.accounts.services.account import create_account
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit
from core.system_actor import system_actor

from .. import services
from ..models import Scope

SETUP = system_actor("test setup")


def administrator(username):
    return create_account(username=username, is_staff=True, is_superuser=True, actor=SETUP)


class AuthorizationFixture:
    def make_world(self):
        self.root_user = administrator("root")
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        unit_type = make_unit_type()
        self.root_unit = unit(self.version, unit_type, "root", "Root", "الجذر")
        self.college = unit(self.version, unit_type, "college", "College", "الكلية", self.root_unit)
        self.ali = create_account(username="ali").profile
        self.sara = create_account(username="sara").profile
        self.role = services.create_role(actor=SETUP, code="registrar", name_en="Registrar")
        self.permission = services.create_permission(actor=SETUP, code="organisation.move_unit", name_en="Move a unit")

    def scope(self, scope_type=Scope.Type.GLOBAL, **anchor):
        return services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
