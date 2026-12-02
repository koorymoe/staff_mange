from django import forms
from django.contrib import admin, messages
from django.core.exceptions import PermissionDenied, ValidationError

from .models import (
    AttributeValueType, CategoryType, LocationType, UnitOfMeasure,
    Batch, Category, CategoryAttribute, Item, ItemAttributeValue, ItemPackUnit, Location, PeriodClose,
    ReceiptMethod, SerialMovement, SerialUnit, StockCount, StockCountLine, StockDocument, StockDocumentLine,
    StockMove, Supplier, Warehouse,
)
from .models.choices import CountScope, CountState, DocumentState
from apps.authorization import engine

from . import codes
from .services import periods, stocktake
from .services.documents import approve_document


class LookupAdmin(admin.ModelAdmin):
    list_display = ("code", "name_ar", "is_active", "is_approved")
    list_filter = ("is_active", "is_approved")
    search_fields = ("code", "name_ar")


for lookup in (UnitOfMeasure, CategoryType, LocationType, AttributeValueType):
    admin.site.register(lookup, LookupAdmin)


class CategoryAttributeInline(admin.TabularInline):
    model = CategoryAttribute
    extra = 0


@admin.register(Category)
class CategoryAdmin(admin.ModelAdmin):
    list_display = ("code", "name_ar", "parent", "kind", "tracking", "is_active", "is_approved")
    list_filter = ("kind", "tracking", "is_active", "is_approved")
    search_fields = ("code", "name_ar", "name_en")
    inlines = [CategoryAttributeInline]


class ItemPackUnitInline(admin.TabularInline):
    model = ItemPackUnit
    extra = 0


class ItemAttributeValueInline(admin.TabularInline):
    model = ItemAttributeValue
    extra = 0


@admin.register(Item)
class ItemAdmin(admin.ModelAdmin):
    list_display = ("code", "name_ar", "category", "unit", "reorder_level", "is_active", "is_approved")
    list_filter = ("category", "unit", "is_active", "is_approved")
    search_fields = ("code", "name_ar", "name_en", "barcode", "brand", "model_number")
    autocomplete_fields = ("category",)
    inlines = [ItemPackUnitInline, ItemAttributeValueInline]


class LocationInline(admin.TabularInline):
    model = Location
    extra = 0


@admin.register(Warehouse)
class WarehouseAdmin(admin.ModelAdmin):
    list_display = ("code", "name_ar", "organisation_unit", "keeper", "is_active", "is_approved")
    list_filter = ("is_active", "is_approved")
    search_fields = ("code", "name_ar")
    autocomplete_fields = ("organisation_unit", "keeper")
    inlines = [LocationInline]


@admin.register(ReceiptMethod)
class ReceiptMethodAdmin(admin.ModelAdmin):
    list_display = ("code", "name_ar", "requires_supplier", "requires_reference", "is_active", "is_approved")
    list_filter = ("is_active", "is_approved")
    search_fields = ("code", "name_ar")


@admin.register(Supplier)
class SupplierAdmin(admin.ModelAdmin):
    list_display = ("code", "name_ar", "contact_person", "phone", "tax_number", "is_active", "is_approved")
    list_filter = ("is_active", "is_approved")
    search_fields = ("code", "name_ar", "tax_number", "commercial_register", "contact_person")


class StockDocumentLineInline(admin.TabularInline):
    model = StockDocumentLine
    extra = 1
    autocomplete_fields = ("item",)


class StockDocumentForm(forms.ModelForm):
    """A new draft needs inventory.create_document on its warehouse; refused here, under the field."""

    user = None

    def clean_warehouse(self):
        warehouse = self.cleaned_data["warehouse"]
        if self.instance.pk is None and not engine.authorize(self.user, codes.CREATE_DOCUMENT, warehouse).allowed:
            raise ValidationError("لا تملك صلاحية إنشاء مستند لهذا المخزن.")
        return warehouse


@admin.register(StockDocument)
class StockDocumentAdmin(admin.ModelAdmin):
    form = StockDocumentForm

    def get_form(self, request, obj=None, **kwargs):
        # get_form builds a fresh form class per request, so the user set on it is this request's only.
        form = super().get_form(request, obj, **kwargs)
        form.user = request.user
        return form

    list_display = ("number", "doc_type", "date", "warehouse", "state", "created_by")
    list_filter = ("doc_type", "state", "warehouse", "receipt_method")
    search_fields = ("number", "notes", "reference_number", "supplier__name_ar")
    autocomplete_fields = ("supplier",)
    readonly_fields = ("number", "state", "source", "created_by", "approved_by", "approved_at")
    inlines = [StockDocumentLineInline]

    actions = ["approve_selected"]

    def save_model(self, request, obj, form, change):
        if not change:
            obj.created_by = request.user
        super().save_model(request, obj, form, change)

    def has_change_permission(self, request, obj=None):
        if obj is not None and obj.state != DocumentState.DRAFT:
            return False
        return super().has_change_permission(request, obj)

    def has_delete_permission(self, request, obj=None):
        if obj is not None and obj.state != DocumentState.DRAFT:
            return False
        return super().has_delete_permission(request, obj)

    @admin.action(description="اعتماد المستندات المحددة")
    def approve_selected(self, request, queryset):
        for document in queryset:
            try:
                approve_document(document=document, actor=request.user, request=request)
            except (ValidationError, PermissionDenied) as error:
                self.message_user(request, f"{document}: {error}", messages.ERROR)
            else:
                document.refresh_from_db()
                self.message_user(request, f"اعتُمد {document.number}", messages.SUCCESS)


@admin.register(StockMove)
class StockMoveAdmin(admin.ModelAdmin):
    list_display = ("date", "document", "item", "warehouse", "holder", "quantity", "is_damaged")
    list_filter = ("warehouse", "is_damaged")
    search_fields = ("item__code", "item__name_ar", "document__number")

    def has_add_permission(self, request):
        return False

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False


class StockCountLineInline(admin.TabularInline):
    model = StockCountLine
    extra = 0
    autocomplete_fields = ("item",)
    readonly_fields = ("system_quantity", "difference")
    fields = (
        "item", "system_quantity", "counted_quantity", "difference",
        "batch_number", "expiry_date", "serial_numbers", "notes",
    )

    @admin.display(description="الفرق")
    def difference(self, line):
        return line.difference


class StockCountAdminForm(forms.ModelForm):
    class Meta:
        model = StockCount
        fields = "__all__"

    def clean(self):
        data = super().clean()
        # The annual rule is checked here too, so the admin cannot open a second count for the same year and type.
        if self.instance.pk is None and data.get("is_annual") and data.get("warehouse") and data.get("date"):
            stocktake.check_annual(data["warehouse"], data["date"].year, data.get("scope") or CountScope.ALL)
        return data


@admin.register(StockCount)
class StockCountAdmin(admin.ModelAdmin):
    form = StockCountAdminForm
    list_display = ("id", "warehouse", "date", "scope", "is_annual", "year", "state", "adjustment", "created_by")
    list_filter = ("state", "scope", "is_annual", "year", "warehouse")
    readonly_fields = ("state", "year", "adjustment", "created_by", "posted_by", "posted_at")
    inlines = [StockCountLineInline]

    def get_readonly_fields(self, request, obj=None):
        # The type decides which lines were filled, so it is fixed once the count is open.
        if obj is not None:
            return self.readonly_fields + ("scope", "is_annual")
        return self.readonly_fields

    actions = ["post_selected"]

    def save_model(self, request, obj, form, change):
        if not change:
            obj.created_by = request.user
            obj.year = obj.date.year if obj.is_annual else None
        super().save_model(request, obj, form, change)
        if not change:
            stocktake.fill_lines(obj)

    def has_change_permission(self, request, obj=None):
        if obj is not None and obj.state != CountState.DRAFT:
            return False
        return super().has_change_permission(request, obj)

    def has_delete_permission(self, request, obj=None):
        if obj is not None and obj.state != CountState.DRAFT:
            return False
        return super().has_delete_permission(request, obj)

    @admin.action(description="ترحيل الجرد المحدد")
    def post_selected(self, request, queryset):
        for count in queryset:
            try:
                count = stocktake.post_count(count=count, actor=request.user, request=request)
            except (ValidationError, PermissionDenied) as error:
                self.message_user(request, f"{count}: {error}", messages.ERROR)
            else:
                done = f"وبالتسوية {count.adjustment.number}" if count.adjustment else "وبدون فروقات"
                self.message_user(request, f"رُحّل {count} {done}", messages.SUCCESS)


class PeriodCloseForm(forms.ModelForm):
    class Meta:
        model = PeriodClose
        fields = ["warehouse", "closed_until", "notes"]

    def clean(self):
        data = super().clean()
        if data.get("warehouse") and data.get("closed_until"):
            periods.validate_close(data["warehouse"], data["closed_until"])
        return data


@admin.register(PeriodClose)
class PeriodCloseAdmin(admin.ModelAdmin):
    form = PeriodCloseForm
    list_display = ("warehouse", "closed_until", "closed_by", "created_at")
    list_filter = ("warehouse",)

    def save_model(self, request, obj, form, change):
        closing = periods.close_period(
            warehouse=obj.warehouse, until=obj.closed_until, actor=request.user, notes=obj.notes, request=request
        )
        obj.pk = closing.pk

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False


class SerialMovementInline(admin.TabularInline):
    model = SerialMovement
    extra = 0
    fields = ("line", "before_status", "after_status", "after_warehouse", "after_holder", "after_damaged", "reversed")
    readonly_fields = fields

    def has_add_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False


@admin.register(SerialUnit)
class SerialUnitAdmin(admin.ModelAdmin):
    list_display = ("serial_number", "item", "status", "warehouse", "holder", "is_damaged")
    list_filter = ("status", "warehouse", "is_damaged")
    search_fields = ("serial_number", "item__code", "item__name_ar")
    inlines = [SerialMovementInline]

    def has_add_permission(self, request):
        return False

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False


@admin.register(Batch)
class BatchAdmin(admin.ModelAdmin):
    list_display = ("batch_number", "item", "expiry_date")
    list_filter = ("expiry_date",)
    search_fields = ("batch_number", "item__code", "item__name_ar")

    def has_add_permission(self, request):
        return False

    def has_delete_permission(self, request, obj=None):
        return False
