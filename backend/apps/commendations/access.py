"""من يرى الكتب ومن يسجّلها، بنطاق الصلاحية لا بمجرد حملها (نمط hr/access.py).

- المدير العام النشط، أو صاحب الرمز بنطاق «عام»: الجميع.
- غيره: الكتب المسجَّلة في وحدات نطاقه، أو التي فيها مستفيد منتمٍ اليوم إلى وحدة في نطاقه.
- ومن يعالج الكتاب الآن في المسار يراه (قواعد الرؤية في workflow).
- الموظف يرى كتبه المعتمدة فقط («إنجازاتي»)؛ لا يرى المسودات ولا ما قيد التدقيق.
"""

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied
from django.db.models import Q

from apps.authorization import engine
from apps.hr import access as hr_access
from apps.organisation.models import OrganisationUnit
from apps.workflow.services.queries import visible_instances

from .models import Commendation
from .workflow_subject import COMMENDATION


def superuser(actor):
    return hr_access._active_superuser(actor)


def _everyone(actor, code):
    return superuser(actor) or engine.authorize(actor, code).allowed


def _units(actor, code):
    return engine.scope_queryset(actor, code, OrganisationUnit.objects.all()).values("pk")


def visible(actor, code):
    """الكتب التي يصل إليها code. للعرض: code=VIEW، مع ما يعالجه الشخص الآن."""
    rows = Commendation.objects.all()
    if actor is None or not getattr(actor, "is_authenticated", False):
        return rows.none()
    if _everyone(actor, code):
        return rows
    people = get_user_model().objects.filter(hr_access.people_q(actor, code)).values("pk")
    handled = visible_instances(actor).filter(subject_type=COMMENDATION.key).values("subject_id")
    return rows.filter(Q(registering_unit__in=_units(actor, code)) | Q(recipients__user__in=people) | Q(pk__in=handled)).distinct()


def may_register(actor, unit, users, request=None):
    """التسجيل لوحدة ولموظفين: الرمز يغطي الوحدة المسجِّلة وكل مستفيد. الرفض يُسجَّل في التدقيق."""
    if superuser(actor):
        return
    from .codes import REGISTER

    covered = _everyone(actor, REGISTER) or OrganisationUnit.objects.filter(pk=unit.pk, pk__in=_units(actor, REGISTER)).exists()
    if covered and all(hr_access.may(actor, REGISTER, user) for user in users):
        return
    engine.deny(actor, engine.Decision(False, REGISTER, "OUT_OF_SCOPE"), resource=None, request=request)


def require_somewhere(actor, code, request=None):
    """يملك الرمز بأي نطاق (المدير العام دائماً). القرار الفعلي على الوحدة والمستفيدين بعده (may_register)."""
    if superuser(actor):
        return
    if actor is None or not getattr(actor, "is_authenticated", False):
        raise PermissionDenied(engine.DENIED_MESSAGE)
    if not _units(actor, code).exists() and not engine.authorize(actor, code).allowed:
        engine.deny(actor, engine.Decision(False, code, "NO_GRANT"), resource=None, request=request)


def require_code(actor, code, target=None, request=None):
    """رمز بلا نطاق محدد (الإلغاء، الإقرار): المدير العام يمرّ؛ غيره بالمحرك على الكتاب نفسه."""
    if superuser(actor):
        return
    if actor is None or not getattr(actor, "is_authenticated", False):
        raise PermissionDenied(engine.DENIED_MESSAGE)
    engine.require(actor, code, target if target is not None else Commendation(), request=request)
