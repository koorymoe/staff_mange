from django.db import models


class TrackingMode(models.TextChoices):
    NONE = "NONE", "بالعدد"
    BATCH = "BATCH", "بالدفعة"
    SERIAL = "SERIAL", "برقم تسلسلي"


class DocumentType(models.TextChoices):
    OPENING = "OPENING", "رصيد افتتاحي"
    RECEIPT = "RECEIPT", "إدخال"
    ISSUE = "ISSUE", "صرف لموظف"
    CONSUME = "CONSUME", "صرف لقسم"
    CUSTODY_TRANSFER = "CUSTODY_TRANSFER", "تحويل بين موظفين"
    STOCK_TRANSFER = "STOCK_TRANSFER", "تحويل بين مخازن"
    RETURN = "RETURN", "إعادة"
    LOAN = "LOAN", "إعارة"
    ADJUSTMENT = "ADJUSTMENT", "تسوية جرد"
    WRITE_OFF = "WRITE_OFF", "شطب"


class DocumentState(models.TextChoices):
    DRAFT = "DRAFT", "مسودة"
    SUBMITTED = "SUBMITTED", "بانتظار الموافقة"
    APPROVED = "APPROVED", "معتمد"
    CANCELLED = "CANCELLED", "ملغى"


class ItemCondition(models.TextChoices):
    INTACT = "INTACT", "سليمة"
    DAMAGED = "DAMAGED", "تالفة"


class CountState(models.TextChoices):
    DRAFT = "DRAFT", "قيد الجرد"
    POSTED = "POSTED", "مرحّل"


class CountScope(models.TextChoices):
    """Which materials a count covers, by the category type (the CategoryType codes CONSUMABLE and FIXED)."""

    ALL = "ALL", "شامل (كل المواد)"
    CONSUMABLE = "CONSUMABLE", "المواد الاستهلاكية"
    FIXED = "FIXED", "المواد غير الاستهلاكية (الثابتة)"


class SerialStatus(models.TextChoices):
    IN_STOCK = "IN_STOCK", "بالمخزن"
    WITH_HOLDER = "WITH_HOLDER", "بذمة موظف"
    CONSUMED = "CONSUMED", "مستهلكة"
    MISSING = "MISSING", "مفقودة (جرد)"
    WRITTEN_OFF = "WRITTEN_OFF", "مشطوبة"
    VOID = "VOID", "ملغاة (إدخال ملغى)"
