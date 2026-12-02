"""إدارة أنواع الطلبات: الطريق الوحيد للإضافة والتعديل، تمرّ به الـ API ولوحة Django معاً.

- المدير العام الفعّال يدير كل شيء؛ غيره يحتاج requests.manage_requesttype، ولا يغطي النوع إلا نطاق «عام».
- الرمز يُحدَّد مرة واحدة؛ لا حذف (الطلبات مربوطة بالنوع)، والتعطيل بديله.
- المسار يجب أن يكون تعريفاً موجوداً لموضوع الطلبات: فعّالاً، أو مسودة (يُقبل مع تحذير «غير منشور»؛
  التقديم نفسه لا يقبل إلا التعريف الفعّال، في services._definition).
"""

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied, ValidationError
from django.core.validators import validate_slug
from django.db import transaction
from django.utils.translation import gettext_lazy as _

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.accounts.models import UserType
from apps.authorization import engine
from apps.organisation.models import OrganisationUnit
from apps.workflow.models import DefinitionStatus, WorkflowDefinition

from .models import RequestType
from .workflow_subject import REQUEST

MANAGE = "requests.manage_requesttype"
FIELDS = ("name_en", "name_ar", "workflow_code", "is_active", "include_descendants", "asks_for_items")
# جمهور النوع (أنواع الحسابات، الوحدات): قوائم معرّفات؛ الفارغة = بلا قيد.
AUDIENCE = {"allowed_user_types": UserType, "allowed_units": OrganisationUnit}
ACTIVE, DRAFT = "ACTIVE", "DRAFT"
NAME_MAX = RequestType._meta.get_field("name_en").max_length


def _superuser(actor):
    return bool(actor is not None and getattr(actor, "pk", None) is not None
                and get_user_model().objects.filter(pk=actor.pk, is_active=True, is_superuser=True).exists())


def require_manager(actor, target=None, request=None):
    """المدير العام يمرّ؛ غيره يُقرَّر بالمحرك، ويُسجَّل رفضه (AUTHZ_DECISION) قبل أي كتابة."""
    if actor is None or not getattr(actor, "is_authenticated", False):
        raise PermissionDenied(engine.DENIED_MESSAGE)
    if _superuser(actor):
        return
    engine.require(actor, MANAGE, target if target is not None else RequestType(), request=request)


def workflow_state(code):
    """حالة المسار لهذا الرمز في موضوع الطلبات: ACTIVE، أو DRAFT (مسودة فقط)، أو None (لا يوجد صالح)."""
    statuses = set(WorkflowDefinition.objects.filter(code=code, subject_type=REQUEST.key).values_list("status", flat=True))
    if DefinitionStatus.ACTIVE in statuses:
        return ACTIVE
    if DefinitionStatus.DRAFT in statuses:
        return DRAFT
    return None


def workflow_choices():
    """رموز تعريفات موضوع الطلبات القابلة للاختيار، بحالتها."""
    codes = WorkflowDefinition.objects.filter(subject_type=REQUEST.key).values_list("code", flat=True).distinct().order_by("code")
    rows = [{"code": code, "state": workflow_state(code)} for code in codes]
    return [row for row in rows if row["state"] is not None]


def _clean(values, *, check_workflow=True):
    errors = {}
    cleaned = {}
    name_en = str(values.get("name_en") or "").strip()
    if not name_en:
        errors["name_en"] = [_("An English name is required.")]
    elif len(name_en) > NAME_MAX:
        errors["name_en"] = [_("At most %(max)d characters.") % {"max": NAME_MAX}]
    cleaned["name_en"] = name_en
    name_ar = str(values.get("name_ar") or "").strip()
    if len(name_ar) > NAME_MAX:
        errors["name_ar"] = [_("At most %(max)d characters.") % {"max": NAME_MAX}]
    cleaned["name_ar"] = name_ar or None
    workflow_code = str(values.get("workflow_code") or "").strip()
    if not workflow_code:
        errors["workflow_code"] = [_("Choose the workflow this type goes through.")]
    elif check_workflow and workflow_state(workflow_code) is None:
        errors["workflow_code"] = [_("No active or draft workflow for administrative requests has this code.")]
    cleaned["workflow_code"] = workflow_code
    cleaned["is_active"] = bool(values.get("is_active", True))
    cleaned["include_descendants"] = bool(values.get("include_descendants", False))
    cleaned["asks_for_items"] = bool(values.get("asks_for_items", False))
    if errors:
        raise ValidationError(errors)
    return cleaned


def _clean_code(code):
    code = str(code or "").strip()
    if not code:
        raise ValidationError({"code": [_("A code is required.")]})
    try:
        validate_slug(code)
    except ValidationError:
        raise ValidationError({"code": [_("Lower-case English letters, digits, hyphens and underscores only.")]}) from None
    if len(code) > RequestType._meta.get_field("code").max_length:
        raise ValidationError({"code": [_("The code is too long.")]})
    if RequestType.objects.filter(code=code).exists():
        raise ValidationError({"code": [_("A request type with this code already exists.")]})
    return code


def validate_values(values, *, instance=None):
    """التحقق المشترك (للـ API ولنموذج لوحة Django). يعيد القيم النظيفة أو يرفع ValidationError بأسماء الحقول."""
    errors = {}
    cleaned = {}
    if instance is None:
        try:
            cleaned["code"] = _clean_code(values.get("code"))
        except ValidationError as error:
            errors.update(error.message_dict)
    elif "code" in values and values["code"] not in (None, instance.code):
        errors["code"] = [_("A request type's code cannot be changed.")]
    merged = {name: getattr(instance, name) for name in FIELDS} if instance is not None else {}
    merged.update({name: values[name] for name in FIELDS if name in values})
    try:
        # مسار لم يتغير لا يُعاد فحصه: تعديل الاسم لا يتعطّل لأن تعريفه أُرشف لاحقاً (التقديم يرفضه على أي حال).
        unchanged = instance is not None and merged.get("workflow_code") == instance.workflow_code
        cleaned.update(_clean(merged, check_workflow=not unchanged))
    except ValidationError as error:
        errors.update(error.message_dict)
    for name, model in AUDIENCE.items():
        if name not in values or values[name] is None:
            continue
        ids = sorted({int(pk) for pk in values[name]})
        if model.objects.filter(pk__in=ids).count() != len(ids):
            errors[name] = [_("Some of the chosen entries do not exist.")]
        cleaned[name] = ids
    if errors:
        raise ValidationError(errors)
    return cleaned


def _audience(row):
    return {name: sorted(getattr(row, name).values_list("pk", flat=True)) for name in AUDIENCE}


def create_request_type(*, actor, values, request=None):
    require_manager(actor, request=request)
    with transaction.atomic():
        cleaned = validate_values(values)
        audience = {name: cleaned.pop(name) for name in AUDIENCE if name in cleaned}
        row = RequestType(**cleaned)
        row.full_clean()
        row.save()
        for name, ids in audience.items():
            getattr(row, name).set(ids)
        record_event(AuditLog.Action.CREATE, actor=actor, target=row, request=request,
                     changes={**{name: getattr(row, name) for name in ("code", *FIELDS)}, **_audience(row)})
    return row


def update_request_type(*, actor, request_type, values, request=None):
    require_manager(actor, request_type, request=request)
    with transaction.atomic():
        row = RequestType.objects.select_for_update().get(pk=request_type.pk)
        cleaned = validate_values(values, instance=row)
        changes = {name: {"old": getattr(row, name), "new": cleaned[name]}
                   for name in FIELDS if getattr(row, name) != cleaned[name]}
        before = _audience(row)
        audience = {name: cleaned[name] for name in AUDIENCE if name in cleaned and cleaned[name] != before[name]}
        if changes:
            for name in changes:
                setattr(row, name, cleaned[name])
            row.full_clean()
            row.save(update_fields=[*changes, "updated_at"])
        for name, ids in audience.items():
            getattr(row, name).set(ids)
            changes[name] = {"old": before[name], "new": ids}
        if changes:
            record_event(AuditLog.Action.UPDATE, actor=actor, target=row, request=request, changes=changes)
    return row
