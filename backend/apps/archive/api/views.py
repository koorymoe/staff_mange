import uuid
from pathlib import Path

from django.core.exceptions import ValidationError as DjangoValidationError
from django.http import FileResponse
from rest_framework import mixins, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import ValidationError
from rest_framework.parsers import MultiPartParser
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.authorization import engine
from apps.organisation.models import OrganisationUnit

from .. import codes
from ..models import ArchiveFile, ArchiveLetter, Direction
from ..services import catalogs, files, history, letters, lifecycle, numbering, settings
from ..uploads import limit_archive_uploads
from .base import ArchiveAPIMixin
from .errors import UploadTooLarge
from .filters import filter_letters
from .serializers import (
    CATALOG_SERIALIZERS, AttachmentPolicyInputSerializer, AttachmentPolicyOutputSerializer, EventSerializer,
    NumberingPolicySerializer, NumberingPublishSerializer, ArchiveInputSerializer, RestoreInputSerializer, DraftInputSerializer, FileSummarySerializer, LetterDetailSerializer, LetterListSerializer, PreviewInputSerializer,
    RegisterInputSerializer, UpdateInputSerializer,
)


def _detail(letter):
    current = letter.files.filter(is_current=True).select_related("uploaded_by__profile")
    return LetterDetailSerializer(letter, context={"files": list(current)}).data


def _valid(serializer_class, data, **kwargs):
    serializer = serializer_class(data=data, **kwargs)
    serializer.is_valid(raise_exception=True)
    return serializer.validated_data


# --- استقبال الملف: الحد ثم الصلاحية ثم قراءة الطلب ---

def _receive(request, *, letter_id, code, extra=()):
    handler = limit_archive_uploads(request._request)
    files.authorize_upload(actor=request.user, letter_id=letter_id, code=code, request=request)
    data = request.data
    if handler.exceeded:
        raise UploadTooLarge()
    errors = {name: ["حقل غير مسموح."] for name in sorted(set(data) - {"file", "upload_id", *extra})}
    uploads = request.FILES.getlist("file")
    if len(uploads) != 1:
        errors["file"] = ["أرسل ملفاً واحداً."]
    try:
        upload_id = uuid.UUID(str(data.get("upload_id", "")))
    except ValueError:
        upload_id = None
        errors["upload_id"] = ["معرّف رفع غير صالح."]
    if errors:
        raise ValidationError(errors)
    return uploads[0], upload_id, data


def _source(data):
    """مصدر المرفق: رفع ملف (الافتراضي) أو مسح ضوئي بتفاصيل محددة متحقق منها."""
    from ..services.scan import clean_details

    source = data.get("source") or ArchiveFile.Source.UPLOAD
    if source == ArchiveFile.Source.UPLOAD:
        if data.get("scan"):
            raise ValidationError({"scan": ["تفاصيل المسح للمرفق الممسوح فقط."]})
        return source, {}
    if source != ArchiveFile.Source.SCAN:
        raise ValidationError({"source": ["مصدر غير معروف."]})
    try:
        return source, clean_details(data.get("scan", ""))
    except DjangoValidationError as error:
        raise ValidationError(error.message_dict) from error


def _upload_status(upload_id, user):
    existed = ArchiveFile.objects.filter(upload_id=upload_id, uploaded_by_id=user.pk).exists()
    return status.HTTP_200_OK if existed else status.HTTP_201_CREATED


def _safe_name(name):
    cleaned = "".join(char for char in Path(name or "").name if ord(char) >= 32 and char not in '\\/"')
    return cleaned.strip() or "attachment"


class LetterViewSet(ArchiveAPIMixin, mixins.ListModelMixin, viewsets.GenericViewSet):
    serializer_class = LetterListSerializer
    lookup_value_regex = r"[0-9]{1,18}"
    http_method_names = ["get", "post", "patch", "head", "options"]

    def get_queryset(self):
        return filter_letters(letters.visible_letters(self.request.user), self.request.query_params)

    def get_serializer_context(self):
        return {**super().get_serializer_context(), "search": (self.request.query_params.get("search") or "").strip()}

    def retrieve(self, request, pk=None):
        letter = letters.require_view(request.user, ArchiveLetter(pk=int(pk)), request)
        current = list(files.current_files(request.user, letter).select_related("uploaded_by__profile"))
        return Response(LetterDetailSerializer(letter, context={"files": current}).data)

    # --- المسودة ---
    def create(self, request):
        data = dict(_valid(DraftInputSerializer, request.data))
        request_id = data.pop("client_request_id")
        existed = ArchiveLetter.objects.filter(client_request_id=request_id, created_by_id=request.user.pk).exists()
        letter = letters.create_draft(actor=request.user, client_request_id=request_id, request=request, **data)
        return Response(_detail(letter), status=status.HTTP_200_OK if existed else status.HTTP_201_CREATED)

    # --- التعديل ---
    def partial_update(self, request, pk=None):
        fields = _valid(UpdateInputSerializer, request.data, partial=True)
        letter = letters.update_letter(actor=request.user, letter=ArchiveLetter(pk=int(pk)), request=request,
                                       **fields)
        return Response(_detail(letter))

    # --- التسجيل ---
    @action(detail=True, methods=["post"])
    def register(self, request, pk=None):
        data = _valid(RegisterInputSerializer, request.data)
        letter = letters.register_letter(actor=request.user, letter=ArchiveLetter(pk=int(pk)), request=request,
                                         manual_number=data.get("manual_number"),
                                         confirm_duplicate=data.get("confirm_duplicate", False))
        return Response(_detail(letter))

    # --- الأرشفة والاسترجاع ---
    @action(detail=True, methods=["post"])
    def archive(self, request, pk=None):
        data = _valid(ArchiveInputSerializer, request.data)
        letter = lifecycle.archive_letter(actor=request.user, letter=ArchiveLetter(pk=int(pk)), request=request,
                                          note=data["note"])
        return Response(_detail(letter))

    @action(detail=True, methods=["post"])
    def restore(self, request, pk=None):
        data = _valid(RestoreInputSerializer, request.data)
        letter = lifecycle.restore_letter(actor=request.user, letter=ArchiveLetter(pk=int(pk)), request=request,
                                          reason=data["reason"])
        return Response(_detail(letter))

    # --- سجل الأحداث ---
    @action(detail=True, methods=["get"])
    def events(self, request, pk=None):
        return Response(EventSerializer(history.letter_events(request.user, int(pk)), many=True).data)

    # --- مرفقات الكتاب ---
    @action(detail=True, methods=["get", "post"], url_path="files", parser_classes=[MultiPartParser])
    def attachments(self, request, pk=None):
        if request.method == "GET":
            history = request.query_params.get("history") in ("1", "true")
            rows = files.letter_files(request.user, int(pk), history=history)
            rows = rows.select_related("uploaded_by__profile").order_by("created_at", "pk")
            return Response(FileSummarySerializer(rows, many=True).data)
        upload, upload_id, data = _receive(request, letter_id=int(pk), code=codes.ADD_FILE, extra=("source", "scan"))
        answer = _upload_status(upload_id, request.user)
        source, details = _source(data)
        record = files.add_file(actor=request.user, letter=ArchiveLetter(pk=int(pk)), upload=upload,
                                upload_id=upload_id, request=request, source=source, source_details=details)
        return Response(FileSummarySerializer(record).data, status=answer)


class FileViewSet(ArchiveAPIMixin, viewsets.GenericViewSet):
    lookup_value_regex = r"[0-9]{1,18}"

    @action(detail=True, methods=["post"], parser_classes=[MultiPartParser])
    def replace(self, request, pk=None):
        attachment = files.visible_file(request.user, int(pk))
        upload, upload_id, data = _receive(request, letter_id=attachment.letter_id, code=codes.REPLACE_FILE,
                                           extra=("reason", "source", "scan"))
        answer = _upload_status(upload_id, request.user)
        source, details = _source(data)
        record = files.replace_file(actor=request.user, attachment=attachment, upload=upload, upload_id=upload_id,
                                    reason=data.get("reason", ""), request=request, source=source, source_details=details)
        return Response(FileSummarySerializer(record).data, status=answer)

    # --- التنزيل الخاص ---
    @action(detail=True, methods=["get"])
    def content(self, request, pk=None):
        handle, record = files.open_file(actor=request.user, file_id=int(pk), request=request)
        response = FileResponse(handle, as_attachment=True, filename=_safe_name(record.original_name),
                                content_type=record.content_type)
        response["Cache-Control"] = "private, no-store"
        response["X-Content-Type-Options"] = "nosniff"
        return response


class NumberPreviewView(ArchiveAPIMixin, APIView):

    def get(self, request, direction):
        data = _valid(PreviewInputSerializer, request.query_params)
        number = letters.preview_number(actor=request.user, direction=direction, request=request,
                                        owning_unit=data.get("owning_unit"), letter_date=data.get("letter_date"))
        return Response({"direction": direction, "next": number, "reserved": False})


# --- سياسة المرفقات ---

class AttachmentPolicyView(ArchiveAPIMixin, APIView):
    http_method_names = ["get", "put", "head", "options"]

    def get(self, request):
        policy = settings.read_attachment_policy(actor=request.user, request=request)
        return Response(AttachmentPolicyOutputSerializer(policy).data)

    def put(self, request):
        data = _valid(AttachmentPolicyInputSerializer, request.data)
        policy = settings.update_attachment_policy(actor=request.user, request=request, **data)
        return Response(AttachmentPolicyOutputSerializer(policy).data)


# --- سياسات الترقيم ---

class NumberingPolicyListView(ArchiveAPIMixin, APIView):

    def get(self, request):
        rows = numbering.policy_history(actor=request.user, request=request).select_related("created_by__profile")
        return Response(NumberingPolicySerializer(rows, many=True).data)


class NumberingPublishView(ArchiveAPIMixin, APIView):

    def post(self, request, direction):
        data = _valid(NumberingPublishSerializer, request.data)
        policy = numbering.publish_policy(actor=request.user, direction=direction, request=request, **data)
        return Response(NumberingPolicySerializer(policy).data, status=status.HTTP_201_CREATED)


# --- الكتالوجات ---

class CatalogView(ArchiveAPIMixin, APIView):

    def get(self, request, kind):
        include_inactive = request.query_params.get("include_inactive") in ("1", "true")
        rows = catalogs.catalog_rows(actor=request.user, catalog_name=kind, include_inactive=include_inactive,
                                     request=request)
        return Response(CATALOG_SERIALIZERS[kind][1](rows.order_by("pk"), many=True).data)

    def post(self, request, kind):
        data = _valid(CATALOG_SERIALIZERS[kind][0], request.data)
        row = catalogs.save_catalog_row(actor=request.user, catalog_name=kind, request=request, **data)
        return Response(CATALOG_SERIALIZERS[kind][1](row).data, status=status.HTTP_201_CREATED)


class CatalogItemView(ArchiveAPIMixin, APIView):
    http_method_names = ["patch", "options"]

    def patch(self, request, kind, row_id):
        data = _valid(CATALOG_SERIALIZERS[kind][0], request.data, partial=True)
        row = catalogs.save_catalog_row(actor=request.user, catalog_name=kind, row_id=int(row_id), request=request,
                                       **data)
        return Response(CATALOG_SERIALIZERS[kind][1](row).data)


DIRECTIONS = "|".join(Direction.values)
CATALOG_KINDS = "|".join(catalogs.CATALOGS)


# --- خيارات الواجهة ---

class OptionsView(ArchiveAPIMixin, APIView):

    def get(self, request):
        # المدير العام يتجاوز المحرك في كل قرار، فتُعرض له كل الرموز كي تظهر له كل الأقسام والأزرار.
        if getattr(request.user, "is_superuser", False):
            held = sorted(codes.ARCHIVE_CODES)
        else:
            held = sorted(set(engine.held_codes(request.user)) & set(codes.ARCHIVE_CODES))
        active = OrganisationUnit.objects.filter(is_active=True, structure_version__is_active=True)
        units = {}
        for direction, code in letters.REGISTER_CODES.items():
            rows = engine.scope_queryset(request.user, code, active) if code in held else active.none()
            units[direction] = [
                {"id": unit.pk, "name": unit.name_ar or unit.name_en, "parent": unit.parent_id,
                 "organisation": unit.structure_version.organisation_id}
                for unit in rows.select_related("structure_version").order_by("name_ar", "pk")
            ]
        return Response({"codes": held, "units": units})
