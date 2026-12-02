from django.core.exceptions import ObjectDoesNotExist, PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Q
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.response import Response
from rest_framework.views import APIView

from . import codes, services
from .models import RECORD_FIELDS, PersonalRecord
from .serializers import PersonalRecordInputSerializer, PersonalRecordSerializer, staff_row


def _translate(error):
    if isinstance(error, DjangoPermissionDenied):
        return PermissionDenied(str(error))
    if isinstance(error, ObjectDoesNotExist):
        return NotFound(str(error) or "غير موجود.")
    if isinstance(error, DjangoValidationError):
        return ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages})
    return error


class HrAPIView(APIView):
    def handle_exception(self, exc):
        return super().handle_exception(_translate(exc))


def _change_payload(change):
    if change is None:
        return None
    by = change.requested_by
    return {"id": change.pk, "changes": change.changes, "previous": change.previous, "created_at": change.created_at,
            "requested_by": {"id": by.pk, "name": by.profile.name if hasattr(by, "profile") else by.get_username()}}


def _record_payload(record, user=None):
    return {"record": PersonalRecordSerializer(record).data if record is not None else None, "fields": list(RECORD_FIELDS),
            "pending": _change_payload(services.pending_change(user)) if user is not None else None}


# --- ملفي: يراه صاحبه، ويعدّل منه ما تسمح به سياسة كل قسم ---

def _own_payload(user):
    from . import completeness, policy

    cache = policy.snapshot(user)
    modes = cache[0]
    field_modes = {field: policy.field_mode(section, field, cache)
                   for section, (kind, fields, _default) in policy.SECTIONS.items() if kind == "record" for field in fields}
    record = services.record_of(user)
    data = PersonalRecordSerializer(record).data if record is not None else None
    if data is not None:
        for field, mode in field_modes.items():
            if mode == policy.Mode.HIDDEN:
                data.pop(field, None)
                data.pop(f"{field}_label", None)
    pending = services.pending_change(user)
    return {"record": data, "fields": list(RECORD_FIELDS), "sections": modes, "field_modes": field_modes,
            "can_edit": any(mode in (policy.Mode.DIRECT, policy.Mode.REQUEST) for mode in field_modes.values()),
            "pending": _change_payload(pending) if pending is not None and pending.requested_by_id == user.pk else None,
            "completeness": completeness.of(user)}


class MyChangesView(HrAPIView):
    """طلبات تعديل ملفي وحالتها: جاري المصادقة، معتمد، مرفوض وسببه."""

    def get(self, request):
        from . import my_changes

        services.own_record(request.user)
        return Response(my_changes.rows_for(request.user))


class MyRecordView(HrAPIView):
    def get(self, request):
        services.own_record(request.user)
        return Response(_own_payload(request.user))

    def put(self, request):
        services.own_record(request.user)
        serializer = PersonalRecordInputSerializer(data=request.data, partial=True)
        serializer.is_valid(raise_exception=True)
        services.save_record(actor=request.user, user=request.user, request=request, **serializer.validated_data)
        return Response(_own_payload(request.user))


class StaffPagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


# --- قائمة الموظفين والتدريسيين لمن يملك صلاحية الموارد البشرية ---

class StaffListView(HrAPIView):
    def get(self, request):
        if not services.holds(request.user, *codes.READ_CODES) and not services.access._active_superuser(request.user):
            raise PermissionDenied("ليس لديك صلاحية على ملفات الموارد البشرية.")
        people = services.visible_staff(request.user).select_related("profile").prefetch_related("user_types").order_by("username")
        search = request.query_params.get("search", "").strip()
        if search:
            people = people.filter(
                Q(username__icontains=search) | Q(employee_number__icontains=search) | Q(profile__display_name__icontains=search)
                | Q(profile__first_name__icontains=search) | Q(profile__last_name__icontains=search)
                | Q(personal_record__first_name_ar__icontains=search) | Q(personal_record__surname_ar__icontains=search)
            ).distinct()
        paginator = StaffPagination()
        page = paginator.paginate_queryset(people, request, view=self)
        records = {record.user_id: record for record in PersonalRecord.objects.filter(user__in=page)}
        return paginator.get_paginated_response([staff_row(user, records.get(user.pk)) for user in page])


# --- ملف موظف واحد: قراءة لمن يملك الصلاحية، وتعديل للموارد البشرية ---

class StaffRecordView(HrAPIView):
    def get(self, request, user_id):
        user = services.staff_member(request.user, user_id)
        from . import completeness, policy

        sections = policy.hr_sections(request.user, user)
        return Response({**_record_payload(services.record_of(user), user), "person": staff_row(user, None),
                         "can_edit": any(sections.values()), "sections_editable": sections,
                         "completeness": completeness.of(user),
                         "can_approve": services.can_approve(request.user, user)})

    def put(self, request, user_id):
        user = services.staff_member(request.user, user_id)
        serializer = PersonalRecordInputSerializer(data=request.data, partial=True)
        serializer.is_valid(raise_exception=True)
        record = services.save_record(actor=request.user, user=user, request=request, **serializer.validated_data)
        from . import policy

        sections = policy.hr_sections(request.user, user)
        return Response({**_record_payload(record, user), "person": staff_row(user, record), "can_edit": any(sections.values()),
                         "sections_editable": sections, "can_approve": services.can_approve(request.user, user)})


# --- الشهادات والوثائق: قراءة لصاحبها ولمن يملك الصلاحية، وتعديل للموارد البشرية ---

from pathlib import Path  # noqa: E402

from django.http import FileResponse  # noqa: E402
from rest_framework import status  # noqa: E402
from rest_framework.parsers import FormParser, JSONParser, MultiPartParser  # noqa: E402

from . import records  # noqa: E402
from .serializers import (  # noqa: E402
    DocumentInputSerializer, DocumentSerializer, QualificationInputSerializer, QualificationSerializer,
)


def _person(request, user_id, section):
    from . import policy

    if user_id is None:
        if not services.is_eligible(request.user):
            raise NotFound("الملف الوظيفي للموظفين والتدريسيين فقط.")
        policy.require_view(request.user, request.user, section)
        return request.user, policy.mode(section, request.user) == policy.Mode.DIRECT
    read_codes = codes.DOCUMENT_READ_CODES if section == "documents" else codes.READ_CODES
    user = services.staff_member(request.user, user_id, read_codes)
    return user, policy.hr_can(request.user, user, section)


def _safe_name(name):
    cleaned = "".join(char for char in Path(name or "").name if ord(char) >= 32 and char not in '\\/"')
    return cleaned.strip() or "document"


def _upload_fields(serializer):
    fields = dict(serializer.validated_data)
    return fields.pop("file", None), fields.pop("remove_file", False), fields


class QualificationsView(HrAPIView):
    def get(self, request, user_id=None):
        user, can_edit = _person(request, user_id, "qualifications")
        return Response({"results": QualificationSerializer(records.qualifications_of(user), many=True).data, "can_edit": can_edit})

    def post(self, request, user_id=None):
        user, _ = _person(request, user_id, "qualifications")
        data = QualificationInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        item = records.save_qualification(actor=request.user, user=user, request=request, **data.validated_data)
        return Response(QualificationSerializer(item).data, status=status.HTTP_201_CREATED)


class QualificationView(HrAPIView):
    def patch(self, request, item_id, user_id=None):
        user, _ = _person(request, user_id, "qualifications")
        data = QualificationInputSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        item = records.save_qualification(actor=request.user, user=user, item_id=item_id, request=request, **data.validated_data)
        return Response(QualificationSerializer(item).data)

    def delete(self, request, item_id, user_id=None):
        user, _ = _person(request, user_id, "qualifications")
        records.delete_qualification(actor=request.user, user=user, item_id=item_id, request=request)
        return Response(status=status.HTTP_204_NO_CONTENT)


class DocumentsView(HrAPIView):
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def get(self, request, user_id=None):
        from . import checklist

        user, can_edit = _person(request, user_id, "documents")
        return Response({"results": DocumentSerializer(records.documents_of(user), many=True).data, "can_edit": can_edit,
                         "checklist": checklist.of(user), "self": user.pk == request.user.pk})

    def post(self, request, user_id=None):
        user, _ = _person(request, user_id, "documents")
        data = DocumentInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        upload, remove, fields = _upload_fields(data)
        item = records.save_document(actor=request.user, user=user, upload=upload, remove_file=remove, request=request, **fields)
        return Response(DocumentSerializer(item).data, status=status.HTTP_201_CREATED)


class DocumentView(HrAPIView):
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def patch(self, request, item_id, user_id=None):
        user, _ = _person(request, user_id, "documents")
        data = DocumentInputSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        upload, remove, fields = _upload_fields(data)
        item = records.save_document(actor=request.user, user=user, item_id=item_id, upload=upload, remove_file=remove,
                                     request=request, **fields)
        return Response(DocumentSerializer(item).data)

    def delete(self, request, item_id, user_id=None):
        # «الحذف» من الواجهة = أرشفة؛ لا حذف نهائي
        user, _ = _person(request, user_id, "documents")
        records.archive_document(actor=request.user, user=user, item_id=item_id, request=request,
                                 reason=str(request.data.get("reason", "") if hasattr(request, "data") else ""))
        return Response(status=status.HTTP_204_NO_CONTENT)


class DocumentArchiveView(HrAPIView):
    def post(self, request, item_id, user_id=None):
        user, _ = _person(request, user_id, "documents")
        records.archive_document(actor=request.user, user=user, item_id=item_id, request=request,
                                 reason=str(request.data.get("reason", "")))
        return Response({"id": item_id})


class ArchivedDocumentsView(HrAPIView):
    def get(self, request, user_id):
        user, _ = _person(request, user_id, "documents")
        rows = records.archived_documents(actor=request.user, user=user)
        return Response([{"id": row.pk, "kind": row.kind, "kind_label": row.get_kind_display(), "title": row.title,
                          "original_name": row.original_name, "archived_at": row.archived_at, "reason": row.archive_reason,
                          "archived_by": (row.archived_by.profile.name if row.archived_by and hasattr(row.archived_by, "profile")
                                          else (row.archived_by.get_username() if row.archived_by else None))} for row in rows])


class DocumentRestoreView(HrAPIView):
    def post(self, request, user_id, item_id):
        user, _ = _person(request, user_id, "documents")
        records.restore_document(actor=request.user, user=user, item_id=item_id, request=request)
        return Response({"id": item_id})


class DocumentReviewView(HrAPIView):
    def post(self, request, user_id, item_id):
        user, _ = _person(request, user_id, "documents")
        item = records.review_document(actor=request.user, user=user, item_id=item_id,
                                       decision=str(request.data.get("decision", "")),
                                       reason=str(request.data.get("reason", ""))[:500], request=request)
        return Response(DocumentSerializer(item).data)


class DocumentFileView(HrAPIView):
    def get(self, request, item_id, user_id=None):
        user, _ = _person(request, user_id, "documents")
        version = request.query_params.get("version")
        handle, item = records.open_document(actor=request.user, user=user, item_id=item_id, request=request,
                                             version=int(version) if version and version.isdigit() else None)
        response = FileResponse(handle, as_attachment=request.query_params.get("inline") != "1",
                                filename=_safe_name(item.original_name), content_type=item.content_type)
        response["Cache-Control"] = "private, no-store"
        response["X-Content-Type-Options"] = "nosniff"
        return response


# --- التوزيع الجغرافي: أعداد مجمّعة فقط ---

from . import geography  # noqa: E402


class DistributionView(HrAPIView):
    def get(self, request):
        ids = {}
        for name in ("governorate", "district"):
            raw = request.query_params.get(name, "").strip()
            if raw and not raw.isdigit():
                raise ValidationError({name: ["معرّف غير صالح."]})
            ids[name] = int(raw) if raw else None
        basis = request.query_params.get("basis", "residence")
        if basis not in geography.BASES:
            raise ValidationError({"basis": ["اختر residence أو birth."]})
        return Response(geography.distribution(request.user, ids["governorate"], ids["district"], basis))



# --- مراجعة طلب تعديل الملف: موافقة أو رفض بسبب ---

class RecordChangeReviewView(HrAPIView):
    def post(self, request, user_id, change_id, decision):
        user = services.staff_member(request.user, user_id)
        services.review_change(actor=request.user, user=user, change_id=change_id, approve=decision == "approve",
                               reason=str(request.data.get("reason", "")), request=request)
        record = services.record_of(user)
        return Response({**_record_payload(record, user), "person": staff_row(user, record),
                         "can_edit": services.can_change(request.user, user),
                         "can_approve": services.can_approve(request.user, user)})



# --- صندوق طلبات التعديل: كل الطلبات المعلّقة في نطاق صلاحية الموافقة ---

class ChangeInboxView(HrAPIView):
    def get(self, request):
        from . import access
        from .models import RecordChangeRequest

        if not services.holds(request.user, codes.APPROVE_RECORD) and not access._active_superuser(request.user):
            raise PermissionDenied("صندوق طلبات التعديل لمن يملك صلاحية الموافقة.")
        status = request.query_params.get("status", RecordChangeRequest.Status.PENDING).upper()
        if status not in RecordChangeRequest.Status.values:
            raise ValidationError({"status": ["PENDING أو APPROVED أو REJECTED."]})
        reach = RecordChangeRequest.objects.filter(user__in=services.staff().filter(access.people_q(request.user, codes.APPROVE_RECORD)))
        rows = (reach.filter(status=status).select_related("user__profile", "requested_by__profile", "reviewed_by__profile")
                .order_by("created_at" if status == RecordChangeRequest.Status.PENDING else "-reviewed_at")[:200])
        counts = {key: reach.filter(status=key).count() for key in RecordChangeRequest.Status.values}

        def reviewer(row):
            by = row.reviewed_by
            return {"id": by.pk, "name": by.profile.name if hasattr(by, "profile") else by.get_username()} if by else None

        return Response({"counts": counts, "results": [
            {**_change_payload(row), "person": staff_row(row.user, None), "status": row.status,
             "self_request": row.requested_by_id == row.user_id, "mine": row.requested_by_id == request.user.pk,
             "reviewed_by": reviewer(row), "reviewed_at": row.reviewed_at, "rejection_reason": row.rejection_reason}
            for row in rows]})


# --- سياسة أقسام الملف: يقرؤها الجميع، ويغيّرها المدير العام أو من يملك hr.manage_profile_policy ---

def _unit_param(raw):
    if raw in (None, "", "college"):
        return None
    if not str(raw).isdigit():
        raise ValidationError({"unit": ["معرّف وحدة غير صالح."]})
    return int(raw)


def _user_param(raw):
    if raw in (None, ""):
        return None
    if not str(raw).isdigit():
        raise ValidationError({"user": ["معرّف موظف غير صالح."]})
    return int(raw)


class PolicyView(HrAPIView):
    """?unit=<id> لقواعد وحدة بعينها، أو ?user=<id> لقواعد موظف بعينه؛ بدونهما قواعد الكلية كلها."""

    def get(self, request):
        from . import policy

        # غير المدير يعرف فقط أنه لا يدير السياسة؛ تفاصيل القواعد والوحدات لمن يديرها
        if not policy.can_manage(request.user):
            return Response({"can_manage": False})
        return Response(_policy_payload(request.user, _unit_param(request.query_params.get("unit")),
                                        _user_param(request.query_params.get("user"))))

    def put(self, request):
        from . import policy

        data = request.data if isinstance(request.data, dict) else {}
        values = data.get("modes")
        if not isinstance(values, dict):
            raise ValidationError({"modes": ["أرسل الأقسام وخياراتها."]})
        unit = _unit_param(data.get("unit"))
        person = _user_param(data.get("user"))
        policy.set_modes(actor=request.user, values=dict(values), unit=unit, user=person,
                         include_children=bool(data.get("include_children", True)), request=request)
        return Response(_policy_payload(request.user, unit, person))


def _policy_payload(user, unit=None, person=None):
    """modes: خيار كل قسم في هذا النطاق («inherit» في الوحدة = مثل الكلية). college: قواعد الكلية للمقارنة.
    units: الوحدات التي لها قواعد خاصة."""
    from apps.organisation.models import OrganisationUnit

    from . import policy
    from .models import SectionPolicy

    college_sections = policy.modes()
    from django.contrib.auth import get_user_model

    own, children = policy.stored(unit, person)
    scoped = unit is not None or person is not None
    section_modes = {key: own.get(key, "inherit" if scoped else college_sections[key]) for key in policy.SECTIONS}
    unit_ids = set(SectionPolicy.objects.filter(organisation_unit__isnull=False).values_list("organisation_unit_id", flat=True))
    units = [{"id": row.pk, "name": row.name_ar or row.name_en, "rules": SectionPolicy.objects.filter(organisation_unit=row).count()}
             for row in OrganisationUnit.objects.filter(pk__in=unit_ids)]
    # الموظفون الذين لهم قواعد خاصة (منح فردي)، ليظهروا في الشاشة ويُفتح كلٌّ منهم
    person_ids = set(SectionPolicy.objects.filter(user__isnull=False).values_list("user_id", flat=True))
    people = [{"id": row.pk, "name": _person_name(row), "username": row.username,
               "rules": SectionPolicy.objects.filter(user=row).count()}
              for row in get_user_model().objects.filter(pk__in=person_ids).select_related("profile")]
    return {"unit": unit, "user": person, "include_children": children, "modes": section_modes, "college": college_sections,
            "can_manage": policy.can_manage(user), "units": units, "people": people,
            "item_sections": [key for key, (kind, _f, _d) in policy.SECTIONS.items() if kind == "items"],
            "fields": {key: [{"name": name, "label": label, "mode": own.get(f"field:{key}.{name}")}
                             for name, label in policy.field_labels(key)]
                       for key, (kind, _f, _d) in policy.SECTIONS.items() if kind != "items"}}



def _person_name(user):
    profile = getattr(user, "profile", None)
    return (profile.name if profile is not None else "") or user.username


# --- تفاصيل الوثيقة: نسخها السابقة. والسجل الزمني لكل وثائق الموظف ---

class DocumentVersionsView(HrAPIView):
    def get(self, request, item_id, user_id=None):
        from .models import PersonalDocument, PersonalDocumentVersion

        user, _ = _person(request, user_id, "documents")
        if not PersonalDocument.objects.filter(user=user, pk=item_id).exists():
            raise NotFound("غير موجود لهذا الموظف.")

        def who(account):
            return {"id": account.pk, "name": account.profile.name if hasattr(account, "profile") else account.get_username()} if account else None

        rows = PersonalDocumentVersion.objects.filter(document_id=item_id).select_related("uploaded_by__profile", "replaced_by__profile")
        return Response([{"id": row.pk, "original_name": row.original_name, "content_type": row.content_type, "size": row.size,
                          "uploaded_at": row.uploaded_at, "uploaded_by": who(row.uploaded_by), "replaced_at": row.created_at,
                          "replaced_by": who(row.replaced_by), "verification_status": row.verification_status} for row in rows])


class DocumentHistoryView(HrAPIView):
    def get(self, request, user_id=None):
        user, _ = _person(request, user_id, "documents")
        area = request.query_params.get("area") or None
        if area is not None and area not in set(records.EVENTS.values()):
            raise ValidationError({"area": ["مجال غير معروف."]})
        return Response(records.document_history(user, area=area, viewer=request.user))


# --- الملف الوظيفي الموحّد: ملخّص كل ما يخص الموظف، بصلاحية من يرى ملفه ---

class SummaryView(HrAPIView):
    def get(self, request, user_id=None):
        from . import access, summary

        if user_id is None:
            if not services.is_eligible(request.user):
                raise NotFound("الملف الوظيفي للموظفين والتدريسيين فقط.")
            user = request.user
        else:
            user = services.staff_member(request.user, user_id)
        from . import policy

        own = user.pk == request.user.pk
        documents = (policy.mode("documents", user) != policy.Mode.HIDDEN) if own else services.can_read_documents(request.user, user)
        data = summary.of(user, documents=documents)
        # الإجازات تُعرض لصاحبها، أو لمن يملك عرض طلبات الإجازات على هذا الموظف.
        if user.pk != request.user.pk and not access.may(request.user, "leaves.view_request", user):
            data["leaves"] = None
        return Response(data)


# --- بحث الوثائق: في الموظفين الذين تصل إليهم صلاحية قراءة الوثائق فقط، بصفحات (حد أقصى 200 لكل صفحة) ---

def _paging(params):
    def number(key, default, top):
        raw = params.get(key, "")
        if raw == "":
            return default
        if not raw.isdigit() or int(raw) < 1:
            raise ValidationError({key: ["رقم غير صالح."]})
        return min(int(raw), top)
    return number("page", 1, 10_000), number("page_size", 50, 200)

class DocumentSearchView(HrAPIView):
    def get(self, request):
        import datetime

        from django.db.models import Q
        from django.utils import timezone

        from . import access, checklist
        from .models import PersonalDocument

        if not services.holds(request.user, *codes.DOCUMENT_READ_CODES) and not access._active_superuser(request.user):
            raise PermissionDenied("بحث الوثائق لمن يملك صلاحية قراءة الوثائق الشخصية.")
        params = request.query_params
        page, size = _paging(params)
        people = services.visible_staff(request.user, codes.DOCUMENT_READ_CODES).select_related("profile")
        term = params.get("q", "").strip()
        if term:
            people = people.filter(Q(username__icontains=term) | Q(profile__display_name__icontains=term)
                                   | Q(personal_record__first_name_ar__icontains=term) | Q(personal_record__surname_ar__icontains=term))
        missing = params.get("missing", "").strip()
        if missing:
            item = next((row for row in checklist.ITEMS if row[0] == missing), None)
            if item is None:
                raise ValidationError({"missing": ["بند غير معروف."]})
            # القاعدة نفسها التي تحسب بها البطاقات والنسبة: وثيقة بملف، غير مرفوضة، غير منتهية.
            lacking = people.exclude(pk__in=checklist.valid(item[2]).values("user_id")).order_by("username")
            total = lacking.count()
            rows = lacking[(page - 1) * size: page * size]
            return Response({"mode": "missing", "item": item[1], "count": total, "page": page, "page_size": size,
                             "results": [{"person": staff_row(user, None)} for user in rows]})
        docs = PersonalDocument.objects.filter(user__in=people).select_related("user__profile", "verified_by__profile")
        if params.get("kind"):
            docs = docs.filter(kind=params["kind"])
        if params.get("status") in PersonalDocument.Verification.values:
            docs = docs.filter(verification_status=params["status"])
        today = timezone.localdate()
        if params.get("expiry") == "expired":
            docs = docs.filter(expiry_date__lt=today)
        elif params.get("expiry") == "soon":
            docs = docs.filter(expiry_date__gte=today, expiry_date__lte=today + datetime.timedelta(days=60))
        for key, lookup in (("from", "updated_at__date__gte"), ("to", "updated_at__date__lte")):
            if params.get(key):
                try:
                    docs = docs.filter(**{lookup: datetime.date.fromisoformat(params[key])})
                except ValueError:
                    raise ValidationError({key: ["تاريخ غير صالح."]}) from None
        total = docs.count()
        rows = docs.order_by("-updated_at", "-pk")[(page - 1) * size: page * size]
        return Response({"mode": "documents", "count": total, "page": page, "page_size": size, "results": [
            {"id": doc.pk, "person": staff_row(doc.user, None), "kind": doc.kind, "kind_label": doc.get_kind_display(),
             "title": doc.title, "status": doc.verification_status, "expiry_date": doc.expiry_date,
             "updated_at": doc.updated_at, "has_file": bool(doc.file)} for doc in rows]})



# --- التطوير الأكاديمي: قوائم كل قسم وحفظه، وملخّص الموظف، وتقرير الموارد البشرية ---

from . import academic  # noqa: E402
from .serializers import academic_serializers  # noqa: E402


def _section(section):
    if section not in academic.SECTIONS:
        raise NotFound("قسم غير معروف.")
    return academic_serializers(section)


class AcademicItemsView(HrAPIView):
    def get(self, request, section, user_id=None):
        output, _input = _section(section)
        user, can_edit = _person(request, user_id, section)
        return Response({"results": output(academic.items_of(user, section), many=True).data, "can_edit": can_edit})

    def post(self, request, section, user_id=None):
        output, data_in = _section(section)
        user, _ = _person(request, user_id, section)
        data = data_in(data=request.data)
        data.is_valid(raise_exception=True)
        item = academic.save_item(actor=request.user, user=user, section=section, request=request, **data.validated_data)
        return Response(output(item).data, status=status.HTTP_201_CREATED)


class AcademicItemView(HrAPIView):
    def patch(self, request, section, item_id, user_id=None):
        output, data_in = _section(section)
        user, _ = _person(request, user_id, section)
        data = data_in(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        item = academic.save_item(actor=request.user, user=user, section=section, item_id=item_id, request=request,
                                  **data.validated_data)
        return Response(output(item).data)

    def delete(self, request, section, item_id, user_id=None):
        _section(section)
        user, _ = _person(request, user_id, section)
        academic.delete_item(actor=request.user, user=user, section=section, item_id=item_id, request=request)
        return Response(status=status.HTTP_204_NO_CONTENT)


class AcademicSummaryView(HrAPIView):
    def get(self, request, user_id=None):
        user, _ = _person(request, user_id, "qualifications")
        return Response(academic.summary(user))


class AcademicReportView(HrAPIView):
    def get(self, request):
        from . import access

        if not services.holds(request.user, *codes.READ_CODES) and not access._active_superuser(request.user):
            raise PermissionDenied("التقرير لمن يملك صلاحية على ملفات الموارد البشرية.")
        params = request.query_params
        unit = params.get("unit", "").strip()
        if unit and not unit.isdigit():
            raise ValidationError({"unit": ["معرّف وحدة غير صالح."]})
        specialization = params.get("specialization", "").strip()[:200]
        mode = params.get("period", "last_365")
        if mode not in ("last_365", "calendar"):
            raise ValidationError({"period": ["last_365 أو calendar."]})
        year = None
        if mode == "calendar":
            from django.utils import timezone

            raw = params.get("year", "").strip()
            if not raw.isdigit() or not (1950 <= int(raw) <= timezone.localdate().year):
                raise ValidationError({"year": ["سنة غير صالحة."]})
            year = int(raw)
        return Response(academic.report(services.visible_staff(request.user), unit=int(unit) if unit else None,
                                        subtree=params.get("subtree") == "1", specialization=specialization,
                                        period=academic.report_period(mode, year)))
