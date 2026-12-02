from rest_framework.routers import DefaultRouter

from .api.views import (
    AttributeValueTypeViewSet, CategoryTypeViewSet, LocationTypeViewSet, UnitOfMeasureViewSet,
    BatchViewSet, CategoryViewSet, CategoryAttributeViewSet, CustodyViewSet, ItemAttributeValueViewSet, ItemViewSet, PackUnitViewSet, LocationViewSet, PersonViewSet, PeriodCloseViewSet, ReceiptMethodViewSet, SerialUnitViewSet, StockCountViewSet,
    StockDocumentViewSet, SupplierViewSet, WarehouseViewSet,
)

router = DefaultRouter()
router.register("units", UnitOfMeasureViewSet, basename="inventory-unit")
router.register("category-types", CategoryTypeViewSet, basename="inventory-category-type")
router.register("location-types", LocationTypeViewSet, basename="inventory-location-type")
router.register("attribute-types", AttributeValueTypeViewSet, basename="inventory-attribute-type")
router.register("categories", CategoryViewSet, basename="inventory-category")
router.register("pack-units", PackUnitViewSet, basename="inventory-pack-unit")
router.register("category-attributes", CategoryAttributeViewSet, basename="inventory-category-attribute")
router.register("item-attributes", ItemAttributeValueViewSet, basename="inventory-item-attribute")
router.register("items", ItemViewSet, basename="inventory-item")
router.register("warehouses", WarehouseViewSet, basename="inventory-warehouse")
router.register("locations", LocationViewSet, basename="inventory-location")
router.register("people", PersonViewSet, basename="inventory-person")
router.register("documents", StockDocumentViewSet, basename="inventory-document")
router.register("custody", CustodyViewSet, basename="inventory-custody")
router.register("counts", StockCountViewSet, basename="inventory-count")
router.register("receipt-methods", ReceiptMethodViewSet, basename="inventory-receipt-method")
router.register("suppliers", SupplierViewSet, basename="inventory-supplier")
router.register("batches", BatchViewSet, basename="inventory-batch")
router.register("serials", SerialUnitViewSet, basename="inventory-serial")
router.register("periods", PeriodCloseViewSet, basename="inventory-period")

urlpatterns = router.urls

