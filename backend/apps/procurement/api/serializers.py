from rest_framework import serializers

from ..models import PurchaseOrder, PurchaseOrderLine, PurchaseReceipt, PurchaseRequest, PurchaseRequestLine


class PurchaseOrderLineSerializer(serializers.ModelSerializer):
    item_name = serializers.CharField(source="item.name_ar", read_only=True)
    remaining = serializers.DecimalField(max_digits=12, decimal_places=3, read_only=True)

    class Meta:
        model = PurchaseOrderLine
        fields = ["id", "item", "item_name", "quantity", "unit_price", "received_quantity", "remaining"]
        read_only_fields = ["received_quantity"]


class PurchaseReceiptSerializer(serializers.ModelSerializer):
    document_number = serializers.CharField(source="document.number", read_only=True)

    class Meta:
        model = PurchaseReceipt
        fields = ["id", "document", "document_number", "is_cancelled", "created_at"]


class PurchaseOrderSerializer(serializers.ModelSerializer):
    lines = PurchaseOrderLineSerializer(many=True)
    receipts = PurchaseReceiptSerializer(many=True, read_only=True)
    supplier_name = serializers.CharField(source="supplier.name_ar", read_only=True)
    warehouse_name = serializers.CharField(source="warehouse.name_ar", read_only=True)
    state_display = serializers.CharField(source="get_state_display", read_only=True)

    class Meta:
        model = PurchaseOrder
        fields = [
            "id", "number", "date", "expected_date", "supplier", "supplier_name", "warehouse", "warehouse_name", "receipt_method",
            "state", "state_display", "notes", "created_by", "approved_by", "approved_at",
            "closed_by", "closed_at", "close_reason", "lines", "receipts",
        ]
        read_only_fields = [
            "number", "state", "created_by", "approved_by", "approved_at", "closed_by", "closed_at", "close_reason",
        ]


class PurchaseRequestLineSerializer(serializers.ModelSerializer):
    item_name = serializers.CharField(source="item.name_ar", read_only=True, default=None)
    item_code = serializers.CharField(source="item.code", read_only=True, default=None)

    class Meta:
        model = PurchaseRequestLine
        fields = ["id", "item", "item_name", "item_code", "description", "quantity"]
        extra_kwargs = {"item": {"required": False, "allow_null": True}, "description": {"required": False}}


def _name(user):
    return str(getattr(user, "profile", "") or user.get_username()) if user else ""


class PurchaseRequestSerializer(serializers.ModelSerializer):
    lines = PurchaseRequestLineSerializer(many=True)
    state_display = serializers.CharField(source="get_state_display", read_only=True)
    warehouse_name = serializers.CharField(source="warehouse.name_ar", read_only=True)
    requested_by_name = serializers.SerializerMethodField()
    reviewed_by_name = serializers.SerializerMethodField()
    order_number = serializers.CharField(source="order.number", read_only=True, default=None)

    class Meta:
        model = PurchaseRequest
        fields = [
            "id", "warehouse", "warehouse_name", "reason", "state", "state_display",
            "requested_by", "requested_by_name", "created_at",
            "reviewed_by", "reviewed_by_name", "reviewed_at", "review_note", "order", "order_number", "lines",
        ]
        read_only_fields = ["state", "requested_by", "reviewed_by", "reviewed_at", "review_note", "order"]

    def get_requested_by_name(self, obj):
        return _name(obj.requested_by)

    def get_reviewed_by_name(self, obj):
        return _name(obj.reviewed_by)
