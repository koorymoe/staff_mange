from django.db.models import Exists, OuterRef
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, extend_schema_view
from rest_framework import viewsets
from rest_framework.exceptions import ValidationError

from .models import AdministrativeDivision, AdministrativeDivisionType, Continent, Country, Locality
from .serializers import (
    AdministrativeDivisionSerializer,
    AdministrativeDivisionTypeSerializer,
    ContinentSerializer,
    CountrySerializer,
    LocalitySerializer,
)

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
NOT_FOUND = OpenApiResponse(description="No such record.")
BAD_FILTER = OpenApiResponse(description="A filter value is not a whole number.")


def geo_schema(name, serializer, *, parameters=(), description=None):
    return extend_schema_view(
        list=extend_schema(
            summary=f"List {name}",
            description=description,
            parameters=list(parameters),
            responses={200: serializer(many=True), 401: UNAUTHENTICATED, **({400: BAD_FILTER} if parameters else {})},
        ),
        retrieve=extend_schema(
            summary=f"One of the {name}", responses={200: serializer, 401: UNAUTHENTICATED, 404: NOT_FOUND}
        ),
    )


def id_filter(name, description):
    return OpenApiParameter(name, int, description=description)


def query_id(request, name):
    value = request.query_params.get(name)
    if not value:
        return None
    if not (value.isascii() and value.isdigit()):
        raise ValidationError({name: "يجب أن تكون القيمة رقمًا صحيحًا."})
    return int(value)


@geo_schema("continents", ContinentSerializer)
class ContinentViewSet(viewsets.ReadOnlyModelViewSet):
    queryset = Continent.objects.all()
    serializer_class = ContinentSerializer


@geo_schema("countries", CountrySerializer, parameters=[id_filter("continent", "Only countries of this continent.")])
class CountryViewSet(viewsets.ReadOnlyModelViewSet):
    queryset = Country.objects.all()
    serializer_class = CountrySerializer

    def get_queryset(self):
        queryset = super().get_queryset()
        continent = query_id(self.request, "continent")
        return queryset.filter(continent_id=continent) if continent is not None else queryset


@geo_schema("administrative division types", AdministrativeDivisionTypeSerializer)
class AdministrativeDivisionTypeViewSet(viewsets.ReadOnlyModelViewSet):
    queryset = AdministrativeDivisionType.objects.all()
    serializer_class = AdministrativeDivisionTypeSerializer


@geo_schema(
    "administrative divisions",
    AdministrativeDivisionSerializer,
    parameters=[
        id_filter("country", "Top-level divisions of this country. Ignored when `parent` is given."),
        id_filter("parent", "Direct children of this division, at any depth."),
    ],
    description="Without `country` or `parent` the list is empty: every picker request must be scoped.",
)
class AdministrativeDivisionViewSet(viewsets.ReadOnlyModelViewSet):
    serializer_class = AdministrativeDivisionSerializer

    def get_queryset(self):
        queryset = AdministrativeDivision.objects.select_related("division_type").annotate(
            has_children=Exists(AdministrativeDivision.objects.filter(parent=OuterRef("pk"), is_active=True))
        )
        if self.action != "list":
            return queryset
        # --- المعطّل لا يظهر في قوائم الاختيار؛ ما سُجّل عليه سابقاً يبقى ويُقرأ بمعرّفه ---
        queryset = queryset.filter(is_active=True)
        parent = query_id(self.request, "parent")
        if parent is not None:
            return queryset.filter(parent_id=parent)
        country = query_id(self.request, "country")
        if country is not None:
            return queryset.filter(country_id=country, parent__isnull=True)
        return queryset.none()


@geo_schema(
    "localities", LocalitySerializer, parameters=[id_filter("administrative_division", "Only localities of this division.")]
)
class LocalityViewSet(viewsets.ReadOnlyModelViewSet):
    queryset = Locality.objects.all()
    serializer_class = LocalitySerializer

    def get_queryset(self):
        queryset = super().get_queryset()
        division = query_id(self.request, "administrative_division")
        return queryset.filter(administrative_division_id=division) if division is not None else queryset
