"""من يعدّل ماذا في الملف الشخصي — كل السيناريوهات بالصلاحيات والسياسة، لا بالكود:

1. الموظف وملفه: لكل قسم سياسة تديرها الإدارة من الواجهة (SectionPolicy):
   مخفي / يرى فقط / يعدّل بموافقة الموارد البشرية / يعدّل مباشرة. فتكون «الكل يعدّل» أو «حقول محددة» أو «الصلاحية يمنا فقط».
2. الموارد البشرية: hr.change_personal_record تعدّل الأقسام كلها، أو رمز قسم بعينه (hr.change_<قسم>) لقسم واحد،
   وكلٌّ بنطاقه (وحدة، فرع، عام) عبر المحرك.
3. الموافقة: hr.approve_personal_record، ولا يوافق أحد على طلب طلبه بنفسه.
"""

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied, ValidationError
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.profile.models import ADDRESS_FIELDS, PROFILE_FIELDS

from . import access, codes
from .models import BIRTH_FIELDS, EMPLOYMENT_FIELDS, HEALTH_FIELDS, MOTHER_FIELDS, NAME_FIELDS, SectionPolicy

Mode = SectionPolicy.Mode

# القسم: (نوعه، حقوله، السياسة الافتراضية ما لم تُغيَّر). الافتراضي يطابق سلوك النظام قبل السياسة.
SECTIONS = {
    "names": ("record", NAME_FIELDS, Mode.VIEW),
    "mother": ("record", MOTHER_FIELDS, Mode.VIEW),
    "birth": ("record", BIRTH_FIELDS, Mode.VIEW),
    "health": ("record", HEALTH_FIELDS, Mode.VIEW),
    "employment": ("record", EMPLOYMENT_FIELDS, Mode.VIEW),
    "personal": ("profile", PROFILE_FIELDS, Mode.DIRECT),
    "address": ("address", ADDRESS_FIELDS, Mode.DIRECT),
    # البريد ورقم الهاتف: وسيلتا تواصل ودخول، فالافتراضي «يرى فقط» حتى تقرر الإدارة غير ذلك
    "contact": ("contact", ("email", "phone"), Mode.VIEW),
    "emergency": ("items", (), Mode.DIRECT),
    "qualifications": ("items", (), Mode.VIEW),
    "documents": ("items", (), Mode.VIEW),
    "teaching": ("items", (), Mode.VIEW),
    "research": ("items", (), Mode.VIEW),
    "training": ("items", (), Mode.VIEW),
    "supervision": ("items", (), Mode.VIEW),
}
# الأقسام ذات العناصر المتعددة لا تُطلب طلباً حقلاً بحقل؛ الوثيقة التي يرفعها الموظف تبقى «بانتظار التوثيق» على أي حال.
ITEM_MODES = (Mode.HIDDEN, Mode.VIEW, Mode.DIRECT)
MANAGE_POLICY = "hr.manage_profile_policy"


def section_code(section):
    return f"hr.change_{section}"


def section_of(field, kind="record"):
    for key, (section_kind, fields, _default) in SECTIONS.items():
        if section_kind == kind and field in fields:
            return key
    return None


RANK = {Mode.HIDDEN: 0, Mode.VIEW: 1, Mode.REQUEST: 2, Mode.DIRECT: 3}


def _units_of(user):
    """وحدات الموظف الفعّالة اليوم، وكل ما فوقها (لقواعد «الوحدة وما تحتها»)."""
    from .access import _memberships_in_force
    from apps.organisation.models import OrganisationUnit

    own = set(_memberships_in_force().filter(profile__user_id=user.pk).values_list("organisation_unit_id", flat=True))
    above = set()
    parents = dict(OrganisationUnit.objects.values_list("pk", "parent_id"))
    for unit in own:
        current = parents.get(unit)
        while current is not None and current not in above:
            above.add(current)
            current = parents.get(current)
    return own, above


def _rows(user):
    """قواعد الكلية، ثم قواعد الوحدات التي تخص هذا الموظف (وحدته، أو وحدة فوقها شملت ما تحتها)."""
    college = {key: value for key, value in SectionPolicy.objects.filter(organisation_unit__isnull=True, user__isnull=True)
               .values_list("section", "self_mode")}
    if user is None:
        return college, {}, {}
    own, above = _units_of(user)
    unit_rows = {}
    for key, value, unit, children in SectionPolicy.objects.filter(organisation_unit__isnull=False).values_list(
            "section", "self_mode", "organisation_unit_id", "include_children"):
        if unit in own or (children and unit in above):
            # موظف في أكثر من وحدة لها قاعدة: الأوسع منها هو الذي يسري.
            if key not in unit_rows or RANK[value] > RANK[unit_rows[key]]:
                unit_rows[key] = value
    # قاعدة الموظف نفسه (منح فردي) تتقدّم على وحدته وعلى الكلية.
    person_rows = dict(SectionPolicy.objects.filter(user_id=user.pk).values_list("section", "self_mode"))
    return college, unit_rows, person_rows


def snapshot(user=None):
    """(خيار كل قسم، واستثناءات الحقول) كما تسري على هذا الموظف: قاعدة وحدته إن وُجدت، وإلا قاعدة الكلية، وإلا الافتراضي."""
    college, unit_rows, person_rows = _rows(user)
    merged = {**college, **unit_rows, **person_rows}
    sections = {key: merged.get(key, default) for key, (_kind, _fields, default) in SECTIONS.items()}
    fields = {key[len(FIELD_PREFIX):]: value for key, value in merged.items() if key.startswith(FIELD_PREFIX)}
    return sections, fields


def modes(user=None):
    return snapshot(user)[0]


def mode(section, user=None):
    return modes(user)[section]


# --- استثناء حقل داخل قسم: يُخزَّن بمفتاح field:<قسم>.<حقل>، وغيابه = خيار القسم ---

FIELD_PREFIX = "field:"


def _field_key(section, field):
    return f"{FIELD_PREFIX}{section}.{field}"


def overrides(user=None):
    return snapshot(user)[1]


def field_mode(section, field, cache=None):
    """خيار الحقل: استثناؤه إن وُجد، وإلا خيار قسمه."""
    sections, fields = cache if cache is not None else snapshot()
    return fields.get(f"{section}.{field}", sections[section])


def stored(unit=None, user=None):
    """ما خُزّن صراحةً لنطاق واحد (الكلية أو وحدة أو موظف)، بلا وراثة — لشاشة الإدارة."""
    rows = SectionPolicy.objects.filter(organisation_unit=unit, user=user).values_list("section", "self_mode", "include_children")
    return {key: value for key, value, _children in rows}, next((children for _k, _v, children in rows), True)


def field_labels(section):
    from apps.profile.models import Profile, ProfileAddress

    from .models import PersonalRecord

    kind, fields, _default = SECTIONS[section]
    if kind == "contact":
        from apps.profile.contact import LABELS
        return [(field, LABELS[field]) for field in fields]
    model = {"record": PersonalRecord, "profile": Profile, "address": ProfileAddress}[kind]
    return [(field, str(model._meta.get_field(field).verbose_name)) for field in fields]


# --- الموارد البشرية: الصلاحية العامة أو صلاحية القسم، بنطاقها ---

def hr_can(actor, user, section):
    return access.may(actor, codes.CHANGE_RECORD, user) or access.may(actor, section_code(section), user)


def hr_sections(actor, user):
    return {key: hr_can(actor, user, key) for key in SECTIONS}


def require_edit(actor, user, section):
    """الموظف على ملفه حسب السياسة (direct فقط للعناصر)، وغيره بصلاحية الموارد البشرية."""
    if actor.pk == user.pk:
        if mode(section, user) != Mode.DIRECT:
            raise PermissionDenied("هذا القسم لا يعدّله الموظف بنفسه حسب سياسة الملف.")
        return
    if not hr_can(actor, user, section):
        raise PermissionDenied("ليس لديك صلاحية تعديل هذا القسم من الملف.")


def require_view(actor, user, section):
    if actor.pk == user.pk and mode(section, user) == Mode.HIDDEN:
        raise PermissionDenied("هذا القسم غير متاح لك.")


# --- إدارة السياسة: المدير العام أو من يملك hr.manage_profile_policy بنطاق عام ---

def can_manage(actor):
    from apps.authorization import engine

    if get_user_model().objects.filter(pk=actor.pk, is_active=True, is_superuser=True).exists():
        return True
    return engine.authorize(actor, MANAGE_POLICY).allowed


def set_modes(*, actor, values, unit=None, include_children=True, request=None, user=None):
    """يحفظ قواعد نطاق واحد: الكلية (unit=None) أو وحدة بعينها (وما تحتها إن include_children).
    القيمة «inherit» تحذف قاعدة النطاق فيعود القسم/الحقل لما فوقه (الكلية، أو الافتراضي)."""
    from apps.organisation.models import OrganisationUnit

    if not can_manage(actor):
        raise PermissionDenied("تغيير سياسة الملف يحتاج صلاحية إدارة سياسة الملف.")
    if unit is not None and not OrganisationUnit.objects.filter(pk=getattr(unit, "pk", unit)).exists():
        raise ValidationError({"unit": "وحدة غير موجودة."})
    if unit is not None and user is not None:
        raise ValidationError({"user": "القاعدة إما لوحدة أو لموظف، لا للاثنين."})
    user_id = getattr(user, "pk", user)
    if user_id is not None:
        from .services import staff
        if not staff().filter(pk=user_id).exists():
            raise ValidationError({"user": "لا يوجد موظف أو تدريسي بهذا المعرّف."})
    errors, wanted = {}, {}
    for key, value in values.items():
        if key.startswith(FIELD_PREFIX):
            section, _dot, field = key[len(FIELD_PREFIX):].partition(".")
            if section not in SECTIONS or SECTIONS[section][0] == "items" or field not in SECTIONS[section][1]:
                errors[key] = "حقل غير معروف."
                continue
        elif key not in SECTIONS:
            errors[key] = "قسم غير معروف."
            continue
        else:
            section = key
        if value != "inherit" and value not in Mode.values:
            errors[key] = "خيار غير معروف."
        elif value == "inherit" and unit is None and user_id is None and not key.startswith(FIELD_PREFIX):
            errors[key] = "قسم الكلية لا يرث من شيء؛ اختر خياراً."
        elif not key.startswith(FIELD_PREFIX) and SECTIONS[section][0] == "items" and value not in (*ITEM_MODES, "inherit"):
            errors[key] = "هذا القسم يقبل: مخفي، يرى فقط، يعدّل مباشرة."
        else:
            wanted[key] = value
    if errors:
        raise ValidationError(errors)
    unit_id = getattr(unit, "pk", unit)
    # منح فردي: ما كان يستطيعه الموظف قبل الحفظ، لنبلّغه بما انفتح له فعلاً بعده
    person = get_user_model().objects.filter(pk=user_id).first() if user_id is not None else None
    was = snapshot(person) if person is not None else None
    with transaction.atomic():
        before, old_children = stored(unit_id, user_id)
        defaults = {key: default for key, (_k, _f, default) in SECTIONS.items()} if unit_id is None and user_id is None else {}
        for key, value in wanted.items():
            old = before.get(key, defaults.get(key, "inherit"))
            if value == "inherit":
                SectionPolicy.objects.filter(section=key, organisation_unit_id=unit_id, user_id=user_id).delete()
            elif old != value or (unit_id is not None and old_children != include_children):
                SectionPolicy.objects.update_or_create(section=key, organisation_unit_id=unit_id, user_id=user_id, defaults={
                    "self_mode": value, "updated_by": actor, "include_children": include_children})
            if old != value:
                record_event(AuditLog.Action.UPDATE, actor=actor, target=actor, request=request,
                             changes={"event": "profile_policy_changed", "unit": unit_id, "user": user_id,
                                      "key": key, "old": old, "new": value})
        if unit_id is not None and old_children != include_children:
            SectionPolicy.objects.filter(organisation_unit_id=unit_id).update(include_children=include_children)
            record_event(AuditLog.Action.UPDATE, actor=actor, target=actor, request=request,
                         changes={"event": "profile_policy_changed", "unit": unit_id, "include_children": include_children})
        if person is not None:
            from . import notify

            notify.edit_opened(person, opened_for(wanted, was, snapshot(person)), actor)
    return stored(unit_id, user_id)


OPEN = (Mode.REQUEST, Mode.DIRECT)


def _effective(key, cache):
    """خيار المفتاح (قسم، أو field:<قسم>.<حقل>) كما يسري فعلاً على الموظف."""
    if key.startswith(FIELD_PREFIX):
        section, _dot, field = key[len(FIELD_PREFIX):].partition(".")
        return field_mode(section, field, cache)
    return cache[0][key]


def opened_for(keys, was, now):
    """[(المفتاح، الخيار الجديد)] لما صار الموظف يعدّله (مباشرة أو بموافقة) بخيار غير الذي كان له قبل:
    انفتح له من جديد، أو صار مباشرة بعد أن كان بموافقة (أو العكس)."""
    return [(key, _effective(key, now)) for key in keys
            if _effective(key, now) in OPEN and _effective(key, now) != _effective(key, was)]
