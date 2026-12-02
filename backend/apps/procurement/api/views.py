import datetime

from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import DecimalField, ExpressionWrapper, F, Q, Sum
from drf_spectacular.utils import extend_schema
from rest_framework import mixins, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import ValidationError as DRFValidationError
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response

from apps.authorization import engine
from core.api import ArabicMessages, StandardPagination, as_api_error
from core.query_params import query_id
from apps.inventory.api.stats import StatsMixin, by_choice, by_relation, card, chart
from apps.inventory.models import Item, ReceiptMethod, StockMove, Supplier, Warehouse

from .. import codes, purchase_requests, services
from ..models import PurchaseOrder, PurchaseReceipt, PurchaseRequest
from .serializers import PurchaseOrderSerializer, PurchaseReceiptSerializer, PurchaseRequestSerializer


def _date(value, name):
    if not value:
        return None
    try:
        return datetime.date.fromisoformat(value)
    except (TypeError, ValueError):
        raise DRFValidationError({name: "يجب أن يكون التاريخ بالصيغة 2026-10-20."})


@extend_schema(tags=["procurement"])
class PurchaseOrderViewSet(
    StatsMixin,
    ArabicMessages,
    mixins.ListModelMixin, mixins.RetrieveModelMixin, mixins.CreateModelMixin, viewsets.GenericViewSet
):
    """Orders of the warehouses where the user holds procurement.view_order. ?state=APPROVED for open ones."""

    serializer_class = PurchaseOrderSerializer
    permission_classes = [IsAuthenticated]
    pagination_class = StandardPagination

    def build_stats(self, orders):
        from ..models import OrderState, PurchaseOrderLine

        lines = PurchaseOrderLine.objects.filter(order__in=orders.filter(state=OrderState.APPROVED))
        worth = ExpressionWrapper(
            (F("quantity") - F("received_quantity")) * F("unit_price"),
            output_field=DecimalField(max_digits=18, decimal_places=3),
        )
        waiting = lines.aggregate(total=Sum(worth))["total"] or 0
        ordered = lines.aggregate(
            total=Sum(ExpressionWrapper(F("quantity") * F("unit_price"), output_field=DecimalField(max_digits=18, decimal_places=3)))
        )["total"] or 0
        return [
            chart("state", "حالة الأوامر", by_choice(orders, "state", OrderState.choices)),
            chart("value", "قيمة الأوامر المعتمدة", [
                card("received", "استُلم", round(float(ordered - waiting)), "success"),
                card("waiting", "لم يُستلم بعد", round(float(waiting)), "gold"),
            ]),
            chart("supplier", "الأوامر حسب الجهة المورِّدة", by_relation(orders, "supplier", "supplier__name_ar")[:6]),
        ]

    def get_queryset(self):
        warehouses = engine.scope_queryset(self.request.user, codes.VIEW_ORDER, Warehouse.objects.all())
        orders = PurchaseOrder.objects.filter(warehouse__in=warehouses)
        state = self.request.query_params.get("state")
        if state:
            orders = orders.filter(state=state)
        supplier = query_id(self.request, "supplier")
        if supplier:
            orders = orders.filter(supplier_id=supplier)
        return orders.select_related("supplier", "warehouse").prefetch_related("lines__item", "receipts__document")

    def perform_create(self, serializer):
        data = dict(serializer.validated_data)
        lines = data.pop("lines")
        try:
            serializer.instance = services.create_order(
                actor=self.request.user, lines=lines, request=self.request, **data
            )
        except DjangoValidationError as error:
            raise as_api_error(error)

    def _respond(self, run, code=status.HTTP_200_OK):
        try:
            order = run(self.get_object())
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(self.get_serializer(self.get_queryset().get(pk=order.pk)).data, status=code)

    @action(detail=True, methods=["post"])
    def approve(self, request, pk=None):
        return self._respond(lambda order: services.approve_order(order=order, actor=request.user, request=request))

    @action(detail=True, methods=["post"])
    def cancel(self, request, pk=None):
        reason = request.data.get("reason", "")
        return self._respond(
            lambda order: services.cancel_order(order=order, actor=request.user, reason=reason, request=request)
        )

    @action(detail=True, methods=["post"])
    def close(self, request, pk=None):
        reason = request.data.get("reason", "")
        return self._respond(
            lambda order: services.close_order(order=order, actor=request.user, reason=reason, request=request)
        )

    @action(detail=True, methods=["post"])
    def receive(self, request, pk=None):
        """{"lines": [{"line": 4, "quantity": "2", "serial_numbers": "SN1\nSN2"}], "reference_number": "INV-9"}"""
        rows = request.data.get("lines")
        if not isinstance(rows, list):
            raise DRFValidationError({"lines": "يجب إرسال قائمة: [{\"line\": 4, \"quantity\": \"10\"}]"})
        try:
            quantities = {int(row["line"]): row["quantity"] for row in rows}
            serials = {int(row["line"]): str(row.get("serial_numbers", "")) for row in rows}
            batches = {
                int(row["line"]): (str(row.get("batch_number", "")), _date(row.get("expiry_date"), "expiry_date"))
                for row in rows
            }
        except (KeyError, TypeError, ValueError, AttributeError):
            raise DRFValidationError({"lines": "يحتاج كل سطر إلى line و quantity."})
        try:
            receipt = services.receive_order(
                order=self.get_object(),
                actor=request.user,
                quantities=quantities,
                serials=serials,
                batches=batches,
                date=_date(request.data.get("date"), "date"),
                reference_number=request.data.get("reference_number", ""),
                reference_date=_date(request.data.get("reference_date"), "reference_date"),
                request=request,
            )
        except DjangoValidationError as error:
            raise as_api_error(error)
        except ArithmeticError:
            raise DRFValidationError({"lines": "يجب أن تكون الكمية رقمًا."})
        return Response(PurchaseReceiptSerializer(receipt).data, status=status.HTTP_201_CREATED)


@extend_schema(tags=["procurement"])
class PurchaseReceiptViewSet(ArabicMessages, viewsets.GenericViewSet):
    permission_classes = [IsAuthenticated]

    def get_queryset(self):
        warehouses = engine.scope_queryset(self.request.user, codes.VIEW_ORDER, Warehouse.objects.all())
        return PurchaseReceipt.objects.filter(order__warehouse__in=warehouses)

    @action(detail=True, methods=["post"])
    def cancel(self, request, pk=None):
        try:
            receipt = services.cancel_receipt(
                receipt=self.get_object(), actor=request.user, reason=request.data.get("reason", ""), request=request
            )
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(PurchaseReceiptSerializer(receipt).data)


def _reviewable(user):
    return engine.scope_queryset(user, codes.REVIEW_REQUEST, Warehouse.objects.all())


@extend_schema(tags=["procurement"])
class PurchaseRequestViewSet(
    StatsMixin,
    ArabicMessages,
    mixins.ListModelMixin, mixins.RetrieveModelMixin, mixins.CreateModelMixin, viewsets.GenericViewSet
):
    """Each employee sees their own requests; a reviewer sees every request of the warehouses they review.
    ?state= ?mine=true ?warehouse="""

    serializer_class = PurchaseRequestSerializer
    permission_classes = [IsAuthenticated]
    pagination_class = StandardPagination

    def build_stats(self, requests):
        from ..models import RequestState

        mine = requests.filter(requested_by=self.request.user)
        return [
            chart("state", "حالة الطلبات", by_choice(requests, "state", RequestState.choices)),
            chart("mine", "طلباتي", by_choice(mine, "state", RequestState.choices)),
            chart("warehouse", "الطلبات حسب المخزن", by_relation(requests, "warehouse", "warehouse__name_ar")[:6]),
        ]

    def get_queryset(self):
        user = self.request.user
        requests = PurchaseRequest.objects.filter(Q(requested_by=user) | Q(warehouse__in=_reviewable(user)))
        params = self.request.query_params
        if params.get("state"):
            requests = requests.filter(state=params["state"])
        if params.get("mine") == "true":
            requests = requests.filter(requested_by=user)
        warehouse = query_id(self.request, "warehouse")
        if warehouse:
            requests = requests.filter(warehouse_id=warehouse)
        return requests.select_related(
            "warehouse", "requested_by", "reviewed_by", "order"
        ).prefetch_related("lines__item")

    def perform_create(self, serializer):
        data = dict(serializer.validated_data)
        try:
            serializer.instance = purchase_requests.submit_request(
                actor=self.request.user, warehouse=data["warehouse"], reason=data.get("reason", ""),
                lines=data["lines"], request=self.request,
            )
        except DjangoValidationError as error:
            raise as_api_error(error)

    def _respond(self, run, code=status.HTTP_200_OK):
        try:
            result = run(self.get_object())
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response(self.get_serializer(self.get_queryset().get(pk=result.pk)).data, status=code)

    @action(detail=True, methods=["post"])
    def withdraw(self, request, pk=None):
        return self._respond(
            lambda r: purchase_requests.withdraw_request(purchase_request=r, actor=request.user, request=request)
        )

    @action(detail=True, methods=["post"])
    def approve(self, request, pk=None):
        return self._respond(lambda r: purchase_requests.review_request(
            purchase_request=r, actor=request.user, approve=True, note=request.data.get("note", ""), request=request
        ))

    @action(detail=True, methods=["post"])
    def reject(self, request, pk=None):
        return self._respond(lambda r: purchase_requests.review_request(
            purchase_request=r, actor=request.user, approve=False, note=request.data.get("note", ""), request=request
        ))

    @action(detail=True, methods=["post"])
    def order(self, request, pk=None):
        """Body: {supplier, receipt_method, date?, lines: [{line, unit_price, item?}]} -> the new draft order."""
        purchase_request = self.get_object()
        supplier = Supplier.objects.filter(pk=query_body_id(request, "supplier")).first()
        method = ReceiptMethod.objects.filter(pk=query_body_id(request, "receipt_method")).first()
        if supplier is None or method is None:
            raise DRFValidationError({"detail": "يجب اختيار المورد وطريقة الإدخال."})
        prices, items = {}, {}
        for row in request.data.get("lines") or []:
            try:
                line_id = int(row.get("line"))
            except (TypeError, ValueError, AttributeError):
                raise DRFValidationError({"lines": "رقم سطر غير صالح."})
            prices[line_id] = row.get("unit_price")
            if row.get("item"):
                item = Item.objects.filter(pk=row.get("item")).first()
                if item is None:
                    raise DRFValidationError({"lines": "مادة غير موجودة."})
                items[line_id] = item
        try:
            order = purchase_requests.convert_to_order(
                purchase_request=purchase_request, actor=request.user, supplier=supplier, receipt_method=method,
                prices=prices, items=items, date=_date(request.data.get("date"), "date"), request=request,
            )
        except DjangoValidationError as error:
            raise as_api_error(error)
        return Response({"order": order.pk}, status=status.HTTP_201_CREATED)

    @action(detail=False, methods=["get"])
    def warehouses(self, request):
        """The warehouses this user may ask to buy for."""
        rows = engine.scope_queryset(request.user, codes.REQUEST_PURCHASE, Warehouse.objects.filter(is_active=True))
        return Response([{"id": w.pk, "name_ar": w.name_ar} for w in rows.order_by("code")])

    @action(detail=False, methods=["get"])
    def catalogue(self, request):
        """The list of what exists: catalogue items with their intact stock in one warehouse, so an employee sees
        what is missing before asking. ?warehouse= (required) ?search= ?available=true|false ?category="""
        warehouse_id = query_id(request, "warehouse")
        warehouse = Warehouse.objects.filter(pk=warehouse_id).first() if warehouse_id else None
        if warehouse is None:
            raise DRFValidationError({"warehouse": "يجب تحديد المخزن: ?warehouse=1"})
        if not engine.authorize(request.user, codes.REQUEST_PURCHASE, warehouse).allowed:
            raise DRFValidationError({"warehouse": "لا تملك صلاحية طلب الشراء لهذا المخزن."})
        stock = {
            row["item_id"]: row["total"]
            for row in StockMove.objects.filter(warehouse=warehouse, holder__isnull=True, is_damaged=False)
            .values("item_id").annotate(total=Sum("quantity"))
        }
        items = Item.objects.filter(is_active=True).select_related("category").order_by("code")
        search = request.query_params.get("search")
        if search:
            items = items.filter(Q(name_ar__icontains=search) | Q(code__icontains=search) | Q(barcode=search))
        category = query_id(request, "category")
        if category:
            items = items.filter(category_id=category)
        available = request.query_params.get("available")
        in_stock = [item_id for item_id, total in stock.items() if total and total > 0]
        if available == "true":
            items = items.filter(pk__in=in_stock)
        elif available == "false":
            items = items.exclude(pk__in=in_stock)
        page = self.paginate_queryset(items)
        rows = [
            {
                "item": item.pk, "code": item.code, "name": item.name_ar, "category": item.category.name_ar,
                "on_hand": str(stock.get(item.pk) or 0),
            }
            for item in page
        ]
        return self.get_paginated_response(rows)


def query_body_id(request, name):
    try:
        return int(request.data.get(name))
    except (TypeError, ValueError):
        return None
