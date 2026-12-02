"""انتماءات الأشخاص إلى الوحدات: إضافة وإنهاء وإلغاء، للمدير العام فقط، ومسجَّلة في التدقيق.
القواعد تأتي من نوع الانتماء (يعرّفه مدير النظام)، لا من الكود. لا شيء هنا يمنح صلاحية."""

import datetime

from django.contrib.auth import get_user_model
from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import transaction
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.authorization import engine
from apps.audit.services import record_event
from core.system_actor import SystemActor

from .models import OrganisationUnit, PositionAssignment, UnitMembership

MANAGE = "organisation.manage_unitmembership"
ACTOR_MESSAGE = _("Managing unit memberships needs an active superuser or the membership-management permission over that unit.")


def _require_actor(actor, resource, request=None):
    """المدير العام النشط، أو من يملك رمز إدارة الانتماءات بنطاق يغطي وحدة الانتماء (أو الوحدة نفسها عند الإضافة)."""
    if actor is None:
        raise ImproperlyConfigured("Membership changes need an explicit actor (a user, or a SystemActor).")
    if isinstance(actor, SystemActor):
        return
    superuser = get_user_model().objects.select_for_update().filter(pk=actor.pk, is_active=True, is_superuser=True)
    if list(superuser.values_list("pk", flat=True)):
        return
    try:
        engine.require(actor, MANAGE, resource, request=request, lock=True)
    except PermissionDenied as refused:
        raise PermissionDenied(ACTOR_MESSAGE) from refused


ONE_DAY = datetime.timedelta(days=1)


def lock_person(profile_id):
    """قفل صف الملف الشخصي حتى نهاية المعاملة. يأخذه كل من يكلّف الشخص بمنصب أو يغيّر تواريخ تكليفه، وكل من ينهي انتماءه
    أو يلغيه؛ فلا يُنشأ تكليف في اللحظة التي يُنهى فيها الانتماء الذي يغطيه (ولا العكس). لا يحتاج إلا صفاً موجوداً دائماً."""
    list(Profile.objects.select_for_update().filter(pk=profile_id).values_list("pk", flat=True))


def covers(profile_id, unit_id, start, end, *, without=None, ending=None):
    """هل تغطي انتماءات الشخص الفعّالة (غير الملغاة) في الوحدة نفسها الفترة [start, end] كاملةً بلا فجوة؟
    end=None: فترة مفتوحة، فلا يغطيها إلا انتماء مفتوح في آخر السلسلة. الانتماءات المتتالية المتصلة تُدمج.
    without: انتماء يُحسب كأنه ملغى؛ ending: (انتماء، تاريخ نهاية جديد) يُحسب كأنه انتهى به (لفحص الإنهاء قبل حفظه)."""
    spans = []
    for row in UnitMembership.objects.filter(profile_id=profile_id, organisation_unit_id=unit_id, is_active=True):
        if row.pk == without:
            continue
        spans.append((row.start_date, ending[1] if ending and row.pk == ending[0] else row.end_date))
    cursor = start
    for span_start, span_end in sorted(spans, key=lambda span: span[0]):
        if span_end is not None and span_end < cursor:
            continue
        if span_start > cursor:
            return False
        if span_end is None:
            return True
        cursor = span_end + ONE_DAY
        if end is not None and cursor > end:
            return True
    return False


def _refuse_uncovering(membership, *, without=None, ending=None):
    """لا يُنهى انتماء ولا يُلغى إن ترك تكليفاً قائماً (أصالةً أو وكالةً من داخل الوحدة) بلا غطاء.
    الشرط «كان مغطى وسيصبح غير مغطى» يستثني الوكالة الخارجية الموثّقة تلقائياً: لم تكن مغطاة بالانتماء أصلاً."""
    open_rows = PositionAssignment.objects.filter(
        profile_id=membership.profile_id, organisation_unit_id=membership.organisation_unit_id, is_active=True,
    ).select_related("position", "organisation_unit")
    for assignment in open_rows:
        if assignment.end_date is not None and assignment.end_date < membership.start_date:
            continue
        was = covers(membership.profile_id, membership.organisation_unit_id, assignment.start_date, assignment.end_date)
        if was and not covers(membership.profile_id, membership.organisation_unit_id, assignment.start_date, assignment.end_date,
                              without=without, ending=ending):
            until = assignment.end_date.isoformat() if assignment.end_date else _("بلا تاريخ نهاية")
            raise ValidationError({"end_date": _(
                "لا يمكن إنهاء هذا الانتماء أو إلغاؤه: صاحبه مكلَّف %(kind)s بمنصب «%(position)s» في «%(unit)s» (حتى %(until)s)، "
                "والتكليف يعتمد عليه. أنهِ التكليف أولاً."
            ) % {"kind": _("بالأصالة") if assignment.assignment_type == PositionAssignment.Type.REGULAR else _("بالوكالة"),
                 "position": assignment.position, "unit": assignment.organisation_unit, "until": until}})


def _overlaps(start, end, other_start, other_end):
    return (other_end is None or start <= other_end) and (end is None or other_start <= end)


def _in_force(profile_id, exclude=None):
    rows = UnitMembership.objects.filter(profile_id=profile_id, is_active=True).select_related("membership_type", "organisation_unit")
    return rows.exclude(pk=exclude) if exclude else rows


def check_rules(membership):
    """قواعد النوع على الفترة: لا تداخل لنفس الشخص والوحدة والنوع؛ الأساسي واحد في أي وقت؛ وما لا يقبل التكرار لا يتكرر."""
    kind = membership.membership_type
    for other in _in_force(membership.profile_id, exclude=membership.pk):
        if not _overlaps(membership.start_date, membership.end_date, other.start_date, other.end_date):
            continue
        if other.organisation_unit_id == membership.organisation_unit_id and other.membership_type_id == kind.pk:
            raise ValidationError({"start_date": _("This person already has this membership in this unit for an overlapping period.")})
        if kind.is_primary and other.membership_type.is_primary:
            raise ValidationError({"membership_type": _("This person already has a primary membership in “%(unit)s” for an overlapping period.")
                                   % {"unit": other.organisation_unit}})
        if not kind.allows_multiple and other.membership_type_id == kind.pk:
            raise ValidationError({"membership_type": _("This membership type allows one at a time; this person already has one in “%(unit)s”.")
                                   % {"unit": other.organisation_unit}})


def _snapshot(membership):
    return {
        "profile": membership.profile_id, "organisation_unit": membership.organisation_unit_id,
        "membership_type": membership.membership_type_id, "start_date": str(membership.start_date),
        "end_date": str(membership.end_date) if membership.end_date else None,
    }


def add_membership(*, actor, profile, organisation_unit, membership_type, start_date, end_date=None, note="", request=None):
    with transaction.atomic():
        _require_actor(actor, organisation_unit, request)
        Profile.objects.select_for_update().filter(pk=profile.pk).values_list("pk", flat=True).first()
        unit = OrganisationUnit.objects.select_related("structure_version").get(pk=organisation_unit.pk)
        if unit.structure_version.effective_to is not None:
            raise ValidationError({"organisation_unit": _("Units of an archived structure version take no new memberships.")})
        if not unit.is_active:
            raise ValidationError({"organisation_unit": _("An inactive unit takes no new memberships.")})
        if not membership_type.is_active:
            raise ValidationError({"membership_type": _("This membership type is inactive.")})
        membership = UnitMembership(
            profile=profile, organisation_unit=unit, membership_type=membership_type,
            start_date=start_date, end_date=end_date, note=note,
        )
        membership.full_clean()
        check_rules(membership)
        membership.save()
        record_event(AuditLog.Action.CREATE, actor=actor, target=membership, request=request, changes=_snapshot(membership))
        return membership


def _locked(actor, membership, request=None):
    locked = UnitMembership.objects.select_for_update().select_related("membership_type").get(pk=membership.pk)
    _require_actor(actor, locked, request)
    if not locked.is_active:
        raise ValidationError(_("A cancelled membership cannot be changed."))
    return locked


def end_membership(*, actor, membership, end_date=None, request=None):
    """إنهاء الانتماء بتاريخ (اليوم إن لم يُحدد). السجل يبقى. يُرفض إن ترك تكليفاً بالأصالة بلا غطاء."""
    with transaction.atomic():
        lock_person(membership.profile_id)
        locked = _locked(actor, membership, request)
        old = locked.end_date
        locked.end_date = end_date or timezone.localdate()
        locked.full_clean()
        check_rules(locked)
        _refuse_uncovering(locked, ending=(locked.pk, locked.end_date))
        locked.save()
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request,
                     changes={"end_date": {"old": str(old) if old else None, "new": str(locked.end_date)}})
        return locked


def cancel_membership(*, actor, membership, reason, request=None):
    """إلغاء انتماء سُجّل خطأً: لا يُحذف، يُعلَّم ملغى مع السبب."""
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"reason": _("A cancellation needs a reason.")})
    with transaction.atomic():
        lock_person(membership.profile_id)
        locked = _locked(actor, membership, request)
        _refuse_uncovering(locked, without=locked.pk)
        locked.is_active = False
        locked.cancelled_at = timezone.now()
        locked.cancellation_reason = reason
        locked.full_clean()
        locked.save()
        record_event(AuditLog.Action.SOFT_DELETE, actor=actor, target=locked, request=request, changes={"reason": reason})
        return locked
