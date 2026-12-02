"""من يرى التكليفات ومن يكلِّف بها (نطاق الصلاحية، نمط activities/access.py).

- كل شخص يرى ما يخصه دائماً: ما كلَّف به، وما أُسند إليه أو يتابعه، وما يراجعه.
- «مهام وحدتي» واللوحة العامة: رمز العرض بنطاقه (وحدة، أو وحدة وما تحتها، أو عام).
- التكليف لغيرك: رمز الإنشاء يغطي الوحدة المالكة وكل مسؤول. تكليف نفسك (مهمة شخصية) لا يحتاج رمزاً.
"""

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied
from django.db.models import Q

from apps.authorization import engine
from apps.hr import access as hr_access
from apps.organisation.models import OrganisationUnit

from .models import Assignment


def superuser(actor):
    return hr_access._active_superuser(actor)


def authenticated(actor):
    return actor is not None and getattr(actor, "is_authenticated", False)


def everyone(actor, code):
    return superuser(actor) or engine.authorize(actor, code).allowed


def units(actor, code):
    return engine.scope_queryset(actor, code, OrganisationUnit.objects.all()).values("pk")


def holds_somewhere(actor, code):
    return superuser(actor) or units(actor, code).exists() or engine.authorize(actor, code).allowed


def personal_q(actor):
    # المسودة لم تُرسل بعد: يراها منشئها وحده.
    return Q(created_by__user=actor) | (~Q(status="DRAFT") & (Q(members__user=actor) | Q(reviewer=actor)))


def mine(actor):
    if not authenticated(actor):
        return Assignment.objects.none()
    return Assignment.objects.filter(personal_q(actor)).distinct()


def visible(actor, code):
    """ما يخص الشخص، وما يصل إليه code بنطاقه."""
    rows = Assignment.objects.all()
    if not authenticated(actor):
        return rows.none()
    if everyone(actor, code):
        return rows.filter(personal_q(actor) | (Q(kind=Assignment.Kind.ASSIGNED) & ~Q(status="DRAFT"))).distinct()
    people = get_user_model().objects.filter(hr_access.people_q(actor, code)).values("pk")
    # مهام الآخرين الشخصية لا تظهر في نطاق الوحدة: هي لأصحابها فقط.
    scoped = (Q(unit__in=units(actor, code)) | Q(members__user__in=people)) & Q(kind=Assignment.Kind.ASSIGNED) & ~Q(status="DRAFT")
    return rows.filter(personal_q(actor) | scoped).distinct()


def may_create(actor, unit, users, code, request=None):
    """التكليف لغيرك يحتاج code على الوحدة وعلى كل شخص. تكليف نفسك وحدك مسموح دائماً."""
    if superuser(actor):
        return
    if not authenticated(actor):
        raise PermissionDenied(engine.DENIED_MESSAGE)
    if users and all(user.pk == actor.pk for user in users):
        # مهمة شخصية: في وحدة ينتمي إليها اليوم فقط، كي لا تُضاف مهام إلى قوائم وحدات أخرى.
        from django.utils import timezone

        from apps.organisation.models import UnitMembership

        today = timezone.localdate()
        if UnitMembership.objects.filter(Q(end_date__isnull=True) | Q(end_date__gte=today), profile__user=actor, is_active=True,
                                         start_date__lte=today, organisation_unit=unit).exists():
            return
        engine.deny(actor, engine.Decision(False, code, "OUT_OF_SCOPE"), resource=None, request=request)
    covered = everyone(actor, code) or OrganisationUnit.objects.filter(pk=unit.pk, pk__in=units(actor, code)).exists()
    if covered and all(user.pk == actor.pk or hr_access.may(actor, code, user) for user in users):
        return
    engine.deny(actor, engine.Decision(False, code, "OUT_OF_SCOPE"), resource=None, request=request)


def require_global(actor, code, request=None):
    if superuser(actor):
        return
    if not authenticated(actor):
        raise PermissionDenied(engine.DENIED_MESSAGE)
    engine.require(actor, code, request=request)


def is_creator(actor, item):
    return item.created_by.user_id == getattr(actor, "pk", None)


def is_assignee(actor, item):
    return item.members.filter(user_id=getattr(actor, "pk", None), role="ASSIGNEE").exists()


def can_manage(actor, item, code):
    """تعديل التكليف وإلغاؤه: المكلِّف، أو من يملك code على وحدته."""
    return superuser(actor) or is_creator(actor, item) or engine.authorize(actor, code, item).allowed


def current_approval(item):
    """المستوى المنتظر في سلسلة الاعتماد للتسليم الحالي، أو None إن لم تكن للمهمة سلسلة."""
    return item.approvals.filter(status="PENDING").order_by("-round", "level").first()


def can_review(actor, item):
    """في سلسلة الاعتماد: صاحب المستوى المنتظر وحده. وإلا المراجع المحدد، أو المكلِّف إن لم يُحدَّد مراجع."""
    if superuser(actor):
        return True
    step = current_approval(item) if item.pk else None
    if step is not None:
        return step.user_id == getattr(actor, "pk", None)
    if item.reviewer_id:
        return item.reviewer_id == getattr(actor, "pk", None)
    return is_creator(actor, item)


def unit_heads(unit):
    """شاغلو منصب رئاسة الوحدة الآن (الوكيل قبل الأصيل). فارغ إن لم يكن للوحدة رئيس واحد محدد."""
    from apps.organisation.services import seat_holders
    from apps.workflow.seats import head_seat

    seat = head_seat(unit)
    if seat.position is None:
        return []
    ids = [holder.profile.user_id for holder in seat_holders(seat.position, unit)]
    return list(get_user_model().objects.filter(pk__in=ids, is_active=True))
