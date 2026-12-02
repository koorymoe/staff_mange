"""من يرى ملف موظف ومن يعدّله، بنطاق الصلاحية لا بمجرد حملها.

الموظف يُحسب في كل وحدة له فيها انتماء فعّال اليوم (أساسي أو إضافي). صلاحية الموارد البشرية بنطاق وحدة أو فرع
تصل إلى موظفي تلك الوحدات فقط؛ النطاق العام (GLOBAL) يصل إلى الجميع؛ المدير العام النشط يصل إلى الجميع.
الانتماء نفسه لا يمنح شيئاً: هو يحدد مكان الموظف فقط، والصلاحية تأتي من دور مُسند صراحةً.
"""

from django.contrib.auth import get_user_model
from django.db.models import Q
from django.utils import timezone

from apps.authorization import engine
from apps.organisation.models import OrganisationUnit, UnitMembership


def _active_superuser(actor):
    return bool(actor and actor.is_authenticated and get_user_model().objects.filter(pk=actor.pk, is_active=True, is_superuser=True).exists())


def _memberships_in_force():
    today = timezone.localdate()
    return UnitMembership.objects.filter(Q(end_date__isnull=True) | Q(end_date__gte=today), is_active=True, start_date__lte=today)


def _everyone(actor, code):
    return _active_superuser(actor) or engine.authorize(actor, code).allowed


def _units(actor, code):
    return engine.scope_queryset(actor, code, OrganisationUnit.objects.all()).values("pk")


def people_q(actor, *codes):
    """شرط على المستخدمين: من تصل إليهم أي من الصلاحيات المطلوبة. Q() للجميع، وشرط مستحيل لمن لا يصل لأحد."""
    if any(_everyone(actor, code) for code in codes):
        return Q()
    reachable = Q(pk__in=[])
    for code in codes:
        members = _memberships_in_force().filter(organisation_unit__in=_units(actor, code)).values("profile__user_id")
        reachable |= Q(pk__in=members)
    return reachable


def may(actor, code, user):
    """هل تصل صلاحية code إلى ملف هذا الموظف؟"""
    if _everyone(actor, code):
        return True
    return _memberships_in_force().filter(profile__user_id=user.pk, organisation_unit__in=_units(actor, code)).exists()


def may_any(actor, user, *codes):
    return any(may(actor, code, user) for code in codes)
