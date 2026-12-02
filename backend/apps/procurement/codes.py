from collections import namedtuple

Code = namedtuple("Code", "code name_en name_ar")

# Every check runs against the order's warehouse, so a grant on a college covers the orders of its stores.
VIEW_ORDER = "procurement.view_order"
APPROVE_ORDER = "procurement.approve_order"
RECEIVE_ORDER = "procurement.receive_order"
CANCEL_ORDER = "procurement.cancel_order"
REQUEST_PURCHASE = "procurement.request_purchase"
REVIEW_REQUEST = "procurement.review_request"

PROCUREMENT_CODES = (
    Code(VIEW_ORDER, "View purchase orders", "عرض أوامر الشراء"),
    Code(APPROVE_ORDER, "Approve a purchase order", "اعتماد أمر شراء"),
    Code(RECEIVE_ORDER, "Receive a purchase order", "استلام مواد أمر شراء"),
    Code(CANCEL_ORDER, "Cancel or close a purchase order", "إلغاء أو غلق أمر شراء"),
    Code(REQUEST_PURCHASE, "Submit a purchase request", "تقديم طلب شراء"),
    Code(REVIEW_REQUEST, "Review a purchase request", "مراجعة طلب شراء وتحويله إلى أمر شراء"),
)
