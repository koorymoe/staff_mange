import mimetypes
from pathlib import Path

from django.core.exceptions import ValidationError as DjangoValidationError
from django.http import FileResponse, Http404
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, extend_schema_view
from rest_framework import mixins, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.parsers import FormParser, MultiPartParser
from rest_framework.response import Response

from core.query_params import query_bool

from . import services
from .models import Document, DocumentType
from .serializers import DocumentSerializer, DocumentTypeSerializer, DocumentUploadSerializer, ReviewSerializer

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
NOT_FOUND = OpenApiResponse(description="No such document, or not one this account may view.")
REFUSED = OpenApiResponse(description="The authorization engine refused the action.")
INVALID = OpenApiResponse(description="The input, or the document's state, does not allow it.")


def _invalid(error):
    if hasattr(error, "error_dict"):
        return ValidationError(error.message_dict)
    return ValidationError({"detail": error.messages})


class DocumentPagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


@extend_schema_view(
    list=extend_schema(summary="Active document types", responses={200: DocumentTypeSerializer(many=True), 401: UNAUTHENTICATED}),
)
class DocumentTypeViewSet(mixins.ListModelMixin, viewsets.GenericViewSet):

    queryset = DocumentType.objects.filter(is_active=True)
    serializer_class = DocumentTypeSerializer
    pagination_class = None


ACTION_RESPONSES = {200: DocumentSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND}


@extend_schema_view(
    list=extend_schema(
        summary="Documents this account may view",
        parameters=[
            OpenApiParameter("mine", bool, description="Only this account's own documents (still only those it may view)."),
            OpenApiParameter("is_active", bool, description="Active or archived only; omitted returns both."),
            OpenApiParameter("verification_status", str, enum=Document.VerificationStatus.values),
        ],
        responses={200: DocumentSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED},
    ),
    retrieve=extend_schema(summary="One document", responses={200: DocumentSerializer, 401: UNAUTHENTICATED, 404: NOT_FOUND}),
)
class DocumentViewSet(mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):

    serializer_class = DocumentSerializer
    pagination_class = DocumentPagination

    def get_queryset(self):
        queryset = services.visible_documents(
            self.request.user, Document.objects.select_related("document_type", "verified_by__profile")
        )
        if self.action != "list":
            return queryset
        if query_bool(self.request, "mine"):
            profile = getattr(self.request.user, "profile", None)
            queryset = queryset.filter(profile=profile) if profile is not None else queryset.none()
        is_active = query_bool(self.request, "is_active")
        if is_active is not None:
            queryset = queryset.filter(is_active=is_active)
        status_filter = self.request.query_params.get("verification_status")
        if status_filter:
            if status_filter not in Document.VerificationStatus.values:
                raise ValidationError({"verification_status": "القيم المقبولة: " + "، ".join(Document.VerificationStatus.values)})
            queryset = queryset.filter(verification_status=status_filter)
        return queryset

    def get_parsers(self):
        if getattr(self, "action", None) == "create":
            return [MultiPartParser(), FormParser()]
        return super().get_parsers()

    @extend_schema(
        summary="Upload one of this account's documents",
        request={"multipart/form-data": DocumentUploadSerializer},
        responses={201: DocumentSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED},
    )
    def create(self, request):
        upload = DocumentUploadSerializer(data=request.data)
        upload.is_valid(raise_exception=True)
        profile = getattr(request.user, "profile", None)
        if profile is None:
            raise ValidationError({"detail": "لا يوجد ملف شخصي لهذا الحساب."})
        try:
            document = services.create_document(profile=profile, actor=request.user, request=request._request, **upload.validated_data)
        except DjangoValidationError as error:
            raise _invalid(error) from error
        return Response(self.get_serializer(document).data, status=status.HTTP_201_CREATED)

    @extend_schema(
        summary="Download the document's file",
        responses={(200, "application/octet-stream"): OpenApiResponse(description="The file, as an attachment."),
                   401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND},
    )
    @action(detail=True, methods=["get"])
    def file(self, request, pk=None):
        document = self.get_object()
        try:
            handle, document = services.open_file(document=document, actor=request.user, request=request._request)
        except services.FileMissing as missing:
            raise Http404("ملف المستند غير موجود.") from missing
        name = document.file.name
        response = FileResponse(
            handle, as_attachment=True, filename=f"document-{document.pk}{Path(name).suffix}",
            content_type=mimetypes.guess_type(name)[0] or "application/octet-stream",
        )
        response["Cache-Control"] = "private, no-store"
        response["X-Content-Type-Options"] = "nosniff"
        return response

    def _act(self, request, operation, **extra):
        document = self.get_object()
        try:
            document = operation(document=document, actor=request.user, request=request._request, **extra)
        except DjangoValidationError as error:
            raise _invalid(error) from error
        return Response(self.get_serializer(document).data)

    @staticmethod
    def _note(request):
        review = ReviewSerializer(data=request.data)
        review.is_valid(raise_exception=True)
        return review.validated_data["note"]

    @extend_schema(summary="Verify a pending document", request=ReviewSerializer, responses=ACTION_RESPONSES)
    @action(detail=True, methods=["post"])
    def verify(self, request, pk=None):
        return self._act(request, services.verify_document, note=self._note(request))

    @extend_schema(summary="Reject a pending document", request=ReviewSerializer, responses=ACTION_RESPONSES)
    @action(detail=True, methods=["post"])
    def reject(self, request, pk=None):
        return self._act(request, services.reject_document, note=self._note(request))

    @extend_schema(summary="Archive a document", request=None, responses=ACTION_RESPONSES)
    @action(detail=True, methods=["post"])
    def archive(self, request, pk=None):
        return self._act(request, services.archive_document)

    @extend_schema(summary="Restore an archived document", request=None, responses=ACTION_RESPONSES)
    @action(detail=True, methods=["post"])
    def restore(self, request, pk=None):
        return self._act(request, services.restore_document)
