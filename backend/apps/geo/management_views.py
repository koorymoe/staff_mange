from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Count, Q
from rest_framework import status
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.parsers import FormParser, JSONParser, MultiPartParser
from rest_framework.response import Response
from rest_framework.views import APIView

from . import division_admin as management
from .models import AdministrativeDivision, Country, CountryAdministrativeLevel


def _translate(error):
    if isinstance(error, DjangoPermissionDenied):
        return PermissionDenied(str(error))
    if isinstance(error, DjangoValidationError):
        return ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages})
    return error


class GeoManageView(APIView):
    def initial(self, request, *args, **kwargs):
        super().initial(request, *args, **kwargs)
        management.require_manager(request.user)

    def handle_exception(self, exc):
        return super().handle_exception(_translate(exc))


def _usage(ids):
    """عدد الملفات والعناوين المرتبطة بكل تقسيم، حتى يرى المدير أثر التعطيل قبل فعله."""
    from apps.hr.models import PersonalRecord
    from apps.profile.models import ProfileAddress

    counts = {pk: 0 for pk in ids}
    for field in ("birth_governorate_id", "birth_district_id"):
        for row in PersonalRecord.objects.filter(**{f"{field}__in": ids}).values(field).annotate(n=Count("pk")):
            counts[row[field]] += row["n"]
    for row in ProfileAddress.objects.filter(administrative_division_id__in=ids).values("administrative_division_id").annotate(n=Count("pk")):
        counts[row["administrative_division_id"]] += row["n"]
    return counts


def _row(division, usage):
    return {
        "id": division.pk, "code": division.code, "name_ar": division.name_ar, "name_en": division.name_en,
        "is_active": division.is_active, "parent": division.parent_id,
        "type": getattr(division.division_type, "code", None), "type_name": getattr(division.division_type, "name_ar", ""),
        "children": division.children_total, "active_children": division.children_active, "usage": usage.get(division.pk, 0),
    }


def _country(request):
    raw = request.query_params.get("country") or request.data.get("country") if hasattr(request, "data") else None
    country = Country.objects.filter(pk=raw).first() if raw and str(raw).isdigit() else Country.objects.filter(code="IQ").first()
    if country is None:
        raise NotFound("لا توجد دولة.")
    return country


# --- الشجرة: أبناء تقسيم (أو المستوى الأعلى) مع الفعّال والمعطّل وعدد الأبناء والاستخدام ---

class TreeView(GeoManageView):
    def get(self, request):
        country = _country(request)
        parent = request.query_params.get("parent")
        rows = AdministrativeDivision.objects.filter(country=country).select_related("division_type").annotate(
            children_total=Count("children", distinct=True),
            children_active=Count("children", filter=Q(children__is_active=True), distinct=True))
        rows = rows.filter(parent_id=int(parent)) if parent and parent.isdigit() else rows.filter(parent__isnull=True)
        search = request.query_params.get("search", "").strip()
        if search:
            rows = AdministrativeDivision.objects.filter(country=country).filter(
                Q(name_ar__icontains=search) | Q(name_en__icontains=search) | Q(code__icontains=search)
            ).select_related("division_type").annotate(
                children_total=Count("children", distinct=True),
                children_active=Count("children", filter=Q(children__is_active=True), distinct=True))[:50]
        rows = list(rows.order_by("name_ar") if not search else rows)
        usage = _usage([row.pk for row in rows])
        levels = list(CountryAdministrativeLevel.objects.filter(country=country).select_related("division_type").order_by("depth")
                      .values("depth", "division_type__code", "division_type__name_ar"))
        trail = []
        if parent and parent.isdigit():
            node = AdministrativeDivision.objects.filter(pk=int(parent)).first()
            while node is not None:
                trail.insert(0, {"id": node.pk, "name_ar": node.name_ar, "code": node.code})
                node = node.parent
        totals = {level["division_type__code"]: AdministrativeDivision.objects.filter(
            country=country, division_type__code=level["division_type__code"]).aggregate(
            total=Count("pk"), active=Count("pk", filter=Q(is_active=True))) for level in levels}
        return Response({"country": {"id": country.pk, "code": country.code, "name_ar": country.name_ar},
                         "levels": levels, "trail": trail, "totals": totals,
                         "results": [_row(row, usage) for row in rows]})


class DivisionsView(GeoManageView):
    def post(self, request):
        country = _country(request)
        parent_id = request.data.get("parent")
        parent = AdministrativeDivision.objects.filter(pk=parent_id, country=country).first() if parent_id else None
        if parent_id and parent is None:
            raise ValidationError({"parent": ["التقسيم الأعلى غير موجود."]})
        name_ar = str(request.data.get("name_ar", "")).strip()
        if not name_ar:
            raise ValidationError({"name_ar": ["الاسم بالعربية مطلوب."]})
        division = management.create_division(actor=request.user, country=country, parent=parent, name_ar=name_ar,
                                              name_en=str(request.data.get("name_en", "")), code=str(request.data.get("code", "")),
                                              request=request)
        return Response({"id": division.pk, "code": division.code}, status=status.HTTP_201_CREATED)


class DivisionView(GeoManageView):
    def _division(self, pk):
        division = AdministrativeDivision.objects.select_related("parent", "country").filter(pk=pk).first()
        if division is None:
            raise NotFound("التقسيم غير موجود.")
        return division

    def patch(self, request, pk):
        division = self._division(pk)
        if "is_active" in request.data:
            _, affected = management.set_active(actor=request.user, division=division, active=bool(request.data["is_active"]),
                                                request=request)
            return Response({"id": division.pk, "affected": affected})
        management.update_division(actor=request.user, division=division, name_ar=request.data.get("name_ar"),
                                   name_en=request.data.get("name_en"), request=request)
        return Response({"id": division.pk})


class MoveView(DivisionView):
    def post(self, request, pk):
        division = self._division(pk)
        target = request.data.get("parent")
        parent = self._division(target) if target else None
        management.move_division(actor=request.user, division=division, parent=parent, request=request)
        return Response({"id": division.pk, "code": division.code})


# --- الاستيراد: preview يعرض الفرق ولا يغيّر شيئاً، apply يطبّق الملف نفسه ذرياً ---

class ImportView(GeoManageView):
    parser_classes = [MultiPartParser, FormParser, JSONParser]

    def post(self, request, stage):
        upload = request.FILES.get("file")
        if upload is None:
            raise ValidationError({"file": ["أرفق ملف CSV أو XLSX."]})
        country = _country(request)
        rows = management.read_table(upload)
        if stage == "preview":
            return Response(management.plan_import(country, rows))
        if stage == "apply":
            return Response(management.apply_import(actor=request.user, country=country, rows=rows, request=request))
        raise NotFound()


class CanManageView(APIView):
    def get(self, request):
        return Response({"can_manage": management.can_manage(request.user)})


# --- الخريطة الإحصائية الموحّدة: /api/geo/stats/<source>/ ---

class GeoStatsView(APIView):
    def handle_exception(self, exc):
        from django.core.exceptions import ObjectDoesNotExist

        if isinstance(exc, ObjectDoesNotExist):
            exc = NotFound(str(exc))
        return super().handle_exception(_translate(exc))

    def get(self, request, source):
        from .stats import statistics

        ids = {}
        for name in ("governorate", "district"):
            raw = request.query_params.get(name, "").strip()
            if raw and not raw.isdigit():
                raise ValidationError({name: ["معرّف غير صالح."]})
            ids[name] = int(raw) if raw else None
        return Response(statistics(request.user, source, ids["governorate"], ids["district"]))
