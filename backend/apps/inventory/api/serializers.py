from decimal import Decimal, InvalidOperation

from rest_framework import serializers
from rest_framework.validators import UniqueTogetherValidator, UniqueValidator

from apps.profile.models import Profile

from ..models import (
    StockDocumentAttachment,
    AttributeValueType, CategoryType, LocationType, UnitOfMeasure,
    Batch, Category, CategoryAttribute, Item, ItemAttributeValue, ItemPackUnit, Location, PeriodClose, ReceiptMethod, SerialMovement, SerialUnit, StockCount, StockCountLine, StockDocument, StockDocumentLine, Supplier, Warehouse,
)


class ArabicUniqueMixin:
    """A repeated code is refused in Arabic like every other message, instead of Django's English default."""

    def get_fields(self):
        fields = super().get_fields()
        for field in fields.values():
            for validator in getattr(field, "validators", []):
                if isinstance(validator, UniqueValidator):
                    validator.message = "هذه القيمة مسجّلة مسبقًا."
        return fields

    def get_validators(self):
        validators = super().get_validators()
        for validator in validators:
            if isinstance(validator, UniqueTogetherValidator):
                validator.message = "يوجد سجل آخر بالقيم نفسها."
        return validators


class CategorySerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    kind_name = serializers.CharField(source="kind.name_ar", read_only=True)
    tracking_display = serializers.CharField(source="get_tracking_display", read_only=True)
    parent_name = serializers.CharField(source="parent.name_ar", read_only=True, default=None)

    class Meta:
        model = Category
        fields = [
            "id", "code", "name_ar", "name_en", "parent", "parent_name", "kind", "kind_name",
            "tracking", "tracking_display", "useful_life_years", "examples", "is_active", "is_approved",
        ]

    def validate_parent(self, parent):
        """A category cannot sit under itself or under one of its own sub-categories."""
        node = parent
        while node is not None and self.instance is not None:
            if node.pk == self.instance.pk:
                raise serializers.ValidationError("لا يجوز أن تكون الفئة تابعة لنفسها أو لإحدى فروعها.")
            node = node.parent
        return parent

    def validate_tracking(self, tracking):
        """Switching tracking once stock has moved would leave old moves without lots or serial numbers."""
        if self.instance is not None and tracking != self.instance.tracking:
            if self.instance.items.filter(moves__isnull=False).exists():
                raise serializers.ValidationError("لمواد هذه الفئة حركات مسجّلة، لذا لا يمكن تغيير طريقة التتبع.")
        return tracking


class ItemSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    category_name = serializers.CharField(source="category.name_ar", read_only=True)
    unit_display = serializers.CharField(source="unit.name_ar", read_only=True)

    class Meta:
        model = Item
        fields = [
            "id", "code", "name_ar", "name_en",
            "category", "category_name",
            "unit", "unit_display",
            "reorder_level", "max_level", "barcode", "brand", "model_number",
            "average_cost", "description", "is_active", "is_approved",
        ]
        read_only_fields = ["average_cost"]

    def validate(self, data):
        reorder = data.get("reorder_level", getattr(self.instance, "reorder_level", 0))
        maximum = data.get("max_level", getattr(self.instance, "max_level", None))
        if maximum is not None and maximum < reorder:
            raise serializers.ValidationError({"max_level": "لا يجوز أن يكون الحد الأعلى أقل من حد إعادة الطلب."})
        return data

    def validate_category(self, category):
        """An item with stock moves keeps its tracking method, so it can only move to a category that tracks alike."""
        item = self.instance
        if item is not None and category.tracking != item.category.tracking and item.moves.exists():
            raise serializers.ValidationError("للمادة حركات مسجّلة، لذا لا يمكن نقلها إلى فئة بطريقة تتبع مختلفة.")
        return category


class StockDocumentLineSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    item_name = serializers.CharField(source="item.name_ar", read_only=True)
    location_name = serializers.CharField(source="location.name", read_only=True, default=None)

    class Meta:
        model = StockDocumentLine
        fields = [
            "id", "item", "item_name", "pack_unit", "pack_count", "quantity", "unit_cost",
            "location", "location_name", "holder", "to_holder", "condition", "is_decrease",
            "batch_number", "expiry_date", "serial_numbers", "notes",
        ]

    def validate(self, data):
        pack_unit, item = data.get("pack_unit"), data.get("item")
        if pack_unit and item and pack_unit.item_id != item.pk:
            raise serializers.ValidationError({"pack_unit": "وحدة التعبئة لا تخص هذه المادة."})
        if pack_unit and not data.get("pack_count"):
            raise serializers.ValidationError({"pack_count": "يجب إدخال عدد العبوات."})
        if not pack_unit and data.get("quantity") is None:
            raise serializers.ValidationError({"quantity": "يجب إدخال الكمية، أو وحدة التعبئة وعددها."})
        return data


class StockDocumentSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    lines = StockDocumentLineSerializer(many=True)
    doc_type_display = serializers.CharField(source="get_doc_type_display", read_only=True)
    state_display = serializers.CharField(source="get_state_display", read_only=True)
    warehouse_name = serializers.CharField(source="warehouse.name_ar", read_only=True)
    approval = serializers.SerializerMethodField()

    def get_approval(self, document):
        from ..services.approval import approval_state

        return approval_state(document, self.context.get("request"))

    class Meta:
        model = StockDocument
        fields = [
            "id", "doc_type", "doc_type_display", "number", "date",
            "state", "state_display", "warehouse", "warehouse_name", "to_warehouse",
            "receipt_method", "supplier", "reference_number", "reference_date", "source", "notes",
            "created_by", "approved_by", "approved_at", "reversal_of", "lines", "approval",
        ]
        read_only_fields = ["number", "state", "source", "created_by", "approved_by", "approved_at", "reversal_of"]


class LocationSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    kind_name = serializers.CharField(source="kind.name_ar", read_only=True)
    parent_name = serializers.CharField(source="parent.name", read_only=True, default=None)

    class Meta:
        model = Location
        fields = ["id", "warehouse", "parent", "parent_name", "code", "name", "kind", "kind_name", "is_active", "is_approved"]


class PersonSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    """A staff member to pick as the receiver of an issue or a transfer."""

    id = serializers.IntegerField(source="pk", read_only=True)
    name = serializers.CharField(read_only=True)
    username = serializers.CharField(source="user.username", read_only=True)

    class Meta:
        model = Profile
        fields = ["id", "name", "username"]


class WarehouseSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    unit_name = serializers.CharField(source="organisation_unit.name_ar", read_only=True)

    class Meta:
        model = Warehouse
        fields = [
            "id", "code", "name_ar", "organisation_unit", "unit_name", "keeper", "phone", "address",
            "is_active", "is_approved",
        ]


class StockCountLineSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    item_name = serializers.CharField(source="item.name_ar", read_only=True)
    difference = serializers.DecimalField(max_digits=12, decimal_places=3, read_only=True)

    class Meta:
        model = StockCountLine
        fields = [
            "id", "item", "item_name", "system_quantity", "counted_quantity", "difference",
            "batch_number", "expiry_date", "serial_numbers", "notes",
        ]


class StockCountSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    lines = StockCountLineSerializer(many=True, read_only=True)
    state_display = serializers.CharField(source="get_state_display", read_only=True)
    adjustment_number = serializers.CharField(source="adjustment.number", read_only=True, default=None)
    warehouse_name = serializers.CharField(source="warehouse.name_ar", read_only=True)
    scope_display = serializers.CharField(source="get_scope_display", read_only=True)

    class Meta:
        model = StockCount
        fields = [
            "id", "warehouse", "warehouse_name", "date", "scope", "scope_display", "is_annual", "year",
            "state", "state_display", "notes",
            "adjustment", "adjustment_number", "created_by", "posted_by", "posted_at", "lines",
        ]
        read_only_fields = ["year", "state", "adjustment", "created_by", "posted_by", "posted_at"]
        extra_kwargs = {"date": {"required": False}}


class PeriodCloseSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    warehouse_name = serializers.CharField(source="warehouse.name_ar", read_only=True)

    class Meta:
        model = PeriodClose
        fields = [
            "id", "warehouse", "warehouse_name", "closed_until", "notes", "closed_by", "created_at",
            "reopened_by", "reopened_at", "reopen_reason",
        ]
        read_only_fields = ["closed_by", "created_at", "reopened_by", "reopened_at", "reopen_reason"]


class ReceiptMethodSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    class Meta:
        model = ReceiptMethod
        fields = [
            "id", "code", "name_ar", "requires_supplier", "requires_reference", "description",
            "is_active", "is_approved",
        ]


class SupplierSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    class Meta:
        model = Supplier
        fields = [
            "id", "code", "name_ar", "contact_person", "phone", "email", "address", "tax_number",
            "commercial_register", "notes", "is_active", "is_approved",
        ]


class SerialUnitSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    item_code = serializers.CharField(source="item.code", read_only=True)
    item_name = serializers.CharField(source="item.name_ar", read_only=True)
    status_display = serializers.CharField(source="get_status_display", read_only=True)
    holder_name = serializers.CharField(source="holder", read_only=True, default=None)

    class Meta:
        model = SerialUnit
        fields = [
            "id", "item", "item_code", "item_name", "serial_number", "status", "status_display",
            "warehouse", "holder", "holder_name", "is_damaged",
        ]


class SerialMovementSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    document = serializers.CharField(source="line.document.number", read_only=True)
    doc_type = serializers.CharField(source="line.document.get_doc_type_display", read_only=True)
    date = serializers.DateField(source="line.document.date", read_only=True)

    class Meta:
        model = SerialMovement
        fields = [
            "id", "date", "document", "doc_type", "before_status", "after_status",
            "after_warehouse", "after_holder", "after_damaged", "reversed",
        ]


class BatchSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    item_name = serializers.CharField(source="item.name_ar", read_only=True)

    class Meta:
        model = Batch
        fields = ["id", "item", "item_name", "batch_number", "expiry_date"]


class LookupSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    """The same four fields for every editable short list."""

    class Meta:
        fields = ["id", "code", "name_ar", "is_active", "is_approved"]


def lookup_serializer(lookup_model):
    meta = type("Meta", (LookupSerializer.Meta,), {"model": lookup_model})
    return type(f"{lookup_model.__name__}Serializer", (LookupSerializer,), {"Meta": meta})


UnitOfMeasureSerializer = lookup_serializer(UnitOfMeasure)
CategoryTypeSerializer = lookup_serializer(CategoryType)
LocationTypeSerializer = lookup_serializer(LocationType)
AttributeValueTypeSerializer = lookup_serializer(AttributeValueType)


class ItemPackUnitSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    unit_display = serializers.CharField(source="item.unit.name_ar", read_only=True)

    class Meta:
        model = ItemPackUnit
        fields = ["id", "item", "name", "quantity", "unit_display"]

    def validate_item(self, item):
        # A pack unit already written on documents keeps its item; moving it would rewrite their quantities.
        if self.instance is not None and item != self.instance.item and StockDocumentLine.objects.filter(pack_unit=self.instance).exists():
            raise serializers.ValidationError("وحدة التعبئة مستعملة في مستندات، لذا لا يمكن نقلها إلى مادة أخرى.")
        return item


class CategoryAttributeSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    value_type_name = serializers.CharField(source="value_type.name_ar", read_only=True)
    value_type_code = serializers.CharField(source="value_type.code", read_only=True)

    class Meta:
        model = CategoryAttribute
        fields = ["id", "category", "name", "value_type", "value_type_name", "value_type_code", "unit", "options", "is_required"]

    def validate(self, data):
        value_type = data.get("value_type", getattr(self.instance, "value_type", None))
        options = data.get("options", getattr(self.instance, "options", ""))
        if value_type is not None and value_type.code == "CHOICE" and not choices_of(options):
            raise serializers.ValidationError({"options": "يجب إدخال خيار واحد على الأقل لنوع «اختيار من قائمة»."})
        return data


def choices_of(options):
    return [line.strip() for line in (options or "").splitlines() if line.strip()]


class ItemAttributeValueSerializer(ArabicUniqueMixin, serializers.ModelSerializer):
    attribute_name = serializers.CharField(source="attribute.name", read_only=True)
    attribute_unit = serializers.CharField(source="attribute.unit", read_only=True)

    class Meta:
        model = ItemAttributeValue
        fields = ["id", "item", "attribute", "attribute_name", "attribute_unit", "value"]

    def validate(self, data):
        item = data.get("item", getattr(self.instance, "item", None))
        attribute = data.get("attribute", getattr(self.instance, "attribute", None))
        value = str(data.get("value", getattr(self.instance, "value", ""))).strip()
        # The attribute must come from the item's category or one of the categories above it.
        node, allowed = item.category, set()
        while node is not None:
            allowed.add(node.pk)
            node = node.parent
        if attribute.category_id not in allowed:
            raise serializers.ValidationError({"attribute": "هذه الخاصية لا تخص فئة المادة."})
        if not value:
            raise serializers.ValidationError({"value": "يجب إدخال القيمة."})
        code = attribute.value_type.code
        if code == "NUMBER":
            try:
                Decimal(value)
            except InvalidOperation:
                raise serializers.ValidationError({"value": "يجب أن تكون القيمة رقمًا."})
        if code == "CHOICE" and value not in choices_of(attribute.options):
            raise serializers.ValidationError({"value": f"القيم المقبولة: {'، '.join(choices_of(attribute.options))}."})
        data["value"] = value
        return data


class StockDocumentAttachmentSerializer(serializers.ModelSerializer):
    uploaded_by_name = serializers.SerializerMethodField()

    class Meta:
        model = StockDocumentAttachment
        fields = ["id", "document", "original_name", "content_type", "size", "note", "source", "source_details",
                  "uploaded_by_name", "created_at"]
        read_only_fields = fields

    def get_uploaded_by_name(self, attachment):
        user = attachment.uploaded_by
        return str(getattr(user, "profile", "") or user.get_username())
