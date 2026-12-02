from django.core.exceptions import ValidationError
from django.db import transaction
from django.db.models import Max
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine

from .. import codes
from ..models import PeriodClose, StockCount, StockDocument, Warehouse
from ..models.choices import CountState, DocumentState


def closed_until(warehouse):
    """The last closed day of this warehouse, or None while nothing is closed."""
    return PeriodClose.objects.filter(warehouse=warehouse, reopened_at__isnull=True).aggregate(
        last=Max("closed_until")
    )["last"]


def check_open(warehouse, date):
    """Refuse a movement dated inside a closed period."""
    last = closed_until(warehouse)
    if last and date <= last:
        raise ValidationError(f"فترة «{warehouse.name_ar}» مغلقة لغاية {last}، ولا يمكن تسجيل حركة بتاريخ {date}.")


def validate_close(warehouse, until):
    """Everything that must hold before a period can be closed, so the admin form can show it too."""
    if until >= timezone.localdate():
        raise ValidationError({"closed_until": "تُغلق الأيام المنقضية فقط، لا اليوم ولا المستقبل."})
    last = closed_until(warehouse)
    if last and until <= last:
        raise ValidationError({"closed_until": f"المخزن مغلق مسبقًا لغاية {last}."})
    drafts = StockDocument.objects.filter(warehouse=warehouse, state=DocumentState.DRAFT, date__lte=until).count()
    if drafts:
        raise ValidationError(f"في الفترة {drafts} مسودة غير معتمدة. يجب اعتمادها أو حذفها قبل الإغلاق.")
    if StockCount.objects.filter(warehouse=warehouse, state=CountState.DRAFT, date__lte=until).exists():
        raise ValidationError("في الفترة جرد غير مرحّل. يجب ترحيله قبل الإغلاق.")


def close_period(*, warehouse, until, actor, notes="", request=None):
    """Close the warehouse up to and including `until`. A closed day never opens again."""
    with transaction.atomic():
        # Locking the warehouse makes two closings of the same warehouse run one after the other.
        warehouse = Warehouse.objects.select_for_update().get(pk=warehouse.pk)
        engine.require(actor, codes.CLOSE_PERIOD, warehouse, request=request, lock=True)
        validate_close(warehouse, until)
        closing = PeriodClose.objects.create(warehouse=warehouse, closed_until=until, notes=notes, closed_by=actor)
        record_event(AuditLog.Action.CREATE, actor=actor, target=closing, request=request)
        return closing


def reopen_period(*, warehouse, actor, reason, request=None):
    """Undo the latest close of the warehouse, with a reason. The row stays as a record of what happened."""
    if not reason or not reason.strip():
        raise ValidationError("يجب كتابة سبب فتح الفترة.")
    with transaction.atomic():
        warehouse = Warehouse.objects.select_for_update().get(pk=warehouse.pk)
        engine.require(actor, codes.REOPEN_PERIOD, warehouse, request=request, lock=True)
        closing = (
            PeriodClose.objects.filter(warehouse=warehouse, reopened_at__isnull=True)
            .order_by("-closed_until", "-id")
            .first()
        )
        if closing is None:
            raise ValidationError("لا توجد فترة مغلقة لهذا المخزن.")
        closing.reopened_by = actor
        closing.reopened_at = timezone.now()
        closing.reopen_reason = reason.strip()
        closing.save(update_fields=["reopened_by", "reopened_at", "reopen_reason", "updated_at"])
        record_event(
            AuditLog.Action.UPDATE,
            actor=actor,
            target=closing,
            request=request,
            changes={"operation": "reopen", "reason": closing.reopen_reason},
        )
        return closing
