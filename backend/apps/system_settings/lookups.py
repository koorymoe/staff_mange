from dataclasses import dataclass

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied
from django.db import models, transaction

from apps.accounts.models import UserType
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.commendations.models import CommendationIssuer, CommendationKind
from apps.contact_types.models import ContactMethodType
from apps.correspondence.models import CorrespondenceType
from apps.document.models import DocumentType
from apps.institution.models import InstitutionLeadershipPosition, InstitutionType
from apps.organisation.models import MembershipType, Organisation, OrganisationUnitType, PositionKind


NOT_ALLOWED_MESSAGE = "إدارة البيانات المرجعية مقصورة على مدير نظام فعّال."
NAMES = ("name_en", "name_ar")


@dataclass(frozen=True)
class Lookup:
    model: type[models.Model]
    fields: tuple[str, ...]
    ordering: tuple[str, ...] = ("code",)


LOOKUPS = {
    "user-types": Lookup(UserType, ("name", "description", "is_active"), ("name",)),
    "organisations": Lookup(Organisation, (*NAMES, "is_active"), ("name_en",)),
    "unit-types": Lookup(OrganisationUnitType, (*NAMES, "is_active"), ("name_en",)),
    "position-kinds": Lookup(PositionKind, (*NAMES, "is_leadership", "is_active"), ("name_en",)),
    "membership-types": Lookup(MembershipType, (*NAMES, "is_primary", "allows_multiple", "is_active"), ("name_en",)),
    "document-types": Lookup(DocumentType, (*NAMES, "is_active"), ("name_en",)),
    "contact-method-types": Lookup(ContactMethodType, (*NAMES, "is_active"), ("name_en",)),
    "correspondence-types": Lookup(CorrespondenceType, (*NAMES, "is_active"), ("name_en",)),
    "institution-types": Lookup(InstitutionType, (*NAMES, "is_active"), ("name_en",)),
    "institution-leadership-positions": Lookup(InstitutionLeadershipPosition, (*NAMES, "is_active"), ("name_en",)),
    "commendation-kinds": Lookup(CommendationKind, (*NAMES, "seniority_months", "is_active"), ("name_en",)),
    "commendation-issuers": Lookup(CommendationIssuer, (*NAMES, "is_active"), ("name_ar",)),
}


def require_manager(actor):
    if not get_user_model().objects.filter(pk=getattr(actor, "pk", None), is_active=True, is_superuser=True).exists():
        raise PermissionDenied(NOT_ALLOWED_MESSAGE)


def _blank_to_none(lookup, name, value):
    field = lookup.model._meta.get_field(name)
    if value == "" and field.null:
        return None
    return field.to_python(value)  # "6" ← نص من الواجهة يصير رقماً للحقول الرقمية


def create(*, actor, kind, values, request=None):
    lookup = LOOKUPS[kind]
    with transaction.atomic():
        require_manager(actor)
        row = lookup.model(code=values["code"], **{name: _blank_to_none(lookup, name, values[name]) for name in lookup.fields if name in values})
        row.full_clean()
        row.save()
        record_event(AuditLog.Action.CREATE, actor=actor, target=row, request=request,
                     changes={name: getattr(row, name) for name in ("code", *lookup.fields) if name != "description"})
    return row


def update(*, actor, kind, row, values, request=None):
    lookup = LOOKUPS[kind]
    with transaction.atomic():
        require_manager(actor)
        locked = lookup.model.objects.select_for_update().get(pk=row.pk)
        changes = {}
        for name in lookup.fields:
            if name not in values:
                continue
            value = _blank_to_none(lookup, name, values[name])
            if getattr(locked, name) != value:
                changes[name] = {"old": getattr(locked, name), "new": value}
                setattr(locked, name, value)
        if changes:
            locked.full_clean()
            locked.save()
            action = AuditLog.Action.UPDATE
            if list(changes) == ["is_active"]:
                action = AuditLog.Action.RESTORE if locked.is_active else AuditLog.Action.SOFT_DELETE
            record_event(action, actor=actor, target=locked, request=request, changes=changes)
    return locked
