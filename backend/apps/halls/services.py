"""حجز القاعات فوق محرك workflow.

- من يحجز: من يملك halls.book_hall بنطاق يغطي وحدة القاعة (يحدده مدير الصلاحيات).
- من يوافق: المسار الذي اختاره مدير القاعات للقاعة (يرسمه مدير النظام). لا قواعد موافقة هنا.
- لا تعارض: موعد يحجز القاعة ما دام طلبه بانتظار الموافقة أو مؤكداً؛ والفحص تحت قفل القاعة.
- التقديم ذرّي: الطلب ومواعيده وبدء المعاملة وتقديمها معاً أو لا شيء.
"""

import datetime
import io

from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.base import ContentFile
from django.db import transaction
from django.db.models import Q
from django.utils import timezone
from PIL import Image, UnidentifiedImageError

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.authorization import engine
from apps.organisation.models import OrganisationUnit, Position, UnitMembership
from apps.profile.models import Profile
from apps.workflow import seats
from apps.workflow.codes import START
from apps.workflow.models import (
    DefinitionStatus, InstanceStatus, StepType, TaskStatus, TransitionAction, WorkflowDefinition, WorkflowInstance,
)
from apps.workflow.services.runtime import start_workflow, take_action, withdraw_instance

from . import codes, notify
from .models import Hall, HallBooking, HallBookingSlot, HallPhoto, hall_closed_on
from .workflow_subject import HALL_BOOKING

TEACHING_STAFF = "teaching_staff"  # رمز نوع المستخدم «تدريسي»

MAX_OCCURRENCES = 60
MAX_REPEAT_DAYS = 366
Status = HallBooking.Status


def _profile(actor):
    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    if profile is None:
        raise PermissionDenied("هذا الحساب بلا ملف شخصي.")
    return profile


def allowed_units(actor):
    """وحدات انتماءات الحاجز الفعّالة اليوم: يُقدَّم الحجز باسم إحداها (يحدد من يوافق في خطوات «رئيس الوحدة»)."""
    profile = Profile.objects.filter(user_id=getattr(actor, "pk", None)).first()
    if profile is None:
        return OrganisationUnit.objects.none()
    today = timezone.localdate()
    members = UnitMembership.objects.filter(
        Q(end_date__isnull=True) | Q(end_date__gte=today), profile=profile, is_active=True, start_date__lte=today,
    ).values("organisation_unit_id")
    return OrganisationUnit.objects.filter(pk__in=members, is_active=True, structure_version__is_active=True).order_by("sort_order", "pk")


def _published(code):
    if not code:
        return None
    return WorkflowDefinition.objects.filter(code=code, subject_type=HALL_BOOKING.key, status=DefinitionStatus.ACTIVE).first()


def is_teaching(user):
    if user is None or not getattr(user, "is_authenticated", False):
        return False
    if not hasattr(user, "_is_teaching"):  # يُحسب مرة لكل طلب، لا لكل قاعة في القائمة
        user._is_teaching = user.user_types.filter(code=TEACHING_STAFF).exists()
    return user._is_teaching


def workflow_code_for(hall, user=None):
    """رمز المسار الذي يمرّ به حجز هذا الشخص: مسار التدريسيين إن حُدّد وكان تدريسياً، وإلا مسار القاعة العام."""
    if hall.teaching_workflow_code and is_teaching(user):
        return hall.teaching_workflow_code
    return hall.workflow_code


def definition_for(hall, user=None):
    return _published(workflow_code_for(hall, user))


def occurrences(date, start_time, end_time, repeat_weekly=False, repeat_until=None):
    """مواعيد الحجز [(من، إلى)] بالتوقيت المحلي. موعد واحد، أو كل أسبوع في اليوم نفسه حتى repeat_until."""
    errors = {}
    if start_time >= end_time:
        errors["end_time"] = "وقت النهاية بعد وقت البداية."
    if date < timezone.localdate():
        errors["date"] = "لا يُحجز تاريخ مضى."
    if repeat_weekly:
        if repeat_until is None:
            errors["repeat_until"] = "حدّد آخر تاريخ للتكرار."
        elif repeat_until < date:
            errors["repeat_until"] = "آخر تاريخ للتكرار بعد تاريخ الحجز."
        elif (repeat_until - date).days > MAX_REPEAT_DAYS:
            errors["repeat_until"] = "التكرار سنة واحدة على الأكثر."
    if errors:
        raise ValidationError(errors)
    days = [date]
    if repeat_weekly:
        current = date + datetime.timedelta(days=7)
        while current <= repeat_until:
            days.append(current)
            current += datetime.timedelta(days=7)
    if len(days) > MAX_OCCURRENCES:
        raise ValidationError({"repeat_until": f"التكرار {MAX_OCCURRENCES} موعداً على الأكثر."})
    zone = timezone.get_current_timezone()
    return [(timezone.make_aware(datetime.datetime.combine(day, start_time), zone),
             timezone.make_aware(datetime.datetime.combine(day, end_time), zone)) for day in days]


def clashes(hall, slots, exclude_booking=None):
    """المواعيد المحجوزة فعلاً (بانتظار الموافقة أو مؤكدة) التي تتداخل مع أي من slots."""
    if not slots:
        return HallBookingSlot.objects.none()
    overlap = Q()
    for starts, ends in slots:
        overlap |= Q(starts_at__lt=ends, ends_at__gt=starts)
    rows = HallBookingSlot.objects.filter(overlap, hall=hall, holds=True).select_related("booking__requester")
    if exclude_booking is not None:
        rows = rows.exclude(booking=exclude_booking)
    return rows.order_by("starts_at")


def _clash_message(row):
    when = timezone.localtime(row.starts_at)
    until = timezone.localtime(row.ends_at)
    return f"القاعة محجوزة يوم {when:%Y-%m-%d} من {when:%H:%M} إلى {until:%H:%M} ({row.booking.purpose})."


def _submit(instance, actor, request):
    """«تقديم» على مهمة البداية، ثم يتأكد أن الخطوة التالية فُتحت لأحد؛ وإلا فشل الحجز كله."""
    task = instance.tasks.filter(status=TaskStatus.OPEN, step__step_type=StepType.START).first()
    if task is None:
        raise ValidationError("الحجز لا ينتظر مقدّمه.")
    take_action(task=task, action=TransitionAction.SUBMIT, actor=actor, request=request)
    blocked = instance.tasks.filter(status=TaskStatus.BLOCKED).first()
    if blocked is not None:
        raise ValidationError(seats.MESSAGES.get(blocked.blocked_reason, "لا يمكن فتح الخطوة التالية في المسار."))


def submit_booking(*, actor, hall, organisation_unit, purpose, date, start_time, end_time, repeat_weekly=False,
                   repeat_until=None, notes="", request=None):
    profile = _profile(actor)
    purpose = (purpose or "").strip()
    if not purpose:
        raise ValidationError({"purpose": "اكتب الغرض من الحجز."})
    if hall is not None:
        hall = Hall.objects.get(pk=hall.pk)  # أحدث حالة (إغلاق أو تعطيل) لا نسخة قديمة في الذاكرة
    if hall is None or not hall.is_active:
        raise ValidationError({"hall": "القاعة غير متاحة."})
    if organisation_unit is None or not allowed_units(actor).filter(pk=organisation_unit.pk).exists():
        raise ValidationError({"organisation_unit": "اختر وحدة تنتمي إليها الآن."})
    # من يحجز: قرار مدير الصلاحيات (book_hall بنطاق وحدة القاعة). الرفض يقول ما الناقص.
    if not engine.authorize(actor, codes.BOOK_HALL, hall).allowed:
        raise PermissionDenied(f"لا تملك صلاحية حجز «{hall.name_ar}» (halls.book_hall بنطاق يغطي «{hall.organisation_unit.name_ar}»). "
                               "راجع مدير النظام.")
    definition = definition_for(hall, actor)
    if definition is None:
        raise ValidationError({"hall": "لم يُحدَّد لهذه القاعة مسار موافقة منشور بعد."})
    slots = occurrences(date, start_time, end_time, repeat_weekly, repeat_until if repeat_weekly else None)
    closed = [starts for starts, _ends in slots if hall_closed_on(hall, timezone.localtime(starts).date())]
    if closed:
        raise ValidationError({"date": _closed_message(hall, timezone.localtime(closed[0]).date())})
    probe = WorkflowInstance(definition=definition, workflow_code=definition.code, subject_type=HALL_BOOKING.key,
                             subject_owner_id=profile.pk, started_by=actor)
    if not engine.authorize(actor, START, probe).allowed:
        raise PermissionDenied("لا تملك صلاحية تقديم الطلبات (workflow.start). اطلب من مدير النظام دور «مقدّم الطلبات» "
                               "بنطاق ذاتي، إضافة إلى «حاجز القاعات».")

    with transaction.atomic():
        # قفل القاعة: حجزان متزامنان على القاعة نفسها يتسلسلان، فلا يتجاوزان فحص التعارض معاً.
        Hall.objects.select_for_update().get(pk=hall.pk)
        clash = clashes(hall, slots).first()
        if clash is not None:
            raise ValidationError({"date": _clash_message(clash)})
        row = HallBooking.objects.create(
            hall=hall, requester=profile, organisation_unit=organisation_unit, purpose=purpose, notes=(notes or "").strip(),
            date=date, start_time=start_time, end_time=end_time, repeat_weekly=repeat_weekly,
            repeat_until=repeat_until if repeat_weekly else None,
        )
        HallBookingSlot.objects.bulk_create([HallBookingSlot(booking=row, hall=hall, starts_at=s, ends_at=e) for s, e in slots])
        record_event(AuditLog.Action.CREATE, actor=actor, target=row, request=request, changes={
            "event": "hall_booked", "hall": hall.pk, "date": str(date), "from": f"{start_time:%H:%M}", "to": f"{end_time:%H:%M}",
            "occurrences": len(slots),
        })
        instance = start_workflow(definition=definition, subject_id=row.pk, actor=actor, request=request)
        try:
            _submit(instance, actor, request)
        except PermissionDenied as refused:
            raise PermissionDenied("لا تملك صلاحية تقديم طلبك (workflow.act بنطاق ذاتي). اطلب من مدير النظام دور "
                                   "«مقدّم الطلبات» كاملاً.") from refused
        notify.received(row, actor)
    return row, instance


def _release(row):
    row.slots.update(holds=False)


def apply_outcome(run, actor):
    """نهاية المسار: الموافقة الأخيرة تؤكد الحجز، والرفض أو السحب يحرّر مواعيده للغير."""
    row = HallBooking.objects.select_for_update().get(pk=run.subject_id)
    if row.status != Status.PENDING:
        return
    if run.status == InstanceStatus.COMPLETED:
        row.status = Status.APPROVED
    else:
        row.status = Status.REJECTED if run.status == InstanceStatus.REJECTED else Status.CANCELLED
        row.is_active = False
        _release(row)
    row.decided_at = timezone.now()
    row.save(update_fields=["status", "is_active", "decided_at", "updated_at"])
    record_event(AuditLog.Action.UPDATE, actor=actor, target=row, changes={"event": "hall_booking_decided", "status": row.status})
    if row.status in (Status.APPROVED, Status.REJECTED):
        notify.decided(row, actor)


def instance_of(row):
    return WorkflowInstance.objects.filter(subject_type=HALL_BOOKING.key, subject_id=row.pk).order_by("-started_at", "-pk").first()


def cancel_booking(*, actor, booking, reason="", request=None):
    """الحاجز يلغي حجزه: قبل القرار يُسحب من المسار، وبعد التأكيد يُلغى ويتحرر الموعد."""
    profile = _profile(actor)
    if booking.requester_id != profile.pk:
        raise PermissionDenied("يلغي الحجزَ صاحبه فقط.")
    instance = instance_of(booking)
    if instance is not None and instance.status == InstanceStatus.ACTIVE:
        withdraw_instance(instance=instance, actor=actor, reason=reason, request=request)
        booking.refresh_from_db()
        return booking
    with transaction.atomic():
        row = HallBooking.objects.select_for_update().get(pk=booking.pk)
        if row.status != Status.APPROVED:
            raise ValidationError("هذا الحجز منتهٍ أصلاً.")
        row.status, row.is_active, row.decided_at = Status.CANCELLED, False, timezone.now()
        row.save(update_fields=["status", "is_active", "decided_at", "updated_at"])
        _release(row)
        record_event(AuditLog.Action.UPDATE, actor=actor, target=row, request=request,
                     changes={"event": "hall_booking_cancelled", "reason": (reason or "").strip()})
        notify.cancelled(row, actor)
    return row


def save_hall(*, actor, hall, request=None):
    """إضافة قاعة أو تعديلها: لمن يملك halls.manage_hall بنطاق يغطي وحدتها."""
    engine.require(actor, codes.MANAGE_HALL, hall, request=request)
    for field in ("workflow_code", "teaching_workflow_code"):
        if getattr(hall, field) and _published(getattr(hall, field)) is None:
            raise ValidationError({field: "لا يوجد مسار حجز منشور بهذا الرمز."})
    if hall.manager_position_id is not None:
        manager = Position.objects.filter(pk=hall.manager_position_id).first()
        if manager is None or not manager.is_active or manager.unit_id is None:
            raise ValidationError({"manager_position": "اختر منصباً فعّالاً في وحدة."})
    creating = hall.pk is None
    hall.full_clean()
    hall.save()
    record_event(AuditLog.Action.CREATE if creating else AuditLog.Action.UPDATE, actor=actor, target=hall, request=request,
                 changes={"event": "hall_saved", "name": hall.name_ar, "number": hall.number, "workflow": hall.workflow_code,
                          "teaching_workflow": hall.teaching_workflow_code, "manager_position": hall.manager_position_id})
    return hall


# --- صور القاعة (المدير العام فقط) ---
PHOTO_TYPES = {"JPEG": "image/jpeg", "PNG": "image/png", "WEBP": "image/webp"}
MAX_PHOTO_BYTES = 5 * 1024 * 1024
MAX_PHOTOS = 12


def add_photo(*, actor, hall, upload, request=None):
    """يتأكد أن الملف صورة فعلاً (لا من امتداده) ومن نوعها وحجمها، ثم يحفظها كما هي."""
    if not getattr(actor, "is_superuser", False):
        raise PermissionDenied("صور القاعات يضيفها المدير العام فقط.")
    if upload.size > MAX_PHOTO_BYTES:
        raise ValidationError({"image": "الصورة أكبر من 5 ميغابايت."})
    if hall.photos.count() >= MAX_PHOTOS:
        raise ValidationError({"image": f"للقاعة {MAX_PHOTOS} صورة على الأكثر."})
    data = upload.read()
    try:
        with Image.open(io.BytesIO(data)) as image:
            kind = image.format
            image.verify()
    except (UnidentifiedImageError, OSError) as broken:
        raise ValidationError({"image": "الملف ليس صورة صالحة."}) from broken
    if kind not in PHOTO_TYPES:
        raise ValidationError({"image": "الصور المقبولة: JPG وPNG وWEBP."})
    photo = HallPhoto(hall=hall, content_type=PHOTO_TYPES[kind], uploaded_by=actor,
                      order=(hall.photos.order_by("-order").values_list("order", flat=True).first() or 0) + 1)
    photo.image.save("photo", ContentFile(data), save=False)
    photo.save()
    record_event(AuditLog.Action.CREATE, actor=actor, target=hall, request=request, changes={"event": "hall_photo_added", "photo": photo.pk})
    return photo


def remove_photo(*, actor, photo, request=None):
    if not getattr(actor, "is_superuser", False):
        raise PermissionDenied("صور القاعات يحذفها المدير العام فقط.")
    name, hall = photo.image.name, photo.hall
    photo.delete()
    photo.image.storage.delete(name)
    record_event(AuditLog.Action.UPDATE, actor=actor, target=hall, request=request, changes={"event": "hall_photo_removed"})


# --- حالة القاعة وفترة إغلاقها ---
def _closed_message(hall, day):
    span = "".join([f" من {hall.status_from}" if hall.status_from else "", f" إلى {hall.status_until}" if hall.status_until else ""])
    reason = f" ({hall.status_reason})" if hall.status_reason else ""
    return f"القاعة «{hall.get_status_display()}»{span}{reason}، فلا تُحجز يوم {day}."


def affected_bookings(hall):
    """الحجوزات (المؤكدة والتي بالانتظار) التي لها موعد داخل فترة الإغلاق الحالية."""
    if hall.status == Hall.Status.ACTIVE:
        return HallBooking.objects.none()
    slots = HallBookingSlot.objects.filter(hall=hall, holds=True)
    zone = timezone.get_current_timezone()
    if hall.status_from:
        slots = slots.filter(ends_at__gt=timezone.make_aware(datetime.datetime.combine(hall.status_from, datetime.time.min), zone))
    if hall.status_until:
        slots = slots.filter(starts_at__lt=timezone.make_aware(
            datetime.datetime.combine(hall.status_until + datetime.timedelta(days=1), datetime.time.min), zone))
    else:
        slots = slots.filter(ends_at__gt=timezone.now())
    return HallBooking.objects.filter(pk__in=slots.values("booking_id")).select_related("requester").order_by("date", "start_time")


def set_status(*, actor, hall, status, reason="", start=None, until=None, request=None):
    """يغيّر حالة القاعة (لمن يملك halls.manage_hall). الحجوزات المتأثرة لا تُلغى: يُنبَّه مديرو القاعة ليقرروا."""
    engine.require(actor, codes.MANAGE_HALL, hall, request=request)
    if status not in Hall.Status.values:
        raise ValidationError({"status": "حالة غير معروفة."})
    if status != Hall.Status.ACTIVE and not (reason or "").strip():
        raise ValidationError({"status_reason": "اكتب سبب الإغلاق."})
    if start and until and until < start:
        raise ValidationError({"status_until": "نهاية الإغلاق بعد بدايته."})
    before = {"status": hall.status, "reason": hall.status_reason, "from": str(hall.status_from or ""), "until": str(hall.status_until or "")}
    with transaction.atomic():
        hall = Hall.objects.select_for_update().get(pk=hall.pk)
        hall.status = status
        hall.status_reason = "" if status == Hall.Status.ACTIVE else reason.strip()
        hall.status_from = None if status == Hall.Status.ACTIVE else start
        hall.status_until = None if status == Hall.Status.ACTIVE else until
        hall.save(update_fields=["status", "status_reason", "status_from", "status_until", "updated_at"])
        affected = list(affected_bookings(hall))
        record_event(AuditLog.Action.UPDATE, actor=actor, target=hall, request=request, changes={
            "event": "hall_status_changed", "before": before,
            "after": {"status": status, "reason": hall.status_reason, "from": str(start or ""), "until": str(until or "")},
            "affected_bookings": [row.pk for row in affected]})
        if affected:
            notify.closure_alert(hall, affected, actor)
    return hall, affected


def decision_note(booking):
    """تعليق آخر موافقة أو رفض في مسار الحجز (سبب الرفض عادة)."""
    instance = instance_of(booking)
    event = (instance.events.filter(action__in=[TransitionAction.APPROVE, TransitionAction.REJECT]).order_by("-pk").first()
             if instance else None)
    return event.comment if event else ""
