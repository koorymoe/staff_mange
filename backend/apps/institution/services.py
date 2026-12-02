from datetime import timedelta

from django.core.exceptions import ValidationError
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .models import Institution, InstitutionLeadership


def record_lookup_save(*, instance, is_create, actor=None, request=None):
    record_event(
        AuditLog.Action.CREATE if is_create else AuditLog.Action.UPDATE,
        actor=actor,
        target=instance,
        request=request,
    )


def create_institution(*, actor=None, request=None, **fields):
    with transaction.atomic():
        institution = Institution(**fields)
        institution.full_clean()
        institution.save()
        record_event(AuditLog.Action.CREATE, actor=actor, target=institution, request=request)
    return institution


def update_institution(*, institution, actor=None, request=None, **fields):
    with transaction.atomic():
        changes = {}
        for field, value in fields.items():
            old = getattr(institution, field)
            if old != value:
                changes[field] = {"old": str(old) if old else None, "new": str(value) if value else None}
            setattr(institution, field, value)
        institution.full_clean()
        institution.save()
        record_event(AuditLog.Action.UPDATE, actor=actor, target=institution, request=request, changes=changes or None)
    return institution


def appoint_institution_leader(
    *, institution, position, start_date, full_name_ar="", full_name_en="", actor=None, request=None
):
    with transaction.atomic():
        predecessor = (
            institution.leaderships.select_for_update().filter(position=position, end_date__isnull=True).first()
        )
        if predecessor is not None:
            if start_date <= predecessor.start_date:
                raise ValidationError(
                    {"start_date": "يجب أن يكون تاريخ البداية بعد تاريخ بداية شاغل المنصب الحالي."},
                    code="start_before_current_holder",
                )
            predecessor.end_date = start_date - timedelta(days=1)
            predecessor.full_clean()
            predecessor.save()
            record_event(
                AuditLog.Action.UPDATE,
                actor=actor,
                target=predecessor,
                request=request,
                changes={"end_date": {"old": None, "new": str(predecessor.end_date)}},
            )

        leadership = InstitutionLeadership(
            institution=institution,
            position=position,
            start_date=start_date,
            full_name_ar=full_name_ar,
            full_name_en=full_name_en,
        )
        leadership.full_clean()
        leadership.save()
        record_event(AuditLog.Action.CREATE, actor=actor, target=leadership, request=request)
    return leadership


def end_institution_leadership(*, leadership, end_date, actor=None, request=None):
    with transaction.atomic():
        leadership = InstitutionLeadership.objects.select_for_update().get(pk=leadership.pk)
        if leadership.end_date is not None:
            raise ValidationError({"end_date": "هذه الفترة منتهية بالفعل."}, code="already_ended")
        leadership.end_date = end_date
        leadership.full_clean()
        leadership.save()
        record_event(
            AuditLog.Action.UPDATE,
            actor=actor,
            target=leadership,
            request=request,
            changes={"end_date": {"old": None, "new": str(end_date)}},
        )
    return leadership
