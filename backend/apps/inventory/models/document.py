from decimal import Decimal

from django.conf import settings
from django.core.exceptions import ValidationError
from django.core.validators import MinValueValidator
from django.db import models

from apps.organisation.models import OrganisationUnit
from core.models import TimeStampedModel

from .choices import DocumentState, DocumentType, ItemCondition
from .item import Item, ItemPackUnit
from .receipt import ReceiptMethod, Supplier
from .warehouse import Location, Warehouse


class StockDocument(TimeStampedModel):
    doc_type = models.CharField("نوع المستند", max_length=20, choices=DocumentType.choices)
    number = models.CharField("رقم المستند", max_length=30, unique=True, null=True, blank=True, editable=False)
    date = models.DateField("تاريخ المستند")
    state = models.CharField(
        "الحالة", max_length=12, choices=DocumentState.choices, default=DocumentState.DRAFT, editable=False
    )
    warehouse = models.ForeignKey(
        Warehouse, on_delete=models.PROTECT, related_name="documents", verbose_name="المخزن"
    )
    to_warehouse = models.ForeignKey(
        Warehouse,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="incoming_documents",
        verbose_name="إلى مخزن",
    )
    reversal_of = models.ForeignKey(
        "self",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="reversals",
        verbose_name="عكس للمستند",
        editable=False,
    )
    receipt_method = models.ForeignKey(
        ReceiptMethod,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="documents",
        verbose_name="طريقة الإدخال",
    )
    supplier = models.ForeignKey(
        Supplier, on_delete=models.PROTECT, null=True, blank=True, related_name="documents", verbose_name="الجهة المورِّدة"
    )
    source = models.CharField(
        "صادر من",
        max_length=100,
        blank=True,
        editable=False,
        help_text="إذا أُنشئ المستند من تطبيق آخر (مثل أمر شراء)، فلا يُلغى إلا من هناك.",
    )
    reference_number = models.CharField("رقم الفاتورة / الكتاب", max_length=50, blank=True)
    reference_date = models.DateField("تاريخ الفاتورة / الكتاب", null=True, blank=True)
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

    class Meta:
        verbose_name = "مستند مخزني"
        verbose_name_plural = "المستندات المخزنية"
        ordering = ["-date", "-id"]

    def __str__(self):
        return f"{self.get_doc_type_display()} {self.number or '(مسودة)'}"


class StockDocumentLine(TimeStampedModel):
    document = models.ForeignKey(
        StockDocument, on_delete=models.CASCADE, related_name="lines", verbose_name="المستند"
    )
    item = models.ForeignKey(Item, on_delete=models.PROTECT, related_name="document_lines", verbose_name="المادة")
    pack_unit = models.ForeignKey(
        ItemPackUnit,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="+",
        verbose_name="وحدة التعبئة",
        help_text="اختياري، مثل «كرتون». إذا حُدّدت، تُحسب الكمية = عدد العبوات × محتوى العبوة.",
    )
    pack_count = models.DecimalField(
        "عدد العبوات",
        max_digits=12,
        decimal_places=3,
        null=True,
        blank=True,
        validators=[MinValueValidator(Decimal("0.001"))],
    )
    quantity = models.DecimalField(
        "الكمية",
        max_digits=12,
        decimal_places=3,
        blank=True,
        validators=[MinValueValidator(Decimal("0.001"))],
        help_text="بوحدة المادة الأساسية. تُحسب تلقائيًا عند إدخال وحدة التعبئة وعددها.",
    )
    unit_cost = models.DecimalField("سعر الوحدة", max_digits=14, decimal_places=2, default=0)
    location = models.ForeignKey(
        Location, on_delete=models.PROTECT, null=True, blank=True, related_name="+", verbose_name="الموقع"
    )
    holder = models.ForeignKey(
        "profile.Profile",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="inventory_lines",
        verbose_name="المستلم / صاحب الذمة",
    )
    to_holder = models.ForeignKey(
        "profile.Profile",
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="incoming_inventory_lines",
        verbose_name="إلى موظف",
    )
    holder_unit = models.ForeignKey(
        OrganisationUnit,
        on_delete=models.PROTECT,
        null=True,
        blank=True,
        related_name="+",
        verbose_name="وحدة المستلم وقت الحركة",
    )
    condition = models.CharField("الحالة", max_length=10, choices=ItemCondition.choices, blank=True)
    is_decrease = models.BooleanField("نقص (للتسوية)", default=False)
    batch_number = models.CharField(
        "رقم الدفعة",
        max_length=100,
        blank=True,
        help_text="للمواد المتتبَّعة بالدفعة: مطلوب في الإدخال، واختياري في الصرف (إذا تُرك فارغًا يُصرف من الدفعة الأقرب انتهاءً).",
    )
    expiry_date = models.DateField("تاريخ الانتهاء", null=True, blank=True, help_text="لدفعة جديدة عند الإدخال.")
    serial_numbers = models.TextField(
        "الأرقام التسلسلية",
        blank=True,
        help_text="للمواد المتتبَّعة برقم تسلسلي: رقم في كل سطر (أو مفصولة بفاصلة)، ويساوي عددها الكمية.",
    )
    notes = models.CharField("ملاحظات", max_length=255, blank=True)

    class Meta:
        verbose_name = "سطر مستند"
        verbose_name_plural = "أسطر المستند"

    def clean(self):
        super().clean()
        if self.pack_unit_id and self.item_id and self.pack_unit.item_id != self.item_id:
            raise ValidationError({"pack_unit": "وحدة التعبئة لا تخص هذه المادة."})
        if self.pack_unit_id and not self.pack_count:
            raise ValidationError({"pack_count": "يجب إدخال عدد العبوات."})
        if not self.pack_unit_id and self.quantity is None:
            raise ValidationError({"quantity": "يجب إدخال الكمية، أو وحدة التعبئة وعددها."})

    def save(self, *args, **kwargs):
        if self.pack_unit_id and self.pack_count:
            self.quantity = self.pack_count * self.pack_unit.quantity
        super().save(*args, **kwargs)

    def __str__(self):
        return f"{self.item.name_ar} × {self.quantity}"
