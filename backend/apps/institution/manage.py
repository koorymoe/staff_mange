from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db import transaction
from django.db.models import Count, Q
from rest_framework import status
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.geo.models import AdministrativeDivision

from . import directory
from .models import Institution, InstitutionAlias, InstitutionType
from .normalize import normalize
from .services import create_institution, update_institution

MANAGE = "institution.manage_institutions"


def can_manage(actor):
    if not (actor and actor.is_authenticated and actor.is_active):
        return False
    if actor.is_superuser:
        return True
    from apps.authorization import engine

    return MANAGE in set(engine.held_codes(actor))


def _invalid(error):
    return ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages})


def _ids(raw, name):
    values = [part.strip() for part in str(raw or "").split(",") if part.strip()]
    if any(not value.isdigit() for value in values):
        raise ValidationError({name: ["معرّف غير صالح."]})
    return [int(value) for value in values]


def _division(raw):
    if raw in (None, ""):
        return None
    division = AdministrativeDivision.objects.filter(pk=raw, is_active=True).first()
    if division is None:
        raise ValidationError({"administrative_division": ["تقسيم إداري غير موجود أو معطّل."]})
    return division


def _row(item, governorate_names=None):
    division = item.administrative_division
    return {"id": item.pk, "name_ar": item.name_ar, "name_en": item.name_en, "is_active": item.is_active, "parent": item.parent_id,
            "type": {"id": item.institution_type_id, "name": item.institution_type.name_ar if item.institution_type_id else ""},
            "children": item.children_total, "active_children": item.children_active,
            "administrative_division": None if division is None else {"id": division.pk, "name_ar": division.name_ar},
            "governorate": (governorate_names or {}).get(item.pk),
            "aliases": [{"id": alias.pk, "alias": alias.alias} for alias in item.aliases.all()]}


def _check_name(name, parent_id, exclude_pk=None, confirm_similar=False):
    """تطابق مؤكد = رفض دائماً (لا يتجاوزه confirm_similar). تشابه = رفض بقائمة المتشابهات ما لم يؤكد المستخدم."""
    exact, close = directory.name_conflicts(name, parent_id, exclude_pk)
    if exact:
        raise ValidationError({"name_ar": [f"الاسم مسجّل مسبقاً تحت الجهة نفسها: «{exact[0]['name_ar']}»."], "code": ["duplicate"],
                               "matches": exact})
    if close and not confirm_similar:
        raise ValidationError({"name_ar": ["توجد أسماء متشابهة تحت الجهة نفسها؛ تأكد أنها جهة مختلفة ثم أكّد الحفظ."],
                               "code": ["similar"], "matches": close,
                               "similar_names": [match["name_ar"] if match["matched"] == match["name_ar"]
                                                 else f"{match['name_ar']} (تطابق مع «{match['matched']}»)" for match in close]})


def _truthy(value):
    return str(value).lower() in ("1", "true", "yes", "on")


# --- قائمة اختيار خفيفة للجهات الفعّالة فعلاً (هي وكل ما فوقها فعّال)، مع بحث وتصفية ---

class ChoicesView(APIView):
    def get(self, request):
        params = request.query_params
        rows = list(Institution.objects.select_related("institution_type", "parent").prefetch_related("aliases").order_by("name_ar"))
        active = directory.effectively_active({row.pk: {"pk": row.pk, "parent_id": row.parent_id, "is_active": row.is_active} for row in rows})
        rows = [row for row in rows if row.pk in active]
        types = set(_ids(params.get("type"), "type"))
        if types:
            rows = [row for row in rows if row.institution_type_id in types]
        if params.get("parent"):
            parents = set(_ids(params.get("parent"), "parent"))
            rows = [row for row in rows if row.parent_id in parents]
        if params.get("governorate"):
            governorate = _ids(params.get("governorate"), "governorate")[0]
            find = directory.governorate_of_division()
            rows = [row for row in rows if row.administrative_division_id and find(row.administrative_division_id) == governorate]
        search = normalize(params.get("search", ""))
        if search:
            rows = [row for row in rows if any(search in normalize(text) for text in
                                               (row.name_ar, row.name_en, *[alias.alias for alias in row.aliases.all()]))]
        return Response([{"id": row.pk, "name_ar": row.name_ar, "name_en": row.name_en, "parent": row.parent_id,
                          "parent_name": row.parent.name_ar if row.parent_id else "",
                          "type": row.institution_type.name_ar if row.institution_type_id else ""} for row in rows])


# --- المؤسسات حسب محافظة الدراسة: المقر أو فرع/كلية فعّالة مسجّلة في المحافظة ---

class StudySitesView(APIView):
    def get(self, request):
        governorates = _ids(request.query_params.get("governorate"), "governorate")
        types = _ids(request.query_params.get("type"), "type")
        if not governorates:
            raise ValidationError({"governorate": ["اختر محافظة الدراسة."]})
        if not types:
            raise ValidationError({"type": ["حدّد نوع المؤسسة المطلوب (مثلاً الجامعات)."]})
        sites = directory.study_sites(governorates[0], set(types))
        items = Institution.objects.in_bulk(set(sites) | {pk for ids in sites.values() for pk in ids})
        results = sorted(({"id": pk, "name_ar": items[pk].name_ar, "name_en": items[pk].name_en,
                           "via": [{"id": site, "name_ar": items[site].name_ar} for site in ids if site != pk]}
                          for pk, ids in sites.items()), key=lambda row: row["name_ar"])
        return Response({"governorate": governorates[0], "results": results})


# --- الإدارة: مستوى واحد في كل مرة، إضافة وتعديل وتعطيل وأسماء بديلة ---

class _Managed(APIView):
    def initial(self, request, *args, **kwargs):
        super().initial(request, *args, **kwargs)
        if not can_manage(request.user):
            raise PermissionDenied("إدارة المؤسسات لمدير النظام أو لمن يملك صلاحية institution.manage_institutions.")

    def handle_exception(self, exc):
        if isinstance(exc, DjangoPermissionDenied):
            exc = PermissionDenied(str(exc))
        elif isinstance(exc, DjangoValidationError):
            exc = _invalid(exc)
        return super().handle_exception(exc)

    def _item(self, pk):
        item = Institution.objects.filter(pk=pk).select_related("parent").first()
        if item is None:
            raise NotFound("الجهة غير موجودة.")
        return item


class ManageView(_Managed):
    def get(self, request):
        params = request.query_params
        parent = params.get("parent", "").strip()
        search = params.get("search", "").strip()
        types = _ids(params.get("type"), "type")
        governorates = _ids(params.get("governorate"), "governorate")
        rows = Institution.objects.select_related("institution_type", "administrative_division").prefetch_related("aliases").annotate(
            children_total=Count("children", distinct=True),
            children_active=Count("children", filter=Q(children__is_active=True), distinct=True))
        filtered = bool(search or types or governorates)
        if types:
            rows = rows.filter(institution_type_id__in=types)
        if parent.isdigit() and not filtered:
            rows = rows.filter(parent_id=int(parent))
        elif parent.isdigit():
            rows = rows.filter(parent_id=int(parent))
        elif not filtered:
            rows = rows.filter(parent__isnull=True)
        rows = list(rows.order_by("name_ar"))
        find = directory.governorate_of_division()
        governor = {row.pk: find(row.administrative_division_id) if row.administrative_division_id else None for row in rows}
        if governorates:
            rows = [row for row in rows if governor[row.pk] in governorates]
        if search:
            key = normalize(search)
            rows = [row for row in rows if any(key in normalize(text) for text in
                                               (row.name_ar, row.name_en, *[alias.alias for alias in row.aliases.all()]))]
        rows = rows[:100] if filtered else rows
        names = dict(AdministrativeDivision.objects.filter(pk__in={g for g in governor.values() if g}).values_list("pk", "name_ar"))
        trail, node = [], Institution.objects.filter(pk=int(parent)).first() if parent.isdigit() else None
        while node is not None:
            trail.insert(0, {"id": node.pk, "name_ar": node.name_ar})
            node = node.parent
        all_types = list(InstitutionType.objects.filter(is_active=True).order_by("name_ar").values("id", "name_ar"))
        return Response({"trail": trail, "types": all_types,
                         "results": [_row(row, {row.pk: names.get(governor[row.pk])}) for row in rows]})

    def post(self, request):
        data = request.data
        name_ar = str(data.get("name_ar", "")).strip()
        if not name_ar:
            raise ValidationError({"name_ar": ["الاسم بالعربية مطلوب."]})
        kind = InstitutionType.objects.filter(pk=data.get("type"), is_active=True).first()
        if kind is None:
            raise ValidationError({"type": ["اختر نوع الجهة."]})
        parent = Institution.objects.filter(pk=data.get("parent")).first() if data.get("parent") else None
        if parent is not None and not parent.is_active:
            raise ValidationError({"parent": ["لا تُضاف جهة تحت جهة معطّلة."]})
        _check_name(name_ar, parent.pk if parent else None, confirm_similar=_truthy(data.get("confirm_similar", False)))
        division = _division(data.get("administrative_division"))
        item = create_institution(actor=request.user, request=request, institution_type=kind, parent=parent, name_ar=name_ar,
                                  name_en=str(data.get("name_en", "")).strip() or name_ar, administrative_division=division,
                                  country=division.country if division else None)
        return Response({"id": item.pk}, status=status.HTTP_201_CREATED)


class ManageItemView(_Managed):
    def patch(self, request, pk):
        item = self._item(pk)
        if "is_active" in request.data:
            active = _truthy(request.data["is_active"]) if not isinstance(request.data["is_active"], bool) else request.data["is_active"]
            with transaction.atomic():
                if active and item.parent_id and not item.parent.is_active:
                    raise ValidationError({"is_active": ["فعّل الجهة الأعلى أولاً."]})
                ids, layer = [item.pk], [item.pk]
                while layer and not active:
                    layer = list(Institution.objects.filter(parent_id__in=layer).values_list("pk", flat=True))
                    ids += layer
                Institution.objects.filter(pk__in=ids).update(is_active=active)
                record_event(AuditLog.Action.RESTORE if active else AuditLog.Action.SOFT_DELETE, actor=request.user, target=item,
                             request=request, changes={"event": "institution_activated" if active else "institution_deactivated",
                                                       "affected": len(ids)})
            return Response({"id": item.pk, "affected": len(ids)})
        fields = {}
        if "parent" in request.data:
            fields["parent"] = Institution.objects.filter(pk=request.data["parent"]).first() if request.data["parent"] else None
        if "name_ar" in request.data:
            fields["name_ar"] = str(request.data["name_ar"]).strip()
            if not fields["name_ar"]:
                raise ValidationError({"name_ar": ["الاسم بالعربية مطلوب."]})
        if "name_ar" in fields or "parent" in fields:
            target_parent = fields["parent"] if "parent" in fields else item.parent
            _check_name(fields.get("name_ar", item.name_ar), target_parent.pk if target_parent else None, exclude_pk=item.pk,
                        confirm_similar=_truthy(request.data.get("confirm_similar", False)))
        if "name_en" in request.data:
            fields["name_en"] = str(request.data["name_en"]).strip() or fields.get("name_ar", item.name_ar)
        if "type" in request.data:
            kind = InstitutionType.objects.filter(pk=request.data["type"]).first()
            if kind is None:
                raise ValidationError({"type": ["نوع غير معروف."]})
            fields["institution_type"] = kind
        if "administrative_division" in request.data:
            division = _division(request.data["administrative_division"])
            fields["administrative_division"] = division
            fields["country"] = division.country if division else item.country
            fields["locality"] = None
        update_institution(institution=item, actor=request.user, request=request, **fields)
        return Response({"id": item.pk})


# --- الأسماء البديلة: InstitutionAlias الموجود، بالقاعدة نفسها لمنع التكرار ---

class AliasesView(_Managed):
    def post(self, request, pk):
        item = self._item(pk)
        alias = str(request.data.get("alias", "")).strip()
        if not alias:
            raise ValidationError({"alias": ["اكتب الاسم البديل."]})
        if normalize(alias) in {normalize(item.name_ar), normalize(item.name_en), *[normalize(a.alias) for a in item.aliases.all()]}:
            raise ValidationError({"alias": ["الاسم البديل مطابق لاسم هذه الجهة أو لاسم بديل لها."]})
        exact, _ = directory.name_conflicts(alias, item.parent_id, exclude_pk=item.pk)
        if exact:
            raise ValidationError({"alias": [f"الاسم مستخدم لجهة أخرى تحت الجهة نفسها: «{exact[0]['name_ar']}»."], "matches": exact})
        row = InstitutionAlias.objects.create(institution=item, alias=alias)
        record_event(AuditLog.Action.CREATE, actor=request.user, target=item, request=request,
                     changes={"event": "institution_alias_added", "alias": alias})
        return Response({"id": row.pk, "alias": row.alias}, status=status.HTTP_201_CREATED)


class AliasView(_Managed):
    def delete(self, request, pk, alias_id):
        item = self._item(pk)
        row = InstitutionAlias.objects.filter(institution=item, pk=alias_id).first()
        if row is None:
            raise NotFound("الاسم البديل غير موجود.")
        record_event(AuditLog.Action.DELETE, actor=request.user, target=item, request=request,
                     changes={"event": "institution_alias_removed", "alias": row.alias})
        row.delete()
        return Response(status=status.HTTP_204_NO_CONTENT)


class AccessView(APIView):
    def get(self, request):
        return Response({"can_manage": can_manage(request.user)})
