import datetime

from django.test import TestCase

from apps.accounts.models import User
from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.authorization.models import Permission, Scope
from apps.organisation import services as organisation_services
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation.models import Organisation, OrganisationStructureVersion, OrganisationUnitType, PositionAssignment, PositionKind
from apps.organisation.tests import unit as make_unit
from core.system_actor import system_actor

from .. import services
from ..codes import CORRESPONDENCE_CODES

SETUP = system_actor("correspondence test setup")
START = datetime.date(2026, 1, 1)
CODES = CORRESPONDENCE_CODES


def permissions():
    names = {entry.code: entry.name_en for entry in BUSINESS_CODES}
    return {
        code: Permission.objects.filter(code=code).first()
        or authorization_services.create_permission(actor=SETUP, code=code, name_en=names[code])
        for code in CODES
    }


def make_role(code, *codes):
    rows = permissions()
    role = authorization_services.create_role(actor=SETUP, code=code, name_en=code)
    for name in codes:
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=rows[name])
    return role


def assign_role(user, role, scope_type=Scope.Type.GLOBAL, **anchor):
    scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
    return authorization_services.assign_role(actor=SETUP, profile=user.profile, role=role, scope=scope, valid_from=START)


def build_world(target):
    permissions()
    unit_type = OrganisationUnitType.objects.create(code="unit", name_en="Unit", name_ar="وحدة")
    target.org = Organisation.objects.create(name_en="Alasbat", name_ar="الأسباط", code="alasbat")
    target.version = OrganisationStructureVersion.objects.create(
        organisation=target.org, name_en="v1", name_ar="v1", effective_from=START, is_active=True,
    )

    def unit(code, parent=None, version=None):
        return make_unit(version or target.version, unit_type, code, code, code, parent)

    target.unit_factory = unit
    target.college = unit("college")
    target.cs = unit("cs", target.college)
    target.lab = unit("lab", target.cs)
    target.civil = unit("civil", target.college)
    target.media = unit("media", target.college)
    target.member = PositionKind.objects.create(code="member", name_en="Member", name_ar="عضو")

    def position(code, unit_, parent=None):
        return organisation_services.create_position(code=code, name_en=code, name_ar=code, unit=unit_, parent=parent,
                                                     kind=target.member, actor=SETUP)

    target.dean = position("dean", target.college)
    target.cs_head = position("cs-head", target.cs, target.dean)
    target.cs_staff = position("cs-staff", target.cs, target.cs_head)
    target.lab_head = position("lab-head", target.lab, target.cs_head)
    target.lab_staff = position("lab-staff", target.lab, target.lab_head)
    target.civil_head = position("civil-head", target.civil, target.dean)
    target.civil_staff = position("civil-staff", target.civil, target.civil_head)
    target.media_head = position("media-head", target.media, target.dean)

    target.correspondent = make_role("correspondent", *CODES)
    target.member_role = authorization_services.create_position_role(
        actor=SETUP, role=target.correspondent, scope_type=Scope.Type.UNIT, position_kind=target.member,
    )
    for held in (target.dean, target.cs_head, target.cs_staff, target.lab_head, target.lab_staff, target.civil_head,
                 target.civil_staff, target.media_head):
        user = create_account(username=held.code)
        seated(actor=SETUP, profile=user.profile, position=held, start_date=START)


class CorrespondenceFixture(TestCase):
    @classmethod
    def setUpTestData(cls):
        build_world(cls)

    def user_of(self, position):
        return User.objects.get(username=position.code)

    def new_position(self, code, unit, parent=None, kind="member", holder=None, **extra):
        position = organisation_services.create_position(
            code=code, name_en=code, name_ar=code, unit=unit, parent=parent,
            kind=self.member if kind == "member" else kind, actor=SETUP, **extra,
        )
        if holder is not None:
            seated(actor=SETUP, profile=holder.profile, position=position, start_date=START)
        return position

    def new_user(self, username):
        return create_account(username=username)

    def acting(self, position, user, end=None):
        return seated(
            actor=SETUP, profile=user.profile, position=position, assignment_type=PositionAssignment.Type.ACTING,
            start_date=START, end_date=end or datetime.date(2099, 12, 31),
        )

    def send(self, sender, target, actor=None, **extra):
        return services.send_correspondence(
            actor=actor or self.user_of(sender), sender_position=sender, target_position=target,
            subject="Subject", body="Body text", **extra,
        )

    def act(self, operation, correspondence, actor=None, note=""):
        correspondence.refresh_from_db()
        actor = actor or self.user_of(correspondence.current_recipient_position)
        return getattr(services, f"{operation}_correspondence")(actor=actor, correspondence=correspondence, note=note)

    def steps(self, correspondence):
        return list(correspondence.route_steps.order_by("sequence").values_list("action", "from_position__code", "to_position__code"))
