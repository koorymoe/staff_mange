from django.db.models import Prefetch, Q
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, extend_schema_view
from rest_framework import viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.response import Response

from .models import Institution, InstitutionLeadership, InstitutionLeadershipPosition, InstitutionType
from .serializers import (
    InstitutionLeadershipPositionSerializer,
    InstitutionLeadershipSerializer,
    InstitutionSerializer,
    InstitutionTypeSerializer,
)

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
NOT_FOUND = OpenApiResponse(description="No such record.")
BAD_FILTER = OpenApiResponse(description="A filter value has the wrong type.")
BOOLEANS = {"true": True, "1": True, "yes": True, "false": False, "0": False, "no": False}


def query_id(request, name):
    value = request.query_params.get(name)
    if not value:
        return None
    if not (value.isascii() and value.isdigit()):
        raise ValidationError({name: "يجب أن تكون القيمة رقمًا صحيحًا."})
    return int(value)


def query_bool(request, name):
    value = request.query_params.get(name)
    if value is None:
        return None
    if value.lower() not in BOOLEANS:
        raise ValidationError({name: "القيم المقبولة: true أو false."})
    return BOOLEANS[value.lower()]


class InstitutionPagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


def lookup_schema(name, serializer):
    return extend_schema_view(
        list=extend_schema(summary=f"List {name}", responses={200: serializer(many=True), 401: UNAUTHENTICATED}),
        retrieve=extend_schema(
            summary=f"One of the {name}", responses={200: serializer, 401: UNAUTHENTICATED, 404: NOT_FOUND}
        ),
    )


@lookup_schema("institution types", InstitutionTypeSerializer)
class InstitutionTypeViewSet(viewsets.ReadOnlyModelViewSet):
    queryset = InstitutionType.objects.all()
    serializer_class = InstitutionTypeSerializer


@lookup_schema("leadership positions", InstitutionLeadershipPositionSerializer)
class InstitutionLeadershipPositionViewSet(viewsets.ReadOnlyModelViewSet):
    queryset = InstitutionLeadershipPosition.objects.all()
    serializer_class = InstitutionLeadershipPositionSerializer


@extend_schema_view(
    list=extend_schema(
        summary="Search institutions",
        parameters=[
            OpenApiParameter("search", str, description="Matches the Arabic or English name or any alias."),
            OpenApiParameter("institution_type", int, description="Only institutions of this type."),
            OpenApiParameter("country", int, description="Only institutions in this Geo country."),
            OpenApiParameter("is_active", bool, description="Active or inactive only; omitted returns both."),
        ],
        responses={200: InstitutionSerializer(many=True), 400: BAD_FILTER, 401: UNAUTHENTICATED},
    ),
    retrieve=extend_schema(
        summary="One institution", responses={200: InstitutionSerializer, 401: UNAUTHENTICATED, 404: NOT_FOUND}
    ),
    current_leadership=extend_schema(
        summary="The institution's current leaders",
        responses={200: InstitutionLeadershipSerializer(many=True), 401: UNAUTHENTICATED, 404: NOT_FOUND},
    ),
    leadership_history=extend_schema(
        summary="Every leadership term of the institution, newest first",
        responses={200: InstitutionLeadershipSerializer(many=True), 401: UNAUTHENTICATED, 404: NOT_FOUND},
    ),
)
class InstitutionViewSet(viewsets.ReadOnlyModelViewSet):
    serializer_class = InstitutionSerializer
    pagination_class = InstitutionPagination
    lookup_value_regex = r"\d+"

    def get_queryset(self):
        queryset = Institution.objects.select_related(
            "institution_type", "country", "administrative_division", "locality"
        ).prefetch_related(
            "aliases",
            Prefetch("leaderships", queryset=InstitutionLeadership.objects.select_related("position")),
        )
        if self.action != "list":
            return queryset

        search = self.request.query_params.get("search", "").strip()
        if search:
            queryset = queryset.filter(
                Q(name_ar__icontains=search) | Q(name_en__icontains=search) | Q(aliases__alias__icontains=search)
            ).distinct()
        institution_type = query_id(self.request, "institution_type")
        if institution_type is not None:
            queryset = queryset.filter(institution_type_id=institution_type)
        country = query_id(self.request, "country")
        if country is not None:
            queryset = queryset.filter(country_id=country)
        is_active = query_bool(self.request, "is_active")
        if is_active is not None:
            queryset = queryset.filter(is_active=is_active)
        return queryset

    @action(detail=True, url_path="current-leadership", pagination_class=None)
    def current_leadership(self, request, pk=None):
        institution = self.get_object()
        return Response(InstitutionLeadershipSerializer(institution.current_leadership, many=True).data)

    @action(detail=True, url_path="leadership-history", pagination_class=None)
    def leadership_history(self, request, pk=None):
        history = self.get_object().leaderships.select_related("position").order_by("-start_date")
        return Response(InstitutionLeadershipSerializer(history, many=True).data)
