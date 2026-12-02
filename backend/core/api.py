"""أدوات مشتركة لواجهات الـ API بكل التطبيقات: رسائل DRF بالعربي، وتحويل أخطاء الخدمات، والتقسيم لصفحات."""

from django.utils import translation
from rest_framework.exceptions import ValidationError as DRFValidationError
from rest_framework.pagination import PageNumberPagination


class ArabicMessages:
    """DRF's own messages ("This field is required.") in Arabic, for the views that use it only: the project
    language stays as it is for everyone else's apps."""

    def dispatch(self, request, *args, **kwargs):
        with translation.override("ar"):
            return super().dispatch(request, *args, **kwargs)


class StandardPagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


def as_api_error(error):
    """Turn a Django ValidationError from a service into the 400 response DRF sends."""
    if hasattr(error, "message_dict"):
        return DRFValidationError(error.message_dict)
    return DRFValidationError({"detail": error.messages})
