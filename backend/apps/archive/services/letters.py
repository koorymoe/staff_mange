from django.core.exceptions import ObjectDoesNotExist, ValidationError
from django.db import IntegrityError, transaction
from django.db.models import Q
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.organisation.models import OrganisationStructureVersion

from .. import codes
from ..models import ArchiveEvent, ArchiveLetter, ConfidentialityLevel, Direction, NumberingPolicy
from . import confidentiality, numbering, search
from ._refusal import Refusal, deciding_block

CONFIDENTIALITY = "CONFIDENTIALITY"
REGISTER_CODES = {Direction.INCOMING: codes.REGISTER_INCOMING, Direction.OUTGOING: codes.REGISTER_OUTGOING}
EDITABLE = ("external_reference", "letter_date", "received_or_issued_on", "party", "letter_type", "category",
            "confidentiality", "subject", "summary", "owning_unit", "body", "signatory", "signatory_title")
SENSITIVE = {"subject", "summary", "external_reference", "body"}
MAX_NUMBER_LENGTH = 64


DUPLICATE_NUMBER = "رقم التسجيل مستخدم لكتاب آخر."


class LetterNotFound(ObjectDoesNotExist):
    pass


class DuplicateRegistryNumber(ValidationError):
    def __init__(self):
        super().__init__({"manual_number": DUPLICATE_NUMBER})


# --- فحص الصلاحية والسرية ---

def _refuse_level(code, letter):
    raise Refusal(engine.Decision(False, code, CONFIDENTIALITY), letter)


def _require(actor, code, letter, *, after=None):
    if after is None:
        decision = engine.authorize(actor, code, letter, lock=True)
    else:
        decision = engine.authorize_transition(actor, code, letter, after, lock=True)
    if not decision:
        raise Refusal(decision, letter)
    for target in (letter, after) if after is not None else (letter,):
        if not confidentiality.may_view_level(actor, target.confidentiality, target):
            _refuse_level(code, letter)


def _hidden_levels_q(actor, queryset):
    allowed = Q(pk__in=[])
    levels = list(ConfidentialityLevel.objects.all())
    for level in levels:
        if not level.is_active:
            continue
        rows = queryset.filter(confidentiality=level)
        for code in confidentiality.required_codes(level, levels):
            rows = rows.filter(pk__in=engine.scope_queryset(actor, code, ArchiveLetter.objects.all()).values("pk"))
        allowed |= Q(pk__in=rows.values("pk"))
    return allowed


def visible_letters(actor, queryset=None):
    from .referrals import participant_q

    queryset = queryset if queryset is not None else ArchiveLetter.objects.all()
    scoped = engine.scope_queryset(actor, codes.VIEW_LETTER, queryset)
    scoped = scoped.filter(~Q(state=ArchiveLetter.State.DRAFT) | Q(created_by_id=getattr(actor, "pk", None)))
    # أطراف الإحالة يرون الكتاب دون رمز العرض، ضمن درجة السرية التي يملكونها.
    involved = queryset.filter(participant_q(actor)).exclude(state=ArchiveLetter.State.DRAFT)
    from .policy import restriction_q

    return queryset.filter(Q(pk__in=scoped.filter(_hidden_levels_q(actor, scoped)).values("pk"))
                           | Q(pk__in=involved.filter(_hidden_levels_q(actor, involved)).values("pk"))).filter(restriction_q(actor))


def get_visible(actor, pk):
    letter = visible_letters(actor).filter(pk=pk).first()
    if letter is None:
        raise LetterNotFound(pk)
    return letter


def _is_visible(actor, pk):
    return visible_letters(actor).filter(pk=pk).exists()


def lock_visible(actor, pk):
    if not _is_visible(actor, pk):
        raise LetterNotFound(pk)
    locked = ArchiveLetter.objects.select_for_update().filter(pk=pk).first()
    if locked is None or not _is_visible(actor, pk):
        raise LetterNotFound(pk)
    return locked


def _require_reading(actor, code, letter):
    """أطراف الإحالة يكفيهم أن يكونوا طرفاً، مع فحص درجة السرية. غيرهم يحتاج الرمز."""
    from .referrals import is_participant

    if is_participant(actor, letter):
        if not confidentiality.may_view_level(actor, letter.confidentiality, letter):
            _refuse_level(code, letter)
        return
    _require(actor, code, letter)


def _viewed_today(actor, letter):
    start = timezone.localtime().replace(hour=0, minute=0, second=0, microsecond=0)
    return ArchiveEvent.objects.filter(letter=letter, actor=actor, kind=ArchiveEvent.Kind.VIEWED,
                                       created_at__gte=start).exists()


def require_view(actor, letter, request=None):
    with deciding_block(actor, request):
        letter = get_visible(actor, letter.pk)
        _require_reading(actor, codes.VIEW_LETTER, letter)
        # الاطلاع يُسجَّل في خط الكتاب مرة لكل شخص في اليوم، وفي سجل التدقيق كل مرة.
        if getattr(actor, "is_authenticated", False) and not _viewed_today(actor, letter):
            _event(letter, ArchiveEvent.Kind.VIEWED, actor)
        record_event(AuditLog.Action.READ, actor=actor, target=letter, request=request,
                     changes={"event": "letter_viewed"})
    return letter


def require_download(actor, letter, request=None):
    with deciding_block(actor, request):
        letter = get_visible(actor, letter.pk)
        _require_reading(actor, codes.VIEW_LETTER, letter)
        _require_reading(actor, codes.DOWNLOAD_FILE, letter)
    return letter


# --- التحقق من البيانات ---

def _active_version_exists(organisation_id):
    return OrganisationStructureVersion.objects.filter(organisation_id=organisation_id, is_active=True).exists()


def _validate(letter):
    errors = {}
    today = timezone.localdate()
    if letter.owning_unit_id is None and _active_version_exists(letter.organisation_id):
        errors["owning_unit"] = "اختر الوحدة المالكة؛ للمؤسسة هيكل تنظيمي فعّال."
    if letter.owning_unit_id is not None:
        unit = letter.owning_unit
        if not unit.is_active or not unit.structure_version.is_active:
            errors["owning_unit"] = "الوحدة المالكة يجب أن تكون فعّالة ضمن الهيكل الفعّال."
    for field in ("party", "letter_type", "category", "confidentiality"):
        row = getattr(letter, field)
        if row is not None and not row.is_active:
            errors[field] = "القيمة المختارة معطّلة."
    if letter.letter_date and letter.letter_date > today:
        errors["letter_date"] = "تاريخ الكتاب لا يكون في المستقبل."
    if letter.received_or_issued_on:
        if letter.received_or_issued_on > today:
            errors["received_or_issued_on"] = "التاريخ لا يكون في المستقبل."
        elif letter.letter_date and letter.received_or_issued_on < letter.letter_date:
            errors["received_or_issued_on"] = "لا يسبق تاريخ الكتاب."
    if not (letter.subject or "").strip():
        errors["subject"] = "الموضوع مطلوب."
    # الموقّع المخوّل: من يملك اعتماد الصادر على هذا الكتاب.
    if letter.signatory_id:
        if letter.direction != Direction.OUTGOING:
            errors["signatory"] = "الموقّع للكتب الصادرة فقط."
        elif not (letter.signatory.is_active and (letter.signatory.is_superuser
                                                  or engine.authorize(letter.signatory, codes.APPROVE_OUTGOING, letter).allowed)):
            errors["signatory"] = "الشخص المختار غير مخوّل بتوقيع الكتب الصادرة لهذه الوحدة."
    if errors:
        raise ValidationError(errors)
    letter.full_clean(exclude=["client_request_id"])


def _event(letter, kind, actor, **details):
    ArchiveEvent.objects.create(letter=letter, kind=kind, actor=actor, details=details)


# --- المسودة ---

def create_draft(*, actor, direction, client_request_id, organisation, confidentiality, subject, request=None,
                 **fields):
    if direction not in REGISTER_CODES:
        raise ValidationError({"direction": "اتجاه غير معروف."})
    unknown = set(fields) - set(EDITABLE)
    if unknown:
        raise ValidationError({"detail": f"حقول غير مدعومة: {', '.join(sorted(unknown))}"})
    existing = ArchiveLetter.objects.filter(client_request_id=client_request_id).first()
    if existing is not None:
        return _same_request(actor, existing, direction)
    letter = ArchiveLetter(direction=direction, client_request_id=client_request_id, organisation=organisation,
                           confidentiality=confidentiality, subject=(subject or "").strip(), created_by=actor,
                           **fields)
    _validate(letter)
    try:
        with deciding_block(actor, request):
            _require(actor, REGISTER_CODES[direction], letter)
            letter.save()
            _event(letter, ArchiveEvent.Kind.DRAFTED, actor)
            search.refresh(letter)
            record_event(AuditLog.Action.CREATE, actor=actor, target=letter, request=request, changes={
                "event": "letter_drafted", "direction": direction, "confidentiality": confidentiality.code,
            })
    except IntegrityError:
        existing = ArchiveLetter.objects.filter(client_request_id=client_request_id).first()
        if existing is None:
            raise
        return _same_request(actor, existing, direction)
    return letter


def _same_request(actor, existing, direction):
    if existing.created_by_id != getattr(actor, "pk", None) or existing.direction != direction:
        raise ValidationError({"client_request_id": "معرّف الطلب مستخدم لطلب آخر."})
    return existing


# --- التعديل ---

def update_letter(*, actor, letter, request=None, **fields):
    unknown = set(fields) - set(EDITABLE)
    if unknown:
        raise ValidationError({"detail": f"حقول غير مدعومة: {', '.join(sorted(unknown))}"})
    with deciding_block(actor, request):
        locked = lock_visible(actor, letter.pk)
        _require(actor, codes.CHANGE_LETTER, locked)
        if locked.state == ArchiveLetter.State.ARCHIVED:
            raise ValidationError({"detail": "الكتاب المؤرشف لا يُعدَّل؛ استرجعه أولاً."})
        changed = [field for field, value in fields.items() if getattr(locked, field) != value]
        if not changed:
            return locked
        after = ArchiveLetter.objects.get(pk=locked.pk)
        for field in changed:
            setattr(after, field, fields[field])
        if isinstance(after.subject, str):
            after.subject = after.subject.strip()
        _validate(after)
        _require(actor, codes.CHANGE_LETTER, locked, after=after)
        after.save(update_fields=[*changed, "updated_at"])
        # القيم القديمة والجديدة لكل حقل؛ الحقول الحساسة يُذكر تغيّرها فقط.
        search.refresh(after)
        _event(after, ArchiveEvent.Kind.CHANGED, actor, fields=sorted(changed), values={
            field: {"old": _shown(locked, field), "new": _shown(after, field)} for field in changed if field not in SENSITIVE
        })
        record_event(AuditLog.Action.UPDATE, actor=actor, target=after, request=request, changes={
            "event": "letter_changed",
            "fields": sorted(changed),
            "values": {field: _audit_value(locked, after, field) for field in changed if field not in SENSITIVE},
        })
    return after


def _shown(letter, field):
    current = getattr(letter, field)
    if current is None or current == "":
        return None
    if hasattr(current, "pk"):
        return getattr(current, "name", None) or getattr(current, "name_ar", None) or str(current)
    return current.isoformat() if hasattr(current, "isoformat") else current


def _audit_value(before, after, field):
    def value(letter):
        current = getattr(letter, field)
        if hasattr(current, "pk"):
            return current.pk
        return current.isoformat() if hasattr(current, "isoformat") else current

    return {"old": value(before), "new": value(after)}


# --- التسجيل وإصدار الرقم ---

def _clean_manual(number):
    number = (number or "").strip()
    if not 1 <= len(number) <= MAX_NUMBER_LENGTH or any(ord(char) < 32 or ord(char) == 127 for char in number):
        raise ValidationError({"manual_number": "رقم يدوي غير صالح: حتى 64 حرفاً بلا رموز تحكم."})
    return number


def register_letter(*, actor, letter, request=None, manual_number=None, registered_on=None, confirm_duplicate=False):
    with deciding_block(actor, request):
        locked = lock_visible(actor, letter.pk)
        if locked.state != ArchiveLetter.State.DRAFT:
            _require(actor, codes.VIEW_LETTER, locked)
            return locked
        _require(actor, REGISTER_CODES[locked.direction], locked)
        _validate(locked)
        from . import chain

        twins = chain.check_duplicate(actor, locked, confirmed=confirm_duplicate)
        if manual_number is not None:
            policy = numbering.current_policy(locked.direction, lock=True)
            if policy.entry_mode != NumberingPolicy.EntryMode.AUTO_OR_MANUAL:
                raise ValidationError({"manual_number": "سياسة الترقيم الحالية لا تسمح بالإدخال اليدوي."})
            _require(actor, codes.ENTER_MANUAL_NUMBER, locked)
            number = _clean_manual(manual_number)
            if ArchiveLetter.objects.filter(direction=locked.direction, registry_number=number).exists():
                raise DuplicateRegistryNumber()
            locked.registry_number, locked.manual_number, locked.numbering_policy = number, True, None
        else:
            number, policy = numbering.issue(locked.direction, registered_on=registered_on,
                                             letter_date=locked.letter_date)
            locked.registry_number, locked.manual_number, locked.numbering_policy = number, False, policy
        locked.state = ArchiveLetter.State.REGISTERED
        locked.registered_by, locked.registered_at = actor, timezone.now()
        if locked.direction == Direction.INCOMING:
            locked.tracking = "NEW"
            if locked.due_date is None:
                from .deadlines import default_due

                locked.due_date = default_due(locked)
        try:
            with transaction.atomic():
                locked.save(update_fields=["registry_number", "manual_number", "numbering_policy", "state",
                                           "registered_by", "registered_at", "tracking", "due_date", "updated_at"])
        except IntegrityError as error:
            raise DuplicateRegistryNumber() from error
        _event(locked, ArchiveEvent.Kind.REGISTERED, actor, registry_number=number, manual=locked.manual_number)
        chain.note_duplicate(locked, actor, twins)
        search.refresh(locked)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request, changes={
            "event": "letter_registered", "registry_number": number, "manual": locked.manual_number,
            "policy_version": locked.numbering_policy.version if locked.numbering_policy else None,
        })
    return locked


# --- معاينة الرقم التالي ---

def preview_number(*, actor, direction, owning_unit=None, letter_date=None, request=None):
    if direction not in REGISTER_CODES:
        raise ValidationError({"direction": "اتجاه غير معروف."})
    code = REGISTER_CODES[direction]
    with deciding_block(actor, request):
        decision = engine.authorize(actor, code, owning_unit, lock=True)
        if not decision:
            raise Refusal(decision, owning_unit)
    return numbering.preview(direction, letter_date=letter_date)
