from collections import namedtuple

Code = namedtuple("Code", "code name_en name_ar")

VIEW_STOCK = "inventory.view_stock"
CREATE_DOCUMENT = "inventory.create_document"
MANAGE_CATALOGUE = "inventory.manage_catalogue"
APPROVE_DOCUMENT = "inventory.approve_document"
CANCEL_DOCUMENT = "inventory.cancel_document"
COUNT_STOCK = "inventory.count_stock"
CLOSE_PERIOD = "inventory.close_period"
REOPEN_PERIOD = "inventory.reopen_period"

INVENTORY_CODES = (
    Code(VIEW_STOCK, "View stock", "عرض الأرصدة والمستندات"),
    Code(CREATE_DOCUMENT, "Create a stock document draft", "إنشاء مسودة مستند مخزني"),
    Code(MANAGE_CATALOGUE, "Manage catalogue", "إدارة الفئات والمواد"),
    Code(APPROVE_DOCUMENT, "Approve a stock document", "اعتماد مستند مخزني"),
    Code(CANCEL_DOCUMENT, "Cancel a stock document", "إلغاء مستند مخزني بمستند عكسي"),
    Code(COUNT_STOCK, "Count stock", "إجراء الجرد وترحيله"),
    Code(CLOSE_PERIOD, "Close a period", "إغلاق فترة مخزنية"),
    Code(REOPEN_PERIOD, "Reopen a closed period", "فتح فترة مغلقة"),
)
