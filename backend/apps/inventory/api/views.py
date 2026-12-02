import datetime

from django.core.exceptions import ValidationError as DjangoValidationError
from django.db import transaction
from django.db.models import ProtectedError
from django.http import FileResponse, Http404
from django.utils import timezone
from rest_framework import mixins, status, viewsets
from rest_framework.decorators import action
from rest_framework.parsers import FormParser, JSONParser, MultiPartParser
from rest_framework.exceptions import PermissionDenied, ValidationError as DRFValidationError
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response

from drf_spectacular.utils import extend_schema

from apps.audit.models import AuditLog
from core.api import ArabicMessages, StandardPagination, as_api_error
from core.query_params import query_bool, query_id
from apps.audit.services import record_event
from apps.authorization import engine
from apps.profile.models import Profile

from .. import codes

from ..models import (
    AttributeValueType, CategoryType, LocationType, UnitOfMeasure,
    Batch, Category, CategoryAttribute, Item, ItemAttributeValue, ItemPackUnit, Location, PeriodClose, ReceiptMethod, SerialUnit, StockCount, StockDocument, StockMove, Supplier, Warehouse,
)
from ..models.choices import DocumentType
from ..services import balances, batches, periods, reports, stocktake
from ..services.attachments import add_attachment, delete_attachment
from ..services import approval
from ..services.documents import approve_document, cancel_document, create_draft, delete_draft, update_draft
from .permissions import CatalogueEditOrReadOnly, HoldsStaffCode, SupplierAccess
from .stats import StatsMixin, by_choice, by_relation, card, chart, nonzero
from .serializers import (
    AttributeValueTypeSerializer, CategoryTypeSerializer, LocationTypeSerializer, UnitOfMeasureSerializer,
    BatchSerializer, CategoryAttributeSerializer, CategorySerializer, ItemAttributeValueSerializer, ItemPackUnitSerializer, ItemSerializer, LocationSerializer, PersonSerializer, PeriodCloseSerializer, ReceiptMethodSerializer, SerialMovementSerializer,
    SerialUnitSerializer, StockCountSerializer,
    StockDocumentAttachmentSerializer, StockDocumentSerializer, SupplierSerializer, WarehouseSerializer,
)


def visible_warehouses(request):
    """The warehouses this user may see stock of: those under a unit where they hold inventory.view_stock."""
    return engine.scope_queryset(request.user, codes.VIEW_STOCK, Warehouse.objects.all())


@extend_schema(tags=["inventory"])
class CatalogueViewSet(
    ArabicMessages,
    mixins.ListModelMixin,
    mixins.RetrieveModelMixin,
    mixins.CreateModelMixin,
    mixins.UpdateModelMixin,
    viewsets.GenericViewSet,
):
    """Read for everyone signed in; add and change with inventory.manage_catalogue. There is no delete:
    a row in use is protected by the database, so it is retired with is_active instead."""

    permission_classes = [CatalogueEditOrReadOnly]
    pagination_class = StandardPagination

    def _save(self, serializer, action):
        try:
            with transaction.atomic():
                instance = serializer.save()
                instance.full_clean()
                record_event(action, actor=self.request.user, target=instance, request=self.request)
        except DjangoValidationError as error:
            raise as_api_error(error)

    def perform_create(self, serializer):
        self._save(serializer, AuditLog.Action.CREATE)

    def perform_update(self, serializer):
        self._save(serializer, AuditLog.Action.UPDATE)


class CatalogueChildViewSet(mixins.DestroyModelMixin, CatalogueViewSet):
    """Rows that hang off an item or a category (pack units, attributes, values). They have no is_active,
    so they can be deleted, unless a document or a value still uses them."""

    def perform_destroy(self, instance):
        try:
            with transaction.atomic():
                record_event(AuditLog.Action.DELETE, actor=self.request.user, target=instance, request=self.request)
                instance.delete()
        except ProtectedError:
            raise DRFValidationError({"detail": "لا يمكن الحذف لأن السجل مستعمل."})


@extend_schema(tags=["inventory"])
class PackUnitViewSet(CatalogueChildViewSet):
    """An item's packs: «كرتون» = 12 قطعة. ?item=ID."""

    serializer_class = ItemPackUnitSerializer

    def get_queryset(self):
        packs = ItemPackUnit.objects.select_related("item__unit")
        item = query_id(self.request, "item")
        return packs.filter(item_id=item) if item else packs


@extend_schema(tags=["inventory"])
class CategoryAttributeViewSet(CatalogueChildViewSet):
    """What each category asks of its items (المقاس، اللون…). ?category=ID."""

    serializer_class = CategoryAttributeSerializer

    def get_queryset(self):
        attributes = CategoryAttribute.objects.select_related("value_type")
        category = query_id(self.request, "category")
        return attributes.filter(category_id=category) if category else attributes


@extend_schema(tags=["inventory"])
class ItemAttributeValueViewSet(CatalogueChildViewSet):
    """An item's answer to each attribute of its category. ?item=ID."""

    serializer_class = ItemAttributeValueSerializer

    def get_queryset(self):
        values = ItemAttributeValue.objects.select_related("attribute")
        item = query_id(self.request, "item")
        return values.filter(item_id=item) if item else values


@extend_schema(tags=["inventory"])
class LookupViewSet(CatalogueViewSet):
    """An editable short list. ?active=1 leaves out the retired rows, for the drop-downs."""

    def get_queryset(self):
        rows = self.serializer_class.Meta.model.objects.all()
        if query_bool(self.request, "active"):
            rows = rows.filter(is_active=True)
        return rows


@extend_schema(tags=["inventory"])
class UnitOfMeasureViewSet(LookupViewSet):
    serializer_class = UnitOfMeasureSerializer


@extend_schema(tags=["inventory"])
class CategoryTypeViewSet(LookupViewSet):
    serializer_class = CategoryTypeSerializer


@extend_schema(tags=["inventory"])
class LocationTypeViewSet(LookupViewSet):
    serializer_class = LocationTypeSerializer


@extend_schema(tags=["inventory"])
class AttributeValueTypeViewSet(LookupViewSet):
    serializer_class = AttributeValueTypeSerializer


@extend_schema(tags=["inventory"])
class CategoryViewSet(StatsMixin, CatalogueViewSet):
    queryset = Category.objects.select_related("parent", "kind")
    serializer_class = CategorySerializer

    stats_ignore = ()

    def build_stats(self, categories):
        from ..models.choices import TrackingMode

        return [
            chart("kind", "نوع الفئات", by_relation(categories, "kind", "kind__name_ar")),
            chart("tracking", "طريقة التتبع", by_choice(categories, "tracking", TrackingMode.choices)),
            chart("status", "حالة الفئات", [
                card("active", "نشطة", categories.filter(is_active=True).count(), "success"),
                card("inactive", "معطّلة", categories.filter(is_active=False).count(), "danger"),
            ]),
        ]


@extend_schema(tags=["inventory"])
class ReceiptMethodViewSet(CatalogueViewSet):
    """The entry methods for the receipt form. ?active=1 leaves out the retired ones."""

    serializer_class = ReceiptMethodSerializer

    def get_queryset(self):
        methods = ReceiptMethod.objects.all()
        if query_bool(self.request, "active"):
            methods = methods.filter(is_active=True)
        return methods


@extend_schema(tags=["inventory"])
class SupplierViewSet(StatsMixin, CatalogueViewSet):
    serializer_class = SupplierSerializer
    permission_classes = [SupplierAccess]

    stats_ignore = ()

    def build_stats(self, suppliers):
        total = suppliers.count()
        active = suppliers.filter(is_active=True).count()
        approved = suppliers.filter(is_approved=True).count()
        return [
            chart("status", "حالة الجهات", [card("active", "فعالة", active, "success"), card("inactive", "معطّلة", total - active, "danger")]),
            chart("approval", "الاعتماد", [card("approved", "معتمدة", approved, "primary"), card("pending", "بانتظار الاعتماد", total - approved, "gold")]),
            chart("contact", "بيانات التواصل", [
                card("phone", "لها هاتف", suppliers.exclude(phone="").count(), "success"),
                card("email", "لها بريد", suppliers.exclude(email="").count(), "primary"),
                card("none", "بلا تواصل", suppliers.filter(phone="", email="").count(), "muted"),
            ], total),
        ]

    def get_queryset(self):
        suppliers = Supplier.objects.all()
        search = self.request.query_params.get("search")
        if search:
            suppliers = suppliers.filter(name_ar__icontains=search)
        return suppliers


@extend_schema(tags=["inventory"])
class ItemViewSet(StatsMixin, CatalogueViewSet):
    serializer_class = ItemSerializer

    stats_ignore = ()

    def build_stats(self, items):
        from ..models.choices import TrackingMode

        total = items.count()
        active = items.filter(is_active=True).count()
        low = len(reports.reorder_list(visible_warehouses(self.request)))
        return [
            chart("status", "حالة المواد", [
                card("active", "نشطة", active, "success"),
                card("reorder", "بلغت حد الطلب", low, "danger"),
                card("inactive", "غير نشطة", total - active, "muted"),
            ], total),
            chart("kind", "نوع المواد", by_relation(items, "category__kind", "category__kind__name_ar")),
            chart("tracking", "طريقة التتبع", by_choice(items, "category__tracking", TrackingMode.choices)),
        ]

    def get_queryset(self):
        items = Item.objects.select_related("category", "unit")
        search = self.request.query_params.get("search")
        if search:
            items = (
                items.filter(name_ar__icontains=search)
                | items.filter(code__icontains=search)
                | items.filter(barcode=search)
            )
        category = query_id(self.request, "category")
        if category:
            items = items.filter(category_id=category)
        return items

    @action(detail=True, methods=["get"])
    def stock(self, request, pk=None):
        item = self.get_object()
        rows = [
            {"warehouse": w.id, "warehouse_name": w.name_ar, "on_hand": str(balances.on_hand(item, w))}
            for w in visible_warehouses(request).filter(is_active=True)
        ]
        return Response({"item": item.id, "code": item.code, "stock": rows})

    @action(detail=True, methods=["get"])
    def card(self, request, pk=None):
        item = self.get_object()
        warehouse = warehouse_from(request, required=True)
        card = reports.item_card(
            item, warehouse, date_from=date_from(request, "from"), date_to=date_from(request, "to")
        )
        return Response({"item": item.id, "code": item.code, "warehouse": warehouse.id, **card})

    @action(detail=False, methods=["get"])
    def reorder(self, request):
        warehouse = warehouse_from(request)
        warehouses = [warehouse] if warehouse else visible_warehouses(request)
        return Response({"warehouse": warehouse.id if warehouse else None, "items": reports.reorder_list(warehouses)})


@extend_schema(tags=["inventory"])
class WarehouseViewSet(StatsMixin, CatalogueViewSet):
    """The warehouses the user may see. Adding or changing one needs inventory.manage_catalogue."""

    serializer_class = WarehouseSerializer

    stats_ignore = ()

    def build_stats(self, warehouses):
        from ..models import Location

        total = warehouses.count()
        active = warehouses.filter(is_active=True).count()
        kept = warehouses.exclude(keeper=None).count()
        locations = Location.objects.filter(warehouse__in=warehouses)
        located = locations.filter(is_active=True).count()
        return [
            chart("status", "حالة المخازن", [card("active", "نشطة", active, "success"), card("inactive", "معطّلة", total - active, "danger")]),
            chart("keepers", "أمناء المخازن", [card("kept", "بأمين مخزن", kept, "primary"), card("unkept", "بلا أمين", total - kept, "gold")]),
            chart("locations", "المواقع", [card("active", "نشطة", located, "success"), card("inactive", "معطّلة", locations.count() - located, "muted")]),
        ]

    def get_queryset(self):
        return visible_warehouses(self.request).select_related("organisation_unit")

    @action(detail=True, methods=["get"])
    def balance(self, request, pk=None):
        warehouse = self.get_object()
        rows = reports.warehouse_balance(warehouse)
        total = sum((row["value"] for row in rows), balances.ZERO)
        return Response({"warehouse": warehouse.id, "items": rows, "total_value": total})

    @action(detail=True, methods=["get"], url_path="location-balance")
    def location_balance(self, request, pk=None):
        """رصيد المخزن موزّعاً على مواقعه (رف، غرفة…)."""
        warehouse = self.get_object()
        return Response({"warehouse": warehouse.id, "rows": reports.location_balance(warehouse)})

    @action(detail=True, methods=["get"])
    def journal(self, request, pk=None):
        """?from=&to= (both required): the period's moves and their fingerprint, for the printed archive."""
        warehouse = self.get_object()
        start, end = date_from(request, "from"), date_from(request, "to")
        if start is None or end is None:
            raise DRFValidationError({"detail": "يجب تحديد بداية الفترة ونهايتها: ?from=2026-10-01&to=2026-10-31"})
        if start > end:
            raise DRFValidationError({"to": "يجب أن تكون نهاية الفترة بعد بدايتها."})
        record_event(AuditLog.Action.READ, actor=request.user, target=warehouse, request=request,
                     changes={"operation": "journal", "from": str(start), "to": str(end)})
        return Response({
            "warehouse": warehouse.id,
            "warehouse_name": warehouse.name_ar,
            "from": start,
            "to": end,
            "generated_at": timezone.now(),
            "generated_by": str(getattr(request.user, "profile", "") or request.user.get_username()),
            **reports.journal(warehouse, start, end),
        })

    @action(detail=False, methods=["get"])
    def summary(self, request):
        """The value each visible warehouse holds, and the total of them all, for the dashboard."""
        rows = []
        for warehouse in self.get_queryset().filter(is_active=True):
            lines = reports.warehouse_balance(warehouse)
            value = sum((row["value"] for row in lines), balances.ZERO)
            rows.append({"warehouse": warehouse.id, "name": warehouse.name_ar, "items": len(lines), "value": value})
        return Response({"warehouses": rows, "total_value": sum((row["value"] for row in rows), balances.ZERO)})


@extend_schema(tags=["inventory"])
class LocationViewSet(CatalogueViewSet):
    """Shelves and rooms inside the visible warehouses. ?warehouse=ID, ?active=true."""

    serializer_class = LocationSerializer

    def get_queryset(self):
        places = Location.objects.filter(warehouse__in=visible_warehouses(self.request)).select_related("kind", "parent")
        warehouse = query_id(self.request, "warehouse")
        if warehouse:
            places = places.filter(warehouse_id=warehouse)
        if query_bool(self.request, "active"):
            places = places.filter(is_active=True)
        return places


@extend_schema(tags=["inventory"])
class PersonViewSet(ArabicMessages, viewsets.ReadOnlyModelViewSet):
    """Staff to choose as a receiver. ?search= matches the Arabic names or the username."""

    serializer_class = PersonSerializer
    permission_classes = [HoldsStaffCode]
    pagination_class = StandardPagination

    def get_queryset(self):
        people = Profile.objects.select_related("user")
        search = self.request.query_params.get("search")
        if search:
            people = (
                people.filter(first_name__icontains=search)
                | people.filter(middle_name__icontains=search)
                | people.filter(last_name__icontains=search)
                | people.filter(display_name__icontains=search)
                | people.filter(user__username__icontains=search)
            )
        return people


@extend_schema(tags=["inventory"])
class CustodyViewSet(ArabicMessages, viewsets.ViewSet):
    permission_classes = [IsAuthenticated]

    def list(self, request):
        holder_id = query_id(request, "holder")
        if holder_id is None:
            raise DRFValidationError({"holder": "يجب تحديد رقم الموظف: ?holder=3"})
        warehouses = visible_warehouses(request)
        # Without a warehouse to look into, there is nothing to show, not even the name (B23):
        # otherwise any employee could turn ids into names. Their own custody is at custody/mine/.
        if not warehouses.exists():
            raise PermissionDenied("لا تملك صلاحية الاطلاع على ذمم الموظفين.")
        holder = Profile.objects.filter(pk=holder_id).first()
        if holder is None:
            raise DRFValidationError({"holder": "لا يوجد موظف بهذا المعرّف."})
        held = balances.custody_of(holder, warehouses=warehouses)
        items = Item.objects.in_bulk(held.keys())
        rows = [
            {"item": item_id, "code": items[item_id].code, "name": items[item_id].name_ar, "quantity": str(qty)}
            for item_id, qty in held.items()
        ]
        return Response({"holder": holder.pk, "holder_name": str(holder), "items": rows})

    @action(detail=False, methods=["get"])
    def mine(self, request):
        """ذمة المستخدم نفسه من كل المخازن، بلا صلاحية مخزن: ما في ذمة الشخص يراه دائمًا."""
        holder = getattr(request.user, "profile", None)
        if holder is None:
            return Response({"holder": None, "holder_name": "", "items": [], "history": []})
        held = balances.custody_of(holder)
        items = Item.objects.in_bulk(held.keys())
        rows = [
            {"item": item_id, "code": items[item_id].code, "name": items[item_id].name_ar, "quantity": str(qty)}
            for item_id, qty in held.items()
        ]
        moves = (
            StockMove.objects.filter(holder=holder)
            .select_related("document", "item", "warehouse")
            .order_by("-date", "-id")[:100]
        )
        history = [
            {
                "id": move.pk,
                "date": move.date,
                "document_number": move.document.number,
                "doc_type_label": move.document.get_doc_type_display(),
                "warehouse": move.warehouse.name_ar,
                "code": move.item.code,
                "name": move.item.name_ar,
                "quantity": str(move.quantity),
                "is_damaged": move.is_damaged,
            }
            for move in moves
        ]
        return Response({"holder": holder.pk, "holder_name": str(holder), "items": rows, "history": history})

    @action(detail=False, methods=["get"])
    def history(self, request):
        """Every custody movement of one person, newest first: what reached them and what left them, with the
        document and, for a transfer, the other employee. ?holder=ID (required) ?item=ID."""
        holder_id = query_id(request, "holder")
        if holder_id is None:
            raise DRFValidationError({"holder": "يجب تحديد رقم الموظف: ?holder=3"})
        moves = (
            StockMove.objects.filter(holder_id=holder_id, warehouse__in=visible_warehouses(request))
            .select_related("document", "item", "line__holder", "line__to_holder")
            .order_by("-date", "-id")
        )
        item_id = query_id(request, "item")
        if item_id:
            moves = moves.filter(item_id=item_id)
        rows = []
        for move in moves[:300]:
            line, document = move.line, move.document
            other = None
            if document.doc_type == DocumentType.CUSTODY_TRANSFER:
                other = line.to_holder if move.quantity < 0 else line.holder
            rows.append({
                "id": move.pk,
                "date": move.date,
                "document": document.pk,
                "document_number": document.number,
                "doc_type": document.doc_type,
                "doc_type_label": document.get_doc_type_display(),
                "item": move.item_id,
                "code": move.item.code,
                "name": move.item.name_ar,
                "quantity": str(move.quantity),
                "is_damaged": move.is_damaged,
                "other": other.pk if other else None,
                "other_name": str(other) if other else "",
            })
        return Response(rows)


def warehouse_from(request, required=False):
    """Read ?warehouse=ID. Optional unless required; an unknown or hidden id is a 400 either way."""
    value = query_id(request, "warehouse")
    if value is None:
        if required:
            raise DRFValidationError({"warehouse": "يجب تحديد المخزن: ?warehouse=1"})
        return None
    warehouse = visible_warehouses(request).filter(pk=value).first()
    if warehouse is None:
        raise DRFValidationError({"warehouse": "لا يوجد مخزن بهذا المعرّف."})
    return warehouse


def date_from(request, name):
    value = request.query_params.get(name)
    if not value:
        return None
    try:
        return datetime.date.fromisoformat(value)
    except ValueError:
        raise DRFValidationError({name: "يجب أن يكون التاريخ بالصيغة 2026-10-20."})


@extend_schema(tags=["inventory"])
class StockDocumentViewSet(
    StatsMixin,
    ArabicMessages,
    mixins.ListModelMixin,
    mixins.RetrieveModelMixin,
    mixins.CreateModelMixin,
    mixins.UpdateModelMixin,
    mixins.DestroyModelMixin,
    viewsets.GenericViewSet,
):
    """Documents of the visible warehouses. ?state= ?doc_type= ?warehouse= ?from= ?to=.
    A draft can be changed or deleted; an approved document is cancelled instead."""

    serializer_class = StockDocumentSerializer
    permission_classes = [IsAuthenticated]
    pagination_class = StandardPagination

    stats_ignore = ("state",)

    def build_stats(self, documents):
        from ..models.choices import DocumentState

        today = timezone.localdate()
        month = documents.filter(date__year=today.year, date__month=today.month)
        return [
            chart("state", "حالة المستندات", by_choice(documents, "state", DocumentState.choices)),
            chart("type", "نوع المستندات", nonzero(by_choice(documents, "doc_type", DocumentType.choices))),
            chart("month", "هذا الشهر", nonzero(by_choice(month, "doc_type", DocumentType.choices))),
        ]

    def get_queryset(self):
        documents = StockDocument.objects.filter(warehouse__in=visible_warehouses(self.request))
        documents = documents.select_related("warehouse").prefetch_related("lines__item")
        params = self.request.query_params
        if params.get("state"):
            documents = documents.filter(state=params["state"])
        if params.get("doc_type"):
            documents = documents.filter(doc_type=params["doc_type"])
        warehouse = query_id(self.request, "warehouse")
        if warehouse:
            documents = documents.filter(warehouse_id=warehouse)
        start, end = date_from(self.request, "from"), date_from(self.request, "to")
        if start:
            documents = documents.filter(date__gte=start)
        if end:
            documents = documents.filter(date__lte=end)
        return documents

    def perform_update(self, serializer):
        data = dict(serializer.validated_data)
        lines = data.pop("lines", None)
        try:
            serializer.instance = update_draft(
                document=serializer.instance, actor=self.request.user, lines=lines, request=self.request, **data
            )
        except DjangoValidationError as error:
            raise as_api_error(error)

    def perform_destroy(self, instance):
        try:
            delete_draft(document=instance, actor=self.request.user, request=self.request)
        except DjangoValidationError as error:
            raise as_api_error(error)

    def perform_create(self, serializer):
        data = dict(serializer.validated_data)
        lines = data.pop("lines")
        try:
            serializer.instance = create_draft(actor=self.request.user, lines=lines, request=self.request, **data)
        except DjangoValidationError as error:
            raise as_api_error(error)

    @action(detail=True, methods=["post"])
    def submit(self, request, pk=None):
        """يرسل المسودة في مسار موافقاتها (المرسوم من صفحة مسارات العمل)."""
        try:
            document = approval.submit_document(document=self.get_object(), actor=request.user, request=request)
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(self.get_serializer(document).data)

    @action(detail=True, methods=["post"])
    def approve(self, request, pk=None):
        try:
            approval.refuse_direct_approval(self.get_object())
            document = approve_document(document=self.get_object(), actor=request.user, request=request)
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(self.get_serializer(document).data)

    @action(detail=True, methods=["post"])
    def cancel(self, request, pk=None):
        try:
            reversal = cancel_document(
                document=self.get_object(), actor=request.user, reason=request.data.get("reason", ""), request=request
            )
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(self.get_serializer(reversal).data, status=status.HTTP_201_CREATED)

    @action(detail=True, methods=["get", "post"], parser_classes=[MultiPartParser, FormParser, JSONParser])
    def attachments(self, request, pk=None):
        """GET: the scanned copies kept with this document. POST (multipart, field "file", optional "note"): add one."""
        document = self.get_object()
        if request.method == "GET":
            return Response(StockDocumentAttachmentSerializer(document.attachments.all(), many=True).data)
        upload = request.FILES.get("file")
        if upload is None:
            raise DRFValidationError({"file": "يجب اختيار ملف."})
        try:
            attachment = add_attachment(
                document=document, file=upload, actor=request.user, note=request.data.get("note", ""), request=request,
                scan=request.data.get("scan") if request.data.get("source") == "SCAN" else None,
            )
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(StockDocumentAttachmentSerializer(attachment).data, status=status.HTTP_201_CREATED)

    def _attachment(self, attachment_id):
        attachment = self.get_object().attachments.filter(pk=attachment_id).first()
        if attachment is None:
            raise Http404
        return attachment

    @action(detail=True, methods=["delete"], url_path=r"attachments/(?P<attachment_id>\d+)")
    def delete_attachment(self, request, pk=None, attachment_id=None):
        try:
            delete_attachment(attachment=self._attachment(attachment_id), actor=request.user, request=request)
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(status=status.HTTP_204_NO_CONTENT)

    @action(detail=True, methods=["get"], url_path=r"attachments/(?P<attachment_id>\d+)/file")
    def attachment_file(self, request, pk=None, attachment_id=None):
        """The file itself, shown in the browser. Anyone who can see the document can see its scans."""
        attachment = self._attachment(attachment_id)
        response = FileResponse(attachment.file.open("rb"), content_type=attachment.content_type)
        response["Content-Disposition"] = "inline"
        response["X-Content-Type-Options"] = "nosniff"
        return response


@extend_schema(tags=["inventory"])
class BatchViewSet(ArabicMessages, viewsets.ReadOnlyModelViewSet):
    """Lots of batch-tracked items. ?item=ID; /expiring/?days=30&warehouse=ID for what runs out soon."""

    serializer_class = BatchSerializer
    permission_classes = [IsAuthenticated]
    pagination_class = StandardPagination

    def get_queryset(self):
        lots = Batch.objects.select_related("item")
        item = query_id(self.request, "item")
        if item:
            lots = lots.filter(item_id=item)
        return lots

    @action(detail=False, methods=["get"])
    def expiring(self, request):
        days = request.query_params.get("days", "30")
        if not days.isdigit():
            raise DRFValidationError({"days": "يجب أن يكون عدد الأيام رقمًا صحيحًا."})
        warehouse = warehouse_from(request)
        warehouses = [warehouse] if warehouse else visible_warehouses(request)
        return Response({"days": int(days), "lots": batches.expiring(warehouses, int(days))})


@extend_schema(tags=["inventory"])
class SerialUnitViewSet(StatsMixin, ArabicMessages, viewsets.ReadOnlyModelViewSet):
    """Pieces in the visible warehouses. ?item= ?holder= ?status= ?search=<serial number>; /{id}/history/."""

    serializer_class = SerialUnitSerializer
    permission_classes = [IsAuthenticated]
    pagination_class = StandardPagination

    stats_ignore = ("status",)

    def build_stats(self, pieces):
        from ..models.choices import SerialStatus

        return [
            chart("status", "مكان القطع", nonzero(by_choice(pieces, "status", SerialStatus.choices))),
            chart("warehouse", "القطع حسب المخزن", by_relation(pieces, "warehouse", "warehouse__name_ar")),
            chart("item", "القطع حسب المادة", by_relation(pieces, "item", "item__name_ar")[:6]),
        ]

    def get_queryset(self):
        pieces = SerialUnit.objects.filter(warehouse__in=visible_warehouses(self.request))
        params = self.request.query_params
        for name in ("item", "holder"):
            value = query_id(self.request, name)
            if value:
                pieces = pieces.filter(**{f"{name}_id": value})
        if params.get("status"):
            pieces = pieces.filter(status=params["status"])
        if params.get("search"):
            pieces = pieces.filter(serial_number__icontains=params["search"])
        return pieces.select_related("item", "holder")

    @action(detail=True, methods=["get"])
    def history(self, request, pk=None):
        movements = self.get_object().movements.select_related("line__document")
        return Response(SerialMovementSerializer(movements, many=True).data)


@extend_schema(tags=["inventory"])
class StockCountViewSet(
    StatsMixin,
    ArabicMessages,
    mixins.ListModelMixin, mixins.RetrieveModelMixin, mixins.CreateModelMixin, viewsets.GenericViewSet
):
    serializer_class = StockCountSerializer
    permission_classes = [IsAuthenticated]
    pagination_class = StandardPagination

    stats_ignore = ()

    def build_stats(self, counts):
        from ..models.choices import CountScope, CountState

        annual = counts.filter(is_annual=True).count()
        return [
            chart("state", "حالة الجرد", by_choice(counts, "state", CountState.choices)),
            chart("scope", "نطاق الجرد", by_choice(counts, "scope", CountScope.choices)),
            chart("annual", "الجرد السنوي", [card("annual", "سنوي", annual, "primary"), card("other", "خلال السنة", counts.count() - annual, "gold")]),
        ]

    def get_queryset(self):
        counts = StockCount.objects.filter(warehouse__in=visible_warehouses(self.request))
        params = self.request.query_params
        if params.get("scope"):
            counts = counts.filter(scope=params["scope"])
        year = query_id(self.request, "year")
        if year:
            counts = counts.filter(year=year)
        annual = query_bool(self.request, "annual")
        if annual is not None:
            counts = counts.filter(is_annual=annual)
        return counts.select_related("warehouse", "adjustment").prefetch_related("lines__item")

    @action(detail=False, methods=["get"], url_path="annual-status")
    def annual_status(self, request):
        """Where this year's annual counts stand in each visible warehouse, per type. ?year=2026 (default: this year)."""
        year = query_id(request, "year") or timezone.localdate().year
        return Response({"year": year, "warehouses": stocktake.annual_status(visible_warehouses(request), year)})

    def perform_create(self, serializer):
        try:
            serializer.instance = stocktake.start_count(actor=self.request.user, request=self.request, **serializer.validated_data)
        except DjangoValidationError as error:
            raise as_api_error(error)

    @action(detail=True, methods=["post"])
    def counts(self, request, pk=None):
        rows = request.data.get("counts")
        if not isinstance(rows, list):
            raise DRFValidationError({"counts": "يجب إرسال قائمة: [{\"item\": 1, \"counted_quantity\": \"3\"}]"})
        try:
            counts = {int(row["item"]): row["counted_quantity"] for row in rows}
            count = stocktake.record_counts(count=self.get_object(), counts=counts, actor=request.user, request=request)
        except (KeyError, TypeError, ValueError, ArithmeticError):
            raise DRFValidationError({"counts": "يحتاج كل سطر إلى item وإلى counted_quantity رقمًا."})
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(self.get_serializer(self.get_queryset().get(pk=count.pk)).data)

    @action(detail=True, methods=["post"], url_path="post")
    def post_count(self, request, pk=None):
        try:
            count = stocktake.post_count(count=self.get_object(), actor=request.user, request=request)
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(self.get_serializer(self.get_queryset().get(pk=count.pk)).data)


@extend_schema(tags=["inventory"])
class PeriodCloseViewSet(StatsMixin, ArabicMessages, mixins.ListModelMixin, mixins.CreateModelMixin, viewsets.GenericViewSet):
    serializer_class = PeriodCloseSerializer
    permission_classes = [IsAuthenticated]
    pagination_class = StandardPagination

    stats_ignore = ()

    def build_stats(self, closures):
        reopened = closures.exclude(reopened_at=None).count()
        return [
            chart("state", "حالة الإغلاقات", [
                card("closed", "قائمة", closures.count() - reopened, "primary"),
                card("reopened", "أُعيد فتحها", reopened, "gold"),
            ]),
            chart("warehouse", "الإغلاقات حسب المخزن", by_relation(closures, "warehouse", "warehouse__name_ar")),
        ]

    def get_queryset(self):
        return PeriodClose.objects.filter(warehouse__in=visible_warehouses(self.request)).select_related("warehouse")

    def perform_create(self, serializer):
        data = serializer.validated_data
        try:
            serializer.instance = periods.close_period(
                warehouse=data["warehouse"],
                until=data["closed_until"],
                notes=data.get("notes", ""),
                actor=self.request.user,
                request=self.request,
            )
        except DjangoValidationError as error:
            raise as_api_error(error)

    @action(detail=False, methods=["post"])
    def reopen(self, request):
        warehouse = warehouse_from_body(request)
        try:
            closing = periods.reopen_period(
                warehouse=warehouse, actor=request.user, reason=request.data.get("reason", ""), request=request
            )
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(self.get_serializer(closing).data)


def warehouse_from_body(request):
    value = str(request.data.get("warehouse", ""))
    warehouse = visible_warehouses(request).filter(pk=value).first() if value.isdigit() else None
    if warehouse is None:
        raise DRFValidationError({"warehouse": "لا يوجد مخزن بهذا المعرّف."})
    return warehouse
