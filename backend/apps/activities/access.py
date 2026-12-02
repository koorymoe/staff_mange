"""من يرى النشاطات ومن يسجّلها، بنطاق الصلاحية لا بمجرد حملها (نمط commendations/access.py).

- المدير العام النشط، أو صاحب الرمز بنطاق «عام»: الجميع.
- غيره: النشاطات المسجَّلة في وحدات نطاقه، أو التي فيها مشارك منتمٍ اليوم إلى وحدة في نطاقه.
- الإحصاءات والتصدير تُحسب على هذا النطاق نفسه في الخادم؛ إخفاء الواجهة ليس حماية.
"""

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied
from django.db.models import Q

from apps.authorization import engine
from apps.hr import access as hr_access
from apps.organisation.models import OrganisationUnit

from .models import Activity


def superuser(actor):
    return hr_access._active_superuser(actor)


def _authenticated(actor):
    return actor is not None and getattr(actor, "is_authenticated", False)


def everyone(actor, code):
    return superuser(actor) or engine.authorize(actor, code).allowed


def units(actor, code):
    return engine.scope_queryset(actor, code, OrganisationUnit.objects.all()).values("pk")


def visible(actor, code):
    rows = Activity.objects.all()
    if not _authenticated(actor):
        return rows.none()
    if everyone(actor, code):
        return rows
    people = get_user_model().objects.filter(hr_access.people_q(actor, code)).values("pk")
    return rows.filter(Q(organizing_unit__in=units(actor, code)) | Q(participants__user__in=people)).distinct()


def may_register(actor, unit, users, code, request=None):
    """التسجيل لوحدة ولموظفين: الرمز يغطي الوحدة المسجِّلة وكل مشارك. الرفض يُسجَّل في التدقيق."""
    if superuser(actor):
        return
    covered = everyone(actor, code) or OrganisationUnit.objects.filter(pk=unit.pk, pk__in=units(actor, code)).exists()
    if covered and all(hr_access.may(actor, code, user) for user in users):
        return
    engine.deny(actor, engine.Decision(False, code, "OUT_OF_SCOPE"), resource=None, request=request)


def require_somewhere(actor, code, request=None):
    if superuser(actor):
        return
    if not _authenticated(actor):
        raise PermissionDenied(engine.DENIED_MESSAGE)
    if not units(actor, code).exists() and not engine.authorize(actor, code).allowed:
        engine.deny(actor, engine.Decision(False, code, "NO_GRANT"), resource=None, request=request)


def require_global(actor, code, request=None):
    """رموز الإدارة العامة (أنواع النشاط): نطاق عام فقط."""
    if superuser(actor):
        return
    if not _authenticated(actor):
        raise PermissionDenied(engine.DENIED_MESSAGE)
    engine.require(actor, code, request=request)


def require_on(actor, code, item, request=None):
    """الرمز على نشاط بعينه (التعديل، الإلغاء): المحرك يقرر على وحدته."""
    if superuser(actor):
        return
    if not _authenticated(actor):
        raise PermissionDenied(engine.DENIED_MESSAGE)
    engine.require(actor, code, item, request=request)


def reach_q(actor, code):
    """شرط على المشاركات (ActivityParticipant) التي يصل إليها code: الموظف ضمن النطاق اليوم، أو وحدته يوم
    النشاط ضمن النطاق. None = يصل إلى الجميع (المدير العام أو النطاق العام)."""
    if everyone(actor, code):
        return None
    people = get_user_model().objects.filter(hr_access.people_q(actor, code)).values("pk")
    return Q(user__in=people) | Q(unit_at_activity__in=units(actor, code))


def reachable(actor, code, participants):
    condition = reach_q(actor, code)
    return participants if condition is None else participants.filter(condition)
