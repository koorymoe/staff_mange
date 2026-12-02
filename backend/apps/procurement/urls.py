from rest_framework.routers import DefaultRouter

from .api.views import PurchaseOrderViewSet, PurchaseReceiptViewSet, PurchaseRequestViewSet

router = DefaultRouter()
router.register("orders", PurchaseOrderViewSet, basename="procurement-order")
router.register("receipts", PurchaseReceiptViewSet, basename="procurement-receipt")
router.register("requests", PurchaseRequestViewSet, basename="procurement-request")

urlpatterns = router.urls
