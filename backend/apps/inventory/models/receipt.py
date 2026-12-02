from django.db import models

from core.models import TimeStampedModel


class ReceiptMethod(TimeStampedModel):
    """How stock comes in: purchase, donation, transfer from a ministry... Kept as data so the
    university adds or retires a method from the admin, and the code never names one."""

    code = models.CharField("الرمز", max_length=20, unique=True)
    name_ar = models.CharField("الاسم", max_length=100, unique=True)
    requires_supplier = models.BooleanField("تحتاج جهة مورِّدة", default=False)
    requires_reference = models.BooleanField("تحتاج رقم فاتورة أو كتاب", default=False)
    description = models.TextField("الوصف", blank=True)
    is_active = models.BooleanField("فعالة", default=True)
    is_approved = models.BooleanField("معتمدة", default=False)
    class Meta:
        verbose_name = "طريقة إدخال"
        verbose_name_plural = "طرق الإدخال"
        ordering = ["code"]

    def __str__(self):
        return self.name_ar


class Supplier(TimeStampedModel):
    """Whoever the stock comes from: a company we buy from, a donor, another government body."""

    code = models.CharField("الرمز", max_length=20, unique=True)
    name_ar = models.CharField("الاسم", max_length=200)
    phone = models.CharField("الهاتف", max_length=30, blank=True)
    email = models.EmailField("البريد", blank=True)
    address = models.CharField("العنوان", max_length=255, blank=True)
    tax_number = models.CharField("الرقم الضريبي", max_length=50, blank=True)
    commercial_register = models.CharField("رقم السجل التجاري", max_length=50, blank=True)
    contact_person = models.CharField("الشخص المسؤول", max_length=150, blank=True)
    notes = models.TextField("ملاحظات", blank=True)
    is_active = models.BooleanField("فعال", default=True)
    is_approved = models.BooleanField("معتمدة", default=False)

    class Meta:
        verbose_name = "جهة مورِّدة"
        verbose_name_plural = "الجهات المورِّدة"
        ordering = ["name_ar"]

    def __str__(self):
        return self.name_ar
