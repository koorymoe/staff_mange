from contextlib import contextmanager
from contextvars import ContextVar

from django.core.exceptions import ValidationError
from django.db import transaction
from django.db.models import Max
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine

from . import codes, routing
from .models import Correspondence, CorrespondenceRouteStep

Status = Correspondence.Status
Action = CorrespondenceRouteStep.Action
NOT_POSITION_HOLDER = "NOT_POSITION_HOLDER"

MESSAGES = {
    "same_position": _("A letter cannot be sent to the position it is sent from."),
    "inactive_type": _("This correspondence type is inactive."),
    "already_delivered": _("The letter has already reached its target."),
    "invalid_state": _("The letter is not in a state that allows this action."),
    "reason_required": _("A reason is required to return a letter."),
}


def _refuse(code):
    raise ValidationError(MESSAGES[code], code=code)


class _Refusal(Exception):
    def __init__(self, decision, resource):
        super().__init__(decision.reason)
        self.decision, self.resource = decision, resource


_deciding = ContextVar("correspondence_deciding", default=False)


@contextmanager
def deciding_block(actor, request):
    if _deciding.get():
        with transaction.atomic():
            yield
        return
    token = _deciding.set(True)
    try:
        with transaction.atomic():
            yield
    except _Refusal as refusal:
        resource = refusal.resource if getattr(refusal.resource, "pk", None) else None
        engine.deny(actor, refusal.decision, resource=resource, request=request)
    finally:
        _deciding.reset(token)


def _authorize(actor, code, position, *, resource=None):
    decision = engine.authorize(actor, code, position, lock=True)
    if not decision:
        raise _Refusal(decision, resource or position)
    assignment = routing.held_assignment(actor, position)
    if assignment is None:
        raise _Refusal(engine.Decision(False, code, NOT_POSITION_HOLDER), resource or position)
    return assignment


def _lock(correspondence):
    return Correspondence.objects.select_for_update().get(pk=correspondence.pk)


def _expect(locked, *, recipient_id, allowed):
    if locked.current_recipient_position_id != recipient_id or locked.status not in allowed:
        _refuse("invalid_state")


def _append_step(correspondence, *, action, from_position, to_position, actor, from_assignment, to_assignment, note=""):
    last = correspondence.route_steps.aggregate(last=Max("sequence"))["last"] or 0
    step = CorrespondenceRouteStep(
        correspondence=correspondence, sequence=last + 1, action=action, from_position=from_position,
        to_position=to_position, actor=actor, from_assignment=from_assignment, to_assignment=to_assignment, note=note,
    )
    step.full_clean()
    step.save()
    return step


def _audit(audit_action, event, correspondence, step, *, actor, request):
    record_event(
        audit_action, actor=actor, target=correspondence, request=request,
        changes={"event": event, "step": step.sequence, "correspondence": correspondence.pk,
                 "from_position": step.from_position_id, "to_position": step.to_position_id},
    )


def inbox_positions(actor):
    return [position for position in routing.held_positions(actor) if engine.authorize(actor, codes.VIEW, position)]


def inbox(actor, queryset=None):
    if queryset is None:
        queryset = Correspondence.objects.all()
    return queryset.filter(current_recipient_position_id__in=[position.pk for position in inbox_positions(actor)])


def send_correspondence(*, actor, sender_position, target_position, subject, body, correspondence_type=None, request=None):
    sender_position = routing.fresh(sender_position)
    target_position = routing.fresh(target_position)
    if sender_position.pk == target_position.pk:
        _refuse("same_position")
    if correspondence_type is not None and not type(correspondence_type).objects.filter(pk=correspondence_type.pk, is_active=True).exists():
        _refuse("inactive_type")
    routing.check_position(sender_position)
    structure_version = sender_position.unit.structure_version
    routing.check_position(target_position, structure_version)

    with deciding_block(actor, request):
        from_assignment = _authorize(actor, codes.ADD, sender_position)
        recipient = routing.next_recipient(sender_position, target_position, structure_version)
        to_assignment = routing.position_holder(recipient)
        routing.position_holder(target_position)
        correspondence = Correspondence(
            subject=subject, body=body, correspondence_type=correspondence_type, sender_position=sender_position,
            requested_target_position=target_position, current_recipient_position=recipient,
            structure_version=structure_version,
            status=Status.DELIVERED if recipient.pk == target_position.pk else Status.IN_TRANSIT, created_by=actor,
        )
        correspondence.full_clean()
        correspondence.save()
        step = _append_step(correspondence, action=Action.SEND, from_position=sender_position, to_position=recipient,
                            actor=actor, from_assignment=from_assignment, to_assignment=to_assignment)
        _audit(AuditLog.Action.CREATE, "sent", correspondence, step, actor=actor, request=request)
    return correspondence


def forward_correspondence(*, actor, correspondence, note="", request=None):
    with deciding_block(actor, request):
        locked = _lock(correspondence)
        current = routing.fresh(correspondence.current_recipient_position)
        routing.check_position(current, locked.structure_version)
        from_assignment = _authorize(actor, codes.FORWARD, current, resource=locked)
        _expect(locked, recipient_id=current.pk, allowed={Status.IN_TRANSIT})
        target = routing.fresh(locked.requested_target_position)
        recipient = routing.next_recipient(current, target, locked.structure_version)
        if recipient is None:
            _refuse("already_delivered")
        to_assignment = routing.position_holder(recipient)
        step = _append_step(locked, action=Action.FORWARD, from_position=current, to_position=recipient, actor=actor,
                            from_assignment=from_assignment, to_assignment=to_assignment, note=note)
        locked.current_recipient_position = recipient
        locked.status = Status.DELIVERED if recipient.pk == target.pk else Status.IN_TRANSIT
        locked.save(update_fields=["current_recipient_position", "status", "updated_at"])
        _audit(AuditLog.Action.UPDATE, "forwarded", locked, step, actor=actor, request=request)
    return locked


def return_correspondence(*, actor, correspondence, note, request=None):
    if not (note or "").strip():
        _refuse("reason_required")
    with deciding_block(actor, request):
        locked = _lock(correspondence)
        current = routing.fresh(correspondence.current_recipient_position)
        routing.check_position(current, locked.structure_version)
        from_assignment = _authorize(actor, codes.RETURN, current, resource=locked)
        _expect(locked, recipient_id=current.pk, allowed={Status.IN_TRANSIT, Status.DELIVERED})
        steps = list(locked.route_steps.select_related("from_position", "to_position").order_by("sequence"))
        destination = routing.fresh(routing.return_destination(steps, current))
        routing.check_position(destination, locked.structure_version)
        to_assignment = routing.position_holder(destination)
        step = _append_step(locked, action=Action.RETURN, from_position=current, to_position=destination, actor=actor,
                            from_assignment=from_assignment, to_assignment=to_assignment, note=note)
        locked.current_recipient_position = destination
        locked.status = Status.RETURNED if destination.pk == locked.sender_position_id else Status.IN_TRANSIT
        locked.save(update_fields=["current_recipient_position", "status", "updated_at"])
        _audit(AuditLog.Action.UPDATE, "returned", locked, step, actor=actor, request=request)
    return locked


def close_correspondence(*, actor, correspondence, note="", request=None):
    with deciding_block(actor, request):
        locked = _lock(correspondence)
        current = routing.fresh(correspondence.current_recipient_position)
        routing.check_position(current, locked.structure_version)
        from_assignment = _authorize(actor, codes.CLOSE, current, resource=locked)
        _expect(locked, recipient_id=current.pk, allowed={Status.DELIVERED, Status.RETURNED})
        closing_position_id = locked.requested_target_position_id if locked.status == Status.DELIVERED else locked.sender_position_id
        if current.pk != closing_position_id:
            _refuse("invalid_state")
        step = _append_step(locked, action=Action.CLOSE, from_position=current, to_position=None, actor=actor,
                            from_assignment=from_assignment, to_assignment=None, note=note)
        locked.status = Status.CLOSED
        locked.closed_at = timezone.now()
        locked.save(update_fields=["status", "closed_at", "updated_at"])
        _audit(AuditLog.Action.UPDATE, "closed", locked, step, actor=actor, request=request)
    return locked


def record_type_save(*, instance, is_create, actor=None, request=None):
    record_event(AuditLog.Action.CREATE if is_create else AuditLog.Action.UPDATE, actor=actor, target=instance, request=request)
