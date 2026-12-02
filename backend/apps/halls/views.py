import datetime

from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.utils import timezone
from rest_framework import serializers, status
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.parsers import MultiPartParser
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.authorization import engine
from apps.organisation.models import OrganisationUnit, Position
from apps.profile.models import Profile
from apps.workflow.models import DefinitionStatus, TransitionAction, WorkflowDefinition, WorkflowEvent
from apps.workflow.services.queries import actionable_tasks, visible_instances

from . import codes, services
from .models import Hall, HallBooking, HallBookingSlot, hall_closed_on
from .workflow_subject import HALL_BOOKING


def _calling(service, **kwargs):
    """أخطاء الخدمات بصيغة الواجهة: حقول ورسائل عربية، أو رفض صلاحية."""
    try:
        return service(**kwargs)
    except DjangoValidationError as error:
        raise ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages}) from error
    except DjangoPermissionDenied as refused:
        raise PermissionDenied(str(refused) or "لا تملك صلاحية هذا الإجراء.") from refused


def _hall(row, user=None):
    data = {"id": row.pk, "code": row.code, "name_ar": row.name_ar, "name_en": row.name_en, "number": row.number,
            "capacity": row.capacity, "organisation_unit": {"id": row.organisation_unit_id, "name_ar": row.organisation_unit.name_ar},
            "workflow_code": row.workflow_code, "teaching_workflow_code": row.teaching_workflow_code,
            "manager_position": ({"id": row.manager_position_id, "name_ar": row.manager_position.name_ar or row.manager_position.name_en}
                                 if row.manager_position_id else None),
            "location": row.location, "notes": row.notes, "is_active": row.is_active,
            "status": row.status, "status_label": row.get_status_display(), "status_reason": row.status_reason,
            "status_from": row.status_from, "status_until": row.status_until,
            "closed_today": hall_closed_on(row, timezone.localdate()),
            "photos": [{"id": photo.pk, "url": f"/api/halls/{row.pk}/photos/{photo.pk}/", "order": photo.order} for photo in row.photos.all()]}
    if user is not None:
        data["can_book"] = row.is_active and bool(services.workflow_code_for(row, user)) and engine.authorize(user, codes.BOOK_HALL, row).allowed
        data["can_manage"] = engine.authorize(user, codes.MANAGE_HALL, row).allowed
        data["can_edit_photos"] = bool(user.is_superuser)
    return data


def _booking(row, user=None):
    instance = services.instance_of(row)
    live = instance.tasks.filter(status__in=["OPEN", "BLOCKED"]).select_related("step").first() if instance else None
    return {
        "id": row.pk, "hall": {"id": row.hall_id, "name_ar": row.hall.name_ar, "number": row.hall.number},
        "requester": row.requester.name, "organisation_unit": {"id": row.organisation_unit_id, "name_ar": row.organisation_unit.name_ar},
        "purpose": row.purpose, "notes": row.notes, "date": row.date, "start_time": f"{row.start_time:%H:%M}",
        "end_time": f"{row.end_time:%H:%M}", "repeat_weekly": row.repeat_weekly, "repeat_until": row.repeat_until,
        "occurrences": row.slots.count(), "status": row.status, "status_label": row.get_status_display(),
        "now_at": (live.step.name_ar or live.step.name_en) if live else None, "created_at": row.created_at,
        "can_cancel": bool(user and row.requester.user_id == user.pk and row.status in (HallBooking.Status.PENDING, HallBooking.Status.APPROVED)),
        "run": instance.pk if instance else None, "decided_at": row.decided_at,
    }


def _booking_detail(row, user):
    """الحجز ومعه: سبب القرار (تعليق آخر رفض/موافقة)، والمهمة المفتوحة إن كان المستخدم معالجها."""
    data = _booking(row, user)
    instance = services.instance_of(row)
    data["decision_note"] = services.decision_note(row)
    task = (actionable_tasks(user).filter(instance=instance).exclude(step__step_type="START").order_by("pk").first()
            if instance and instance.status == "ACTIVE" else None)
    data["task"] = task.pk if task else None
    data["can_act"] = task is not None
    return data


def _visible_booking(user, pk):
    """صاحب الحجز، أو من يرى معاملته (المعالج)، أو من قرّر فيه، أو من يملك view_booking على القاعة. غير ذلك: 404."""
    row = HallBooking.objects.select_related("hall__organisation_unit", "requester", "organisation_unit").filter(pk=pk).first()
    if row is None:
        raise NotFound()
    profile = Profile.objects.filter(user_id=user.pk).first()
    if profile is not None and row.requester_id == profile.pk:
        return row
    if engine.authorize(user, codes.VIEW_BOOKING, row.hall).allowed:
        return row
    instance = services.instance_of(row)
    if instance is not None and visible_instances(user).filter(pk=instance.pk).exists():
        return row
    # من وافق أو رفض في مسار الحجز يبقى يراه بعد قراره (صفحتا «وافقتُ عليها» و«رفضتُها»).
    if instance is not None and instance.events.filter(actor=user, action__in=[TransitionAction.APPROVE, TransitionAction.REJECT]).exists():
        return row
    raise NotFound()


class HallInput(serializers.Serializer):
    code = serializers.SlugField(max_length=50, required=False)
    name_ar = serializers.CharField(max_length=150, required=False)
    name_en = serializers.CharField(max_length=150, required=False, allow_blank=True)
    number = serializers.CharField(max_length=30, required=False, allow_blank=True)
    capacity = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    organisation_unit = serializers.IntegerField(min_value=1, required=False)
    workflow_code = serializers.CharField(max_length=50, required=False, allow_blank=True)
    teaching_workflow_code = serializers.CharField(max_length=50, required=False, allow_blank=True)
    manager_position = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    location = serializers.CharField(max_length=200, required=False, allow_blank=True)
    notes = serializers.CharField(required=False, allow_blank=True)
    is_active = serializers.BooleanField(required=False)


def _apply(hall, values):
    for name in ("code", "name_ar", "name_en", "number", "capacity", "workflow_code", "teaching_workflow_code", "location",
                 "notes", "is_active"):
        if name in values:
            setattr(hall, name, values[name])
    if "manager_position" in values:
        hall.manager_position_id = values["manager_position"]
    if "organisation_unit" in values:
        unit = OrganisationUnit.objects.filter(pk=values["organisation_unit"], is_active=True).first()
        if unit is None:
            raise ValidationError({"organisation_unit": ["وحدة غير موجودة."]})
        hall.organisation_unit = unit


class HallsView(APIView):
    """القاعات: يراها من يحجزها أو يديرها أو يطّلع على جدولها؛ ويضيفها مدير القاعات."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        rows = Hall.objects.select_related("organisation_unit", "manager_position").prefetch_related("photos")
        if request.query_params.get("all") != "true":
            rows = rows.filter(is_active=True)
        # ?manage=1: القاعات التي يديرها المستخدم فقط (لتبويب «إدارة القاعات»)؛ وإلا كل ما يحجزه أو يديره أو يرى جدوله.
        wanted = (codes.MANAGE_HALL,) if request.query_params.get("manage") in ("1", "true") else (
            codes.BOOK_HALL, codes.MANAGE_HALL, codes.VIEW_BOOKING)
        seen = set()
        for code in wanted:
            seen |= set(engine.scope_queryset(request.user, code, rows).values_list("pk", flat=True))
        return Response([_hall(row, request.user) for row in rows.filter(pk__in=seen)])

    def post(self, request):
        data = HallInput(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        missing = {name: ["مطلوب."] for name in ("code", "name_ar", "organisation_unit") if name not in values}
        if missing:
            raise ValidationError(missing)
        hall = Hall()
        _apply(hall, values)
        hall = _calling(services.save_hall, actor=request.user, hall=hall, request=request)
        return Response(_hall(hall, request.user), status=status.HTTP_201_CREATED)


def _visible_hall(user, pk):
    """القاعة لمن يحجزها أو يديرها أو يرى جدولها أو تقاريرها؛ وإلا 404."""
    hall = Hall.objects.select_related("organisation_unit", "manager_position").prefetch_related("photos").filter(pk=pk).first()
    if hall is None or not any(engine.authorize(user, code, hall).allowed for code in
                               (codes.BOOK_HALL, codes.MANAGE_HALL, codes.VIEW_BOOKING, codes.VIEW_REPORTS)):
        raise NotFound()
    return hall


class HallView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request, pk):
        return Response(_hall(_visible_hall(request.user, pk), request.user))

    def patch(self, request, pk):
        hall = Hall.objects.select_related("organisation_unit", "manager_position").filter(pk=pk).first()
        if hall is None or not engine.authorize(request.user, codes.MANAGE_HALL, hall).allowed:
            raise NotFound()
        data = HallInput(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        _apply(hall, data.validated_data)
        hall = _calling(services.save_hall, actor=request.user, hall=hall, request=request)
        return Response(_hall(hall, request.user))


class WorkflowsView(APIView):
    """المسارات المنشورة لحجز القاعات، ليختار منها مدير القاعات (يرسمها مدير النظام من «مسارات العمل»)."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        rows = WorkflowDefinition.objects.filter(subject_type=HALL_BOOKING.key, status=DefinitionStatus.ACTIVE).order_by("code")
        return Response([{"code": row.code, "name_ar": row.name_ar, "name_en": row.name_en} for row in rows])


class UnitsView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        """?for=hall: وحدات الهيكل الفعّال لمدير القاعات (يُرفض عند الحفظ ما لا يغطيه نطاقه)؛ بدونه: وحدات انتماء الحاجز."""
        if request.query_params.get("for") == "hall":
            if codes.MANAGE_HALL not in engine.held_codes(request.user):
                raise PermissionDenied()
            rows = OrganisationUnit.objects.filter(is_active=True, structure_version__is_active=True).order_by("sort_order", "pk")
        else:
            rows = services.allowed_units(request.user)
        return Response([{"id": unit.pk, "name_ar": unit.name_ar} for unit in rows])


class PositionsView(APIView):
    """مناصب الهيكل الفعّال، ليختار منها مدير القاعات «مسؤول القاعة»."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        if codes.MANAGE_HALL not in engine.held_codes(request.user):
            raise PermissionDenied()
        rows = Position.objects.filter(is_active=True, unit__is_active=True, unit__structure_version__is_active=True).select_related(
            "unit").order_by("unit__sort_order", "unit_id", "pk")
        return Response([{"id": row.pk, "name_ar": row.name_ar or row.name_en, "unit": row.unit.name_ar} for row in rows])


class BookingInput(serializers.Serializer):
    hall = serializers.IntegerField(min_value=1)
    organisation_unit = serializers.IntegerField(min_value=1)
    purpose = serializers.CharField(max_length=300)
    notes = serializers.CharField(required=False, allow_blank=True, default="")
    date = serializers.DateField()
    start_time = serializers.TimeField()
    end_time = serializers.TimeField()
    repeat_weekly = serializers.BooleanField(required=False, default=False)
    repeat_until = serializers.DateField(required=False, allow_null=True, default=None)


class BookingsView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        """?hall=<id>: جدول القاعة (من يملك view_booking أو book_hall عليها)؛ بدونه: حجوزاتي."""
        hall_id = request.query_params.get("hall")
        if hall_id:
            hall = Hall.objects.filter(pk=int(hall_id) if hall_id.isdigit() else 0).first()
            if hall is None or not (engine.authorize(request.user, codes.VIEW_BOOKING, hall).allowed
                                    or engine.authorize(request.user, codes.BOOK_HALL, hall).allowed):
                raise NotFound()
            since = timezone.now() - timezone.timedelta(days=1)
            slots = HallBookingSlot.objects.filter(hall=hall, holds=True, ends_at__gte=since).select_related("booking__requester")[:300]
            # الوقت بتوقيت الكلية جاهزاً للعرض، لا بتوقيت جهاز المتصفح.
            local = timezone.localtime
            return Response([{"booking": slot.booking_id, "starts_at": slot.starts_at, "ends_at": slot.ends_at,
                              "day": f"{local(slot.starts_at):%Y-%m-%d}", "from": f"{local(slot.starts_at):%H:%M}",
                              "to": f"{local(slot.ends_at):%H:%M}",
                              "purpose": slot.booking.purpose, "requester": slot.booking.requester.name,
                              "status": slot.booking.status, "status_label": slot.booking.get_status_display()} for slot in slots])
        if request.query_params.get("decided_by") == "me":
            return Response(self.decided_by_me(request))
        profile = Profile.objects.filter(user_id=request.user.pk).first()
        rows = HallBooking.objects.filter(requester=profile).select_related("hall", "requester", "organisation_unit")[:100]
        return Response([_booking(row, request.user) for row in rows])

    def decided_by_me(self, request):
        """?decided_by=me[&status=APPROVED|REJECTED]: الحجوزات التي وافق عليها المستخدم أو رفضها في مسارها، الأحدث أولاً."""
        events = WorkflowEvent.objects.filter(instance__subject_type=HALL_BOOKING.key, actor=request.user,
                                              action__in=[TransitionAction.APPROVE, TransitionAction.REJECT]).order_by("-pk")
        mine = {}
        for subject_id, action, at in events.values_list("instance__subject_id", "action", "created_at"):
            mine.setdefault(subject_id, (action, at))  # آخر قرار له على هذا الحجز
        rows = HallBooking.objects.filter(pk__in=mine).select_related("hall", "requester", "organisation_unit")
        wanted = request.query_params.get("status")
        if wanted:
            rows = rows.filter(status=wanted)
        result = []
        for row in sorted(rows, key=lambda item: mine[item.pk][1], reverse=True)[:200]:
            data = _booking(row, request.user)
            data["my_decision"], data["my_decision_at"] = mine[row.pk]
            result.append(data)
        return result

    def post(self, request):
        data = BookingInput(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        hall = Hall.objects.filter(pk=values.pop("hall")).first()
        unit = OrganisationUnit.objects.filter(pk=values.pop("organisation_unit")).first()
        row, _instance = _calling(services.submit_booking, actor=request.user, hall=hall, organisation_unit=unit,
                                  request=request._request, **values)
        return Response(_booking(row, request.user), status=status.HTTP_201_CREATED)


class BookingView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request, pk):
        return Response(_booking_detail(_visible_booking(request.user, pk), request.user))


class CancelView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        row = _visible_booking(request.user, pk)
        row = _calling(services.cancel_booking, actor=request.user, booking=row, reason=request.data.get("reason", ""),
                       request=request._request)
        return Response(_booking(row, request.user))


class ReportsView(APIView):
    """GET ?from=YYYY-MM&to=YYYY-MM: تقارير القاعات التي تغطيها halls.view_reports عند المستخدم."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        from . import reports

        if codes.VIEW_REPORTS not in engine.held_codes(request.user):
            raise PermissionDenied("لا تملك صلاحية تقارير القاعات.")
        return Response(_calling(reports.build, actor=request.user, start=request.query_params.get("from"),
                                 end=request.query_params.get("to")))


class ReportsExportView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        from django.http import HttpResponse

        from . import reports

        if codes.VIEW_REPORTS not in engine.held_codes(request.user):
            raise PermissionDenied("لا تملك صلاحية تقارير القاعات.")
        report = _calling(reports.build, actor=request.user, start=request.query_params.get("from"), end=request.query_params.get("to"))
        response = HttpResponse(reports.export(report),
                                content_type="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
        response["Content-Disposition"] = f'attachment; filename="hall-reports-{report["from"]}-{report["to"]}.xlsx"'
        return response


class HallPhotosView(APIView):
    """POST: صورة جديدة للقاعة (المدير العام فقط؛ JPG/PNG/WEBP حتى 5 ميغابايت)."""

    permission_classes = [IsAuthenticated]
    parser_classes = [MultiPartParser]

    def post(self, request, pk):
        hall = _visible_hall(request.user, pk) if not request.user.is_superuser else Hall.objects.filter(pk=pk).first()
        if hall is None:
            raise NotFound()
        upload = request.FILES.get("image")
        if upload is None:
            raise ValidationError({"image": ["أرفق الصورة."]})
        _calling(services.add_photo, actor=request.user, hall=hall, upload=upload, request=request._request)
        return Response(_hall(Hall.objects.prefetch_related("photos").select_related("organisation_unit", "manager_position").get(pk=pk), request.user),
                        status=status.HTTP_201_CREATED)


class HallPhotoView(APIView):
    """GET: ملف الصورة لمن يرى القاعة. DELETE: حذفها (المدير العام فقط)."""

    permission_classes = [IsAuthenticated]

    def _photo(self, request, pk, photo_pk):
        from .models import HallPhoto

        hall = _visible_hall(request.user, pk)
        photo = HallPhoto.objects.filter(pk=photo_pk, hall=hall).first()
        if photo is None:
            raise NotFound()
        return photo

    def get(self, request, pk, photo_pk):
        from django.http import FileResponse

        photo = self._photo(request, pk, photo_pk)
        response = FileResponse(photo.image.open("rb"), content_type=photo.content_type)
        response["Cache-Control"] = "private, max-age=3600"
        response["X-Content-Type-Options"] = "nosniff"
        return response

    def delete(self, request, pk, photo_pk):
        photo = self._photo(request, pk, photo_pk)
        _calling(services.remove_photo, actor=request.user, photo=photo, request=request._request)
        return Response(status=status.HTTP_204_NO_CONTENT)


class CalendarView(APIView):
    """GET ?from=YYYY-MM-DD&to=YYYY-MM-DD[&hall=<id>][&status=PENDING,APPROVED,…]: مواعيد كل القاعات التي يراها المستخدم.

    الافتراضي: المؤكدة والتي بانتظار الموافقة (التي تحجز القاعة). مع status تشمل الملغاة والمرفوضة والماضي.
    الفترة 93 يوماً على الأكثر (تكفي عرض شهر كامل بأسابيعه).
    """

    permission_classes = [IsAuthenticated]
    MAX_DAYS = 93

    def get(self, request):
        params = request.query_params
        try:
            first = datetime.date.fromisoformat(params.get("from", ""))
            last = datetime.date.fromisoformat(params.get("to", ""))
        except ValueError as broken:
            raise ValidationError({"from": ["اكتب التاريخين هكذا: 2026-11-01."]}) from broken
        if last < first:
            raise ValidationError({"to": ["نهاية الفترة بعد بدايتها."]})
        if (last - first).days >= self.MAX_DAYS:
            raise ValidationError({"to": [f"الفترة {self.MAX_DAYS} يوماً على الأكثر."]})
        seen = Hall.objects.all()
        visible = set()
        for code in (codes.BOOK_HALL, codes.MANAGE_HALL, codes.VIEW_BOOKING, codes.VIEW_REPORTS):
            visible |= set(engine.scope_queryset(request.user, code, seen).values_list("pk", flat=True))
        zone = timezone.get_current_timezone()
        slots = HallBookingSlot.objects.filter(
            hall_id__in=visible,
            starts_at__gte=timezone.make_aware(datetime.datetime.combine(first, datetime.time.min), zone),
            starts_at__lt=timezone.make_aware(datetime.datetime.combine(last + datetime.timedelta(days=1), datetime.time.min), zone),
        ).select_related("hall", "booking__requester", "booking__organisation_unit").order_by("starts_at", "hall_id")
        if params.get("hall"):
            slots = slots.filter(hall_id=int(params["hall"]) if params["hall"].isdigit() else 0)
        statuses = [value for value in params.get("status", "").upper().split(",") if value]
        if statuses:
            unknown = set(statuses) - set(HallBooking.Status.values)
            if unknown:
                raise ValidationError({"status": [f"حالة غير معروفة: {', '.join(sorted(unknown))}."]})
            slots = slots.filter(booking__status__in=statuses)
        else:
            slots = slots.filter(holds=True)
        local = timezone.localtime
        return Response([{
            "booking": slot.booking_id, "hall": {"id": slot.hall_id, "name_ar": slot.hall.name_ar, "number": slot.hall.number},
            "starts_at": slot.starts_at, "ends_at": slot.ends_at, "day": f"{local(slot.starts_at):%Y-%m-%d}",
            "from": f"{local(slot.starts_at):%H:%M}", "to": f"{local(slot.ends_at):%H:%M}", "status": slot.booking.status,
            "status_label": slot.booking.get_status_display(), "purpose": slot.booking.purpose,
            "requester": slot.booking.requester.name, "organisation_unit": slot.booking.organisation_unit.name_ar,
        } for slot in slots[:2000]])


class StatusInput(serializers.Serializer):
    status = serializers.ChoiceField(choices=Hall.Status.choices)
    status_reason = serializers.CharField(max_length=300, required=False, allow_blank=True, default="")
    status_from = serializers.DateField(required=False, allow_null=True, default=None)
    status_until = serializers.DateField(required=False, allow_null=True, default=None)


class HallStatusView(APIView):
    """POST: تغيير حالة القاعة وفترة إغلاقها (halls.manage_hall). يعيد القاعة والحجوزات المتأثرة (لا تُلغى تلقائياً)."""

    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        hall = _visible_hall(request.user, pk)
        data = StatusInput(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        hall, affected = _calling(services.set_status, actor=request.user, hall=hall, status=values["status"],
                                  reason=values["status_reason"], start=values["status_from"], until=values["status_until"],
                                  request=request._request)
        hall = Hall.objects.select_related("organisation_unit", "manager_position").prefetch_related("photos").get(pk=hall.pk)
        return Response({"hall": _hall(hall, request.user), "affected_bookings": [_booking(row, request.user) for row in affected]})
