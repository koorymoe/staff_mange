"""الطلبات الإدارية فوق محرك workflow: لا حالة ولا سجل هنا، ولا صلاحية تُمنح.

- الوحدة: من وحدات انتماءات المقدّم الفعّالة اليوم فقط (تقيّد الاختيار ولا تمنح شيئاً).
- لا طلب بلا مسار صالح: نوع فعّال، تعريف مسار فعّال، ورئيس فعّال واحد للوحدة له شاغل الآن.
- التقديم ذرّي: الطلب، بدء المعاملة، والتقديم معاً أو لا شيء.
"""

from decimal import Decimal, InvalidOperation

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import transaction
from django.db.models import Q
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.accounts.models import UserTypeAssignment
from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.organisation.models import OrganisationUnit, UnitMembership
from apps.organisation.services import seat_holders
from apps.workflow import seats
from apps.workflow.codes import START
from apps.workflow.models import (
    AssignmentStrategy,
    DefinitionStatus,
    InstanceStatus,
    StepType,
    TaskStatus,
    TransitionAction,
    WorkflowDefinition,
    WorkflowInstance,
    WorkflowTransition,
)
from apps.workflow.services.runtime import start_workflow, take_action, withdraw_instance

from .models import AdministrativeRequest
from .workflow_subject import REQUEST

MAX_TITLE = 200
NO_HOLDER = _("The head of this unit's position is vacant; nobody can handle the request now.")
OWN_SEAT = _("You head this unit, so you would handle your own request. Choose another of your units.")


def _profile(actor):
    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    if profile is None:
        raise PermissionDenied(_("This account has no profile."))
    return profile


def allowed_units(actor, request_type=None):
    """وحدات انتماءات الحساب الفعّالة اليوم، الفعّالة في نسخة الهيكل الفعّالة؛ ومع نوعٍ: ما يقبله جمهوره فقط."""
    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    if profile is None:
        return OrganisationUnit.objects.none()
    today = timezone.localdate()
    members = UnitMembership.objects.filter(
        Q(end_date__isnull=True) | Q(end_date__gte=today), profile=profile, is_active=True, start_date__lte=today,
    ).values("organisation_unit_id")
    units = OrganisationUnit.objects.filter(pk__in=members, is_active=True, structure_version__is_active=True).order_by("sort_order", "pk")
    if request_type is not None:
        units = units.filter(pk__in=[unit.pk for unit in units if _unit_admitted(request_type, unit)])
    return units


def _text(title, body):
    title, body = (title or "").strip(), (body or "").strip()
    errors = {}
    if not title:
        errors["title"] = _("A title is required.")
    elif len(title) > MAX_TITLE:
        errors["title"] = _("A title is at most %(max)d characters.") % {"max": MAX_TITLE}
    if not body:
        errors["body"] = _("The request's text is required.")
    if errors:
        raise ValidationError(errors)
    return title, body


def _definition(request_type):
    definition = WorkflowDefinition.objects.filter(
        code=request_type.workflow_code, subject_type=REQUEST.key, status=DefinitionStatus.ACTIVE,
    ).first()
    if definition is None:
        raise ValidationError({"request_type": _("This request type has no active workflow.")})
    return definition


def _escalates(definition):
    """هل خطوة المراجعة الأولى (بعد «تقديم» من البداية) رئيسُ الوحدة مع التصعيد عند كون المقدّم هو الرئيس؟"""
    target = WorkflowTransition.objects.filter(
        definition=definition, from_step__step_type=StepType.START, action=TransitionAction.SUBMIT,
    ).select_related("to_step").first()
    step = target.to_step if target else None
    return bool(step and step.assignment_strategy == AssignmentStrategy.SUBJECT_UNIT_HEAD and step.escalate_own)


def _require_handler(unit, profile, *, escalate=False):
    """للطلب رئيس واحد له شاغل الآن، وليس المقدّم نفسه: لا يعالج أحد طلبه بنفسه.

    المقعد هو ما ستفتحه المعاملة فعلاً (seats.head_seat، أو escalated_head_seat حين يصعد المسار). يُرفض المقدّم إن كان
    على المقعد (seats.occupies: الشاغل الفعلي، أو أصيلاً معلّقاً بوكالة)."""
    seat = seats.escalated_head_seat(unit, profile.pk) if escalate else seats.head_seat(unit)
    if seat.problem:
        raise ValidationError({"organisation_unit": seats.MESSAGES[seat.problem]})
    if not seat_holders(seat.position, seat.unit):
        raise ValidationError({"organisation_unit": NO_HOLDER})
    if seats.occupies(profile.pk, seat.position, seat.unit):
        raise ValidationError({"organisation_unit": OWN_SEAT})


def _account_types(actor):
    return set(UserTypeAssignment.objects.filter(user_id=getattr(actor, "pk", None)).values_list("user_type_id", flat=True))


def _unit_admitted(request_type, unit):
    """الوحدة ضمن جمهور النوع: لا قيد، أو هي من الوحدات المسموحة، أو تحت إحداها حين يشمل النوع ما تحتها."""
    allowed = set(request_type.allowed_units.values_list("pk", flat=True))
    if not allowed:
        return True
    current = unit
    while current is not None:
        if current.pk in allowed:
            return True
        if not request_type.include_descendants:
            return False
        current = current.parent
    return False


def type_admits(request_type, actor):
    """نوع حساب المقدّم ضمن جمهور النوع (الفارغ = الجميع)."""
    allowed = set(request_type.allowed_user_types.values_list("pk", flat=True))
    return not allowed or bool(allowed & _account_types(actor))


def audience_problem(request_type, actor, unit):
    if not type_admits(request_type, actor):
        return {"request_type": _("This request type is not open to your account type.")}
    if unit is not None and not _unit_admitted(request_type, unit):
        return {"organisation_unit": _("This request type cannot be submitted to this unit.")}
    return None


def _submit(instance, actor, request):
    """ينفّذ «تقديم» على مهمة البداية المفتوحة، ثم يتأكد أن ما فُتح بعدها ليس معلّقاً؛ وإلا فشل (فتتراجع المعاملة)."""
    task = instance.tasks.filter(status=TaskStatus.OPEN, step__step_type=StepType.START).first()
    if task is None:
        raise ValidationError(_("This request is not waiting for its requester."), code="not_with_requester")
    take_action(task=task, action=TransitionAction.SUBMIT, actor=actor, request=request)
    blocked = instance.tasks.filter(status=TaskStatus.BLOCKED).first()
    if blocked is not None:
        raise ValidationError(seats.MESSAGES.get(blocked.blocked_reason, _("The next step cannot be opened.")), code="blocked")


def can_resubmit(request_row, instance, actor):
    """ما يقبله resubmit_request من جهة الحالة: الطلب أُعيد إلى صاحبه (الواجهة فقط؛ الخادم يعيد الفحص كاملاً)."""
    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    return bool(profile is not None and request_row.requester_id == profile.pk and instance is not None
                and instance.status == InstanceStatus.ACTIVE
                and instance.tasks.filter(status=TaskStatus.OPEN, step__step_type=StepType.START, assignee=profile).exists())


def submittable_types(actor=None):
    """الأنواع الفعّالة التي مسارها منشور، ومع حسابٍ: ما يقبله جمهورها (نوع الحساب، ووحدة واحدة على الأقل من وحداته)."""
    from .models import RequestType

    published = WorkflowDefinition.objects.filter(subject_type=REQUEST.key, status=DefinitionStatus.ACTIVE).values("code")
    kinds = RequestType.objects.filter(is_active=True, workflow_code__in=published).order_by("name_en", "pk")
    if actor is None:
        return kinds
    units = list(allowed_units(actor))
    return [kind for kind in kinds.prefetch_related("allowed_user_types", "allowed_units")
            if type_admits(kind, actor) and any(_unit_admitted(kind, unit) for unit in units)]


def instance_of(request_row):
    return WorkflowInstance.objects.filter(subject_type=REQUEST.key, subject_id=request_row.pk).order_by("-started_at", "-pk").first()


MAX_ITEMS = 50
MAX_QUANTITY = Decimal("10000")


def _items(request_type, rows):
    """تُتحقَّق المواد وتُحفظ بأسمائها ورموزها وقت التقديم، فلا يتغيّر الطلب إن تغيّر الكتالوج بعده."""
    rows = list(rows or [])
    if not request_type.asks_for_items:
        if rows:
            raise ValidationError({"items": _("This request type does not take materials.")})
        return []
    if not rows:
        raise ValidationError({"items": _("Choose at least one material.")})
    if len(rows) > MAX_ITEMS:
        raise ValidationError({"items": _("Too many materials in one request.")})
    from apps.inventory.models import Item

    wanted = {}
    for row in rows:
        try:
            item_id, quantity = int(row["item"]), Decimal(str(row["quantity"]))
        except (KeyError, TypeError, ValueError, InvalidOperation):
            raise ValidationError({"items": _("Each material needs an item and a quantity.")})
        if not quantity.is_finite() or quantity <= 0 or quantity > MAX_QUANTITY:
            raise ValidationError({"items": _("Each quantity must be more than zero.")})
        if item_id in wanted:
            raise ValidationError({"items": _("A material is listed twice.")})
        wanted[item_id] = quantity
    found = Item.objects.filter(pk__in=wanted, is_active=True).in_bulk()
    if len(found) != len(wanted):
        raise ValidationError({"items": _("A chosen material is not available.")})
    return [{"item": pk, "code": found[pk].code, "name": found[pk].name_ar, "quantity": str(quantity.normalize())}
            for pk, quantity in wanted.items()]


def submit_request(*, actor, organisation_unit, request_type, title, body, previous=None, items=None, request=None):
    profile = _profile(actor)
    title, body = _text(title, body)
    if request_type is None or not request_type.is_active:
        raise ValidationError({"request_type": _("This request type is not available.")})
    items = _items(request_type, items)
    if organisation_unit is None or not allowed_units(actor).filter(pk=organisation_unit.pk).exists():
        raise ValidationError({"organisation_unit": _("Choose one of the units you belong to now.")})
    if previous is not None and previous.requester_id != profile.pk:
        raise ValidationError({"previous": _("A request can only follow one of your own.")})
    problem = audience_problem(request_type, actor, organisation_unit)
    if problem:
        raise ValidationError(problem)
    definition = _definition(request_type)
    _require_handler(organisation_unit, profile, escalate=_escalates(definition))
    # يُقرَّر حق البدء قبل الكتابة، فيُحفظ سجل الرفض (داخل معاملة تتراجع كان سيضيع معها).
    probe = WorkflowInstance(definition=definition, workflow_code=definition.code, subject_type=REQUEST.key,
                             subject_owner_id=profile.pk, started_by=actor)
    engine.require(actor, START, probe, request=request)

    with transaction.atomic():
        row = AdministrativeRequest.objects.create(
            requester=profile, organisation_unit=organisation_unit, request_type=request_type,
            title=title, body=body, previous=previous, items=items,
        )
        record_event(AuditLog.Action.CREATE, actor=actor, target=row, request=request, changes={
            "organisation_unit": organisation_unit.pk, "request_type": request_type.code, "previous": getattr(previous, "pk", None),
            "items": items,
        })
        instance = start_workflow(definition=definition, subject_id=row.pk, actor=actor, request=request)
        _submit(instance, actor, request)
    return row, instance


def resubmit_request(*, actor, request_row, title=None, body=None, request=None):
    """بعد الإرجاع: يعدّل المقدّم طلبه (إن شاء) ويعيد تقديمه. السجل السابق يبقى كما هو."""
    profile = _profile(actor)
    with transaction.atomic():
        row = AdministrativeRequest.objects.select_for_update().get(pk=request_row.pk)
        if row.requester_id != profile.pk:
            raise PermissionDenied(_("Only the requester can resubmit this request."))
        instance = instance_of(row)
        if instance is None or instance.status != InstanceStatus.ACTIVE:
            raise ValidationError(_("This request is not waiting for changes."), code="not_with_requester")
        if not instance.tasks.filter(status=TaskStatus.OPEN, step__step_type=StepType.START, assignee=profile).exists():
            raise ValidationError(_("This request is not waiting for changes."), code="not_with_requester")
        # المقعد يُحسب من جديد عند إعادة التقديم: قد يكون المقدّم قد صار رئيس الوحدة منذ التقديم الأول.
        _require_handler(row.organisation_unit, profile, escalate=_escalates(instance.definition))
        new_title, new_body = _text(row.title if title is None else title, row.body if body is None else body)
        changes = {name: {"old": old, "new": new} for name, old, new in (("title", row.title, new_title), ("body", row.body, new_body)) if old != new}
        if changes:
            row.title, row.body = new_title, new_body
            row.save(update_fields=["title", "body", "updated_at"])
            record_event(AuditLog.Action.UPDATE, actor=actor, target=row, request=request, changes=changes)
        _submit(instance, actor, request)
    return row, instance


def withdraw_request(*, actor, request_row, reason="", request=None):
    """سحب المقدّم طلبه قبل أن يعمل عليه أحد غيره (القاعدة والقفل في withdraw_instance)."""
    instance = instance_of(request_row)
    if instance is None or instance.status != InstanceStatus.ACTIVE:
        raise ValidationError(_("This request has already finished."), code="finished")
    return withdraw_instance(instance=instance, actor=actor, reason=reason, request=request)
