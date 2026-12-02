from rest_framework.permissions import SAFE_METHODS, BasePermission

from apps.authorization import engine

from .. import codes


# Who works with stock or purchasing: they may see the staff list (to pick a receiver) and the suppliers.
STAFF_CODES = frozenset({codes.VIEW_STOCK, codes.CREATE_DOCUMENT, codes.APPROVE_DOCUMENT, codes.COUNT_STOCK,
                         codes.MANAGE_CATALOGUE})
SUPPLIER_CODES = STAFF_CODES | {"procurement.view_order", "procurement.review_request", "procurement.approve_order",
                                "procurement.receive_order"}


def holds_any(user, wanted):
    """True when the user holds at least one of these codes in some scope (a superuser holds them all)."""
    return bool(wanted & set(engine.held_codes(user)))


class HoldsStaffCode(BasePermission):
    """The staff list is for people who issue, count or approve stock, not for every employee."""

    message = "لا تملك صلاحية على المخزن."

    def has_permission(self, request, view):
        return bool(request.user and request.user.is_authenticated and holds_any(request.user, STAFF_CODES))


class SupplierAccess(BasePermission):
    """Suppliers are read by stock and purchasing staff only; changing them still needs inventory.manage_catalogue."""

    message = "لا تملك صلاحية على الموردين."

    def has_permission(self, request, view):
        if not (request.user and request.user.is_authenticated):
            return False
        if request.method in SAFE_METHODS:
            return holds_any(request.user, SUPPLIER_CODES)
        return engine.authorize(request.user, codes.MANAGE_CATALOGUE).allowed


class CatalogueEditOrReadOnly(BasePermission):
    """Anyone signed in reads the catalogue; adding or changing it needs inventory.manage_catalogue.
    The catalogue belongs to no warehouse, so the grant is checked without a resource (a global grant)."""

    message = "لا تملك صلاحية تعديل الكتالوج (inventory.manage_catalogue)."

    def has_permission(self, request, view):
        if not request.user or not request.user.is_authenticated:
            return False
        if request.method in SAFE_METHODS:
            return True
        return engine.authorize(request.user, codes.MANAGE_CATALOGUE).allowed
