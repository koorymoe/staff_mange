from decimal import Decimal

from django.conf import settings
from django.core.validators import MinValueValidator
from django.db import models

from apps.inventory.models import Item, ReceiptMethod, StockDocument, Supplier, Warehouse
from core.models import TimeStampedModel


class OrderState(models.TextChoices):
    DRAFT = "DRAFT", "مسودة"
    APPROVED = "APPROVED", "معتمد"
    CLOSED = "CLOSED", "مغلق"
    CANCELLED = "CANCELLED", "ملغى"


class PurchaseOrder(TimeStampedModel):
    number = models.CharField("رقم الأمر", max_length=30, unique=True, null=True, blank=True, editable=False)
    supplier = models.ForeignKey(Supplier, on_delete=models.PROTECT, related_name="purchase_orders", verbose_name="المورد")
    warehouse = models.ForeignKey(
        Warehouse, on_delete=models.PROTECT, related_name="purchase_orders", verbose_name="المخزن المستلم"
    )
    receipt_method = models.ForeignKey(
        ReceiptMethod,
        on_delete=models.PROTECT,
        related_name="purchase_orders",
        verbose_name="طريقة الإدخال",
        help_text="تُكتب على مستندات الإدخال الناتجة عن هذا الأمر.",
    )
    date = models.DateField("تاريخ الأمر")
    expected_date = models.DateField("تاريخ التجهيز المتوقع", null=True, blank=True)
    state = models.CharField(
        "الحالة", max_length=10, choices=OrderState.choices, default=OrderState.DRAFT, editable=False
    )
    notes = models.TextField("ملاحظات", blank=True)
    created_by = models.ForeignKey(
        settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="أنشأه", editable=False
    )
    approved_by = models.ForeignKey(
        settings.AUTH_USER_MODEL,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="+",
        verbose_name="اعتمده",
        editable=False,
    )
    approved_at = models.DateTimeField("تاريخ الاعتماد", null=True, blank=True, editable=False)
    closed_by = models.ForeignKey(
        settings.AUTH_USER_MODEL,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="+",
        verbose_name="أغلقه / ألغاه",
        editable=False,
        help_text="فارغ إذا أُغلق الأمر تلقائيًا لوصول جميع المواد.",
    )
    closed_at = models.DateTimeField("تاريخ الغلق", null=True, blank=True, editable=False)
    close_reason = models.TextField("سبب الغلق / الإلغاء", blank=True, editable=False)

    class Meta:
        verbose_name = "أمر شراء"
        verbose_name_plural = "أوامر الشراء"
        ordering = ["-date", "-id"]

    def __str__(self):
        return f"أمر شراء {self.number or '(مسودة)'}"


class PurchaseOrderLine(TimeStampedModel):
    order = models.ForeignKey(PurchaseOrder, on_delete=models.CASCADE, related_name="lines", verbose_name="الأمر")
    item = models.ForeignKey(Item, on_delete=models.PROTECT, related_name="+", verbose_name="المادة")
    quantity = models.DecimalField(
        "الكمية المطلوبة", max_digits=12, decimal_places=3, validators=[MinValueValidator(Decimal("0.001"))]
    )
    unit_price = models.DecimalField(
        "سعر الوحدة", max_digits=14, decimal_places=2, validators=[MinValueValidator(Decimal("0"))]
    )
    received_quantity = models.DecimalField(
        "الكمية المستلمة", max_digits=12, decimal_places=3, default=0, editable=False
    )

    class Meta:
        verbose_name = "سطر أمر شراء"
        verbose_name_plural = "أسطر أمر الشراء"

    @property
    def remaining(self):
        return self.quantity - self.received_quantity

    def __str__(self):
        return f"{self.item.name_ar} × {self.quantity}"


class PurchaseReceipt(TimeStampedModel):
    """One delivery against an order: the inventory receipt document it produced, line by line."""

    order = models.ForeignKey(PurchaseOrder, on_delete=models.PROTECT, related_name="receipts", verbose_name="الأمر")
    document = models.OneToOneField(
        StockDocument, on_delete=models.PROTECT, related_name="purchase_receipt", verbose_name="مستند الإدخال"
    )
    is_cancelled = models.BooleanField("ملغى", default=False, editable=False)

    class Meta:
        verbose_name = "استلام أمر شراء"
        verbose_name_plural = "استلامات أوامر الشراء"
        ordering = ["-id"]

    def __str__(self):
        return f"{self.order} ← {self.document.number}"


class PurchaseReceiptLine(TimeStampedModel):
    receipt = models.ForeignKey(PurchaseReceipt, on_delete=models.CASCADE, related_name="lines")
    order_line = models.ForeignKey(PurchaseOrderLine, on_delete=models.PROTECT, related_name="receipt_lines")
    quantity = models.DecimalField("الكمية", max_digits=12, decimal_places=3)

    class Meta:
        verbose_name = "سطر استلام"
        verbose_name_plural = "أسطر الاستلام"


class OrderSequence(TimeStampedModel):
    year = models.PositiveSmallIntegerField("السنة", unique=True)
    last_number = models.PositiveIntegerField("آخر رقم", default=0)

    class Meta:
        verbose_name = "تسلسل أوامر الشراء"
        verbose_name_plural = "تسلسلات أوامر الشراء"

    def __str__(self):
        return f"{self.year}: {self.last_number}"


class RequestState(models.TextChoices):
    SUBMITTED = "SUBMITTED", "مقدَّم"
    APPROVED = "APPROVED", "موافق عليه"
    REJECTED = "REJECTED", "مرفوض"
    ORDERED = "ORDERED", "حُوِّل إلى أمر شراء"
    WITHDRAWN = "WITHDRAWN", "مسحوب"


class PurchaseRequest(TimeStampedModel):
    """An employee asks for materials the warehouse does not have. A reviewer approves or rejects it, and an
    approved request becomes a draft purchase order."""

    warehouse = models.ForeignKey(
        Warehouse, on_delete=models.PROTECT, related_name="purchase_requests", verbose_name="المخزن"
    )
    reason = models.TextField("سبب الطلب")
    state = models.CharField(
        "الحالة", max_length=10, choices=RequestState.choices, default=RequestState.SUBMITTED, editable=False
    )
    requested_by = models.ForeignKey(
        settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", verbose_name="قدّمه", editable=False
    )
    reviewed_by = models.ForeignKey(
        settings.AUTH_USER_MODEL,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="+",
        verbose_name="راجعه",
        editable=False,
    )
    reviewed_at = models.DateTimeField("تاريخ المراجعة", null=True, blank=True, editable=False)
    review_note = models.TextField("ملاحظة المراجعة", blank=True, editable=False)
    order = models.ForeignKey(
        PurchaseOrder,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="requests",
        verbose_name="أمر الشراء",
        editable=False,
    )

    class Meta:
        verbose_name = "طلب شراء"
        verbose_name_plural = "طلبات الشراء"
        ordering = ["-id"]

    def __str__(self):
        return f"طلب شراء #{self.pk}"


class PurchaseRequestLine(TimeStampedModel):
    """A material from the catalogue, or, when it is not in the catalogue at all, a description of it."""

    request = models.ForeignKey(PurchaseRequest, on_delete=models.CASCADE, related_name="lines", verbose_name="الطلب")
    item = models.ForeignKey(
        Item, on_delete=models.PROTECT, null=True, blank=True, related_name="+", verbose_name="المادة"
    )
    description = models.CharField(
        "وصف المادة", max_length=255, blank=True, help_text="للمادة غير الموجودة في الكتالوج."
    )
    quantity = models.DecimalField(
        "الكمية", max_digits=12, decimal_places=3, validators=[MinValueValidator(Decimal("0.001"))]
    )

    class Meta:
        verbose_name = "سطر طلب شراء"
        verbose_name_plural = "أسطر طلب الشراء"

    def __str__(self):
        return f"{self.item.name_ar if self.item else self.description} × {self.quantity}"
