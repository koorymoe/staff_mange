from dataclasses import dataclass

from django.core.exceptions import ObjectDoesNotExist, ValidationError
from django.db import IntegrityError, transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine

from .. import codes
from ..models import ArchiveLetter, Category, ConfidentialityLevel, ExternalParty, LetterType
from . import confidentiality
from ._refusal import deciding_block, require

READER_CODES = frozenset(codes.ARCHIVE_CODES)
CODE_TAKEN = "الرمز مستخدم لعنصر آخر."
LEVEL_IN_USE = "لا تُعطَّل درجة سرية عليها كتب؛ انقل الكتب إلى درجة أخرى أولاً."


@dataclass(frozen=True)
class Catalog:
    model: type
    manage_code: str
    fields: tuple
    fixed_after_create: tuple = ()


CATALOGS = {
    "parties": Catalog(ExternalParty, codes.MANAGE_PARTIES, ("name_ar", "name_en", "kind", "parent", "is_active")),
    "letter-types": Catalog(LetterType, codes.MANAGE_SETTINGS, ("code", "name_ar", "name_en", "applies_to", "is_active"),
                            ("code",)),
    "categories": Catalog(Category, codes.MANAGE_SETTINGS, ("code", "name_ar", "name_en", "parent", "is_active"),
                          ("code",)),
    "confidentiality": Catalog(ConfidentialityLevel, codes.MANAGE_SETTINGS,
                               ("code", "name_ar", "name_en", "rank", "required_code", "is_active"), ("code",)),
}


class CatalogNotFound(ObjectDoesNotExist):
    pass


def catalog(kind):
    if kind not in CATALOGS:
        raise CatalogNotFound(kind)
    return CATALOGS[kind]


# --- القراءة ---

def catalog_rows(*, actor, catalog_name, include_inactive=False, request=None):
    spec = catalog(catalog_name)
    if include_inactive or not READER_CODES & set(engine.held_codes(actor)):
        with deciding_block(actor, request):
            require(actor, spec.manage_code)
    rows = spec.model.objects.all()
    return rows if include_inactive else rows.filter(is_active=True)


# --- التحقق ---

def _no_cycle(row):
    seen, parent = {row.pk}, row.parent
    while parent is not None:
        if parent.pk in seen:
            raise ValidationError({"parent": "لا يكون العنصر أباً لنفسه أو لأحد آبائه."})
        seen.add(parent.pk)
        parent = parent.parent


def _check_levels(row):
    levels = list(ConfidentialityLevel.objects.select_for_update().order_by("rank"))
    levels = [row if level.pk == row.pk else level for level in levels]
    if row.pk is None:
        levels.append(row)
    problems = confidentiality.configuration_problems(levels)
    if problems:
        raise ValidationError({"detail": problems})
    if row.pk is not None and not row.is_active and ArchiveLetter.objects.filter(confidentiality=row).exists():
        raise ValidationError({"is_active": LEVEL_IN_USE})


def _value(row, field):
    value = getattr(row, field)
    return value.pk if hasattr(value, "pk") else value


# --- الإنشاء والتعديل ---

def save_catalog_row(*, actor, catalog_name, row_id=None, request=None, **fields):
    spec = catalog(catalog_name)
    unknown = set(fields) - set(spec.fields)
    if unknown:
        raise ValidationError({name: "حقل غير مسموح." for name in sorted(unknown)})
    with deciding_block(actor, request):
        require(actor, spec.manage_code)
        if row_id is None:
            row, old = spec.model(), None
        else:
            row = spec.model.objects.select_for_update().filter(pk=row_id).first()
            if row is None:
                raise CatalogNotFound(row_id)
            fixed = [field for field in spec.fixed_after_create if field in fields and fields[field] != getattr(row, field)]
            if fixed:
                raise ValidationError({field: "لا يتغير بعد الإنشاء." for field in fixed})
            old = {field: _value(row, field) for field in spec.fields}
        for field, value in fields.items():
            setattr(row, field, value)
        if "parent" in spec.fields:
            _no_cycle(row)
        row.full_clean()
        if spec.model is ConfidentialityLevel:
            _check_levels(row)
        new = {field: _value(row, field) for field in spec.fields}
        changed = {field: {"old": old[field] if old else None, "new": new[field]}
                   for field in spec.fields if not old or old[field] != new[field]}
        if old is not None and not changed:
            return row
        try:
            with transaction.atomic():
                row.save()
        except IntegrityError as error:
            raise ValidationError({"code": CODE_TAKEN}) from error
        record_event(AuditLog.Action.CREATE if old is None else AuditLog.Action.UPDATE, actor=actor, target=row,
                     request=request, changes={"event": "catalog_saved", "catalog": catalog_name, "changed": changed})
    return row
