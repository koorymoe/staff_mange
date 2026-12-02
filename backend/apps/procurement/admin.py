from django.contrib import admin, messages
from django.core.exceptions import PermissionDenied, ValidationError

from .models import OrderState, PurchaseOrder, PurchaseOrderLine, PurchaseReceipt, PurchaseReceiptLine
from .services import approve_order, receive_order


class PurchaseOrderLineInline(admin.TabularInline):
    model = PurchaseOrderLine
    extra = 1
    autocomplete_fields = ("item",)
    readonly_fields = ("received_quantity", "remaining")
    fields = ("item", "quantity", "unit_price", "received_quantity", "remaining")

    @admin.display(description="الباقي")
    def remaining(self, line):
        return line.remaining if line.pk else "-"


class PurchaseReceiptInline(admin.TabularInline):
    model = PurchaseReceipt
    extra = 0
    fields = ("document", "is_cancelled", "created_at")
    readonly_fields = fields

    def has_add_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False


@admin.register(PurchaseOrder)
class PurchaseOrderAdmin(admin.ModelAdmin):
    list_display = ("number", "date", "supplier", "warehouse", "receipt_method", "state", "created_by")
    list_filter = ("state", "warehouse", "receipt_method")
    search_fields = ("number", "supplier__name_ar", "notes")
    autocomplete_fields = ("supplier",)
    readonly_fields = (
        "number", "state", "created_by", "approved_by", "approved_at", "closed_by", "closed_at", "close_reason",
    )
    inlines = [PurchaseOrderLineInline, PurchaseReceiptInline]
    actions = ["approve_selected", "receive_remaining"]

    def save_model(self, request, obj, form, change):
        if not change:
            obj.created_by = request.user
        super().save_model(request, obj, form, change)

    def has_change_permission(self, request, obj=None):
        if obj is not None and obj.state != OrderState.DRAFT:
            return False
        return super().has_change_permission(request, obj)

    def has_delete_permission(self, request, obj=None):
        if obj is not None and obj.state != OrderState.DRAFT:
            return False
        return super().has_delete_permission(request, obj)

    def _run(self, request, queryset, action, done):
        for order in queryset:
            try:
                result = action(order)
            except (ValidationError, PermissionDenied) as error:
                self.message_user(request, f"{order}: {error}", messages.ERROR)
            else:
                self.message_user(request, done(order, result), messages.SUCCESS)

    @admin.action(description="اعتماد الأوامر المحددة")
    def approve_selected(self, request, queryset):
        self._run(
            request,
            queryset,
            lambda order: approve_order(order=order, actor=request.user, request=request),
            lambda order, approved: f"اعتُمد {approved.number}",
        )

    @admin.action(description="استلام كل الباقي (تجهيز كامل)")
    def receive_remaining(self, request, queryset):
        def receive(order):
            quantities = {line.pk: line.remaining for line in order.lines.all() if line.remaining > 0}
            return receive_order(order=order, actor=request.user, quantities=quantities, request=request)

        self._run(request, queryset, receive, lambda order, receipt: f"{order}: أُنشئ {receipt.document.number}")


class PurchaseReceiptLineInline(admin.TabularInline):
    model = PurchaseReceiptLine
    extra = 0
    readonly_fields = ("order_line", "quantity")

    def has_add_permission(self, request, obj=None):
        return False


@admin.register(PurchaseReceipt)
class PurchaseReceiptAdmin(admin.ModelAdmin):
    list_display = ("order", "document", "is_cancelled", "created_at")
    list_filter = ("is_cancelled",)
    inlines = [PurchaseReceiptLineInline]

    def has_add_permission(self, request):
        return False

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False
