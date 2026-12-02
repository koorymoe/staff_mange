from django.core.exceptions import ObjectDoesNotExist
from django.core.exceptions import ValidationError as DjangoValidationError
from rest_framework import status
from rest_framework.exceptions import APIException, NotFound, ValidationError

from ..services.files import StoredFileMissing
from ..services.letters import DuplicateRegistryNumber
from ..services.numbering import NoPolicy
from ..services.settings import PolicyNotConfigured

NOT_FOUND = "غير موجود."


class PolicyMissing(APIException):
    status_code = status.HTTP_409_CONFLICT
    default_detail = "الإعداد المطلوب غير مضبوط بعد."
    default_code = "not_configured"


class RegistryNumberTaken(APIException):
    status_code = status.HTTP_409_CONFLICT
    default_code = "duplicate_registry_number"


class FileGone(APIException):
    status_code = status.HTTP_410_GONE
    default_detail = "ملف المرفق غير متاح حالياً."
    default_code = "file_missing"


class UploadTooLarge(APIException):
    status_code = status.HTTP_413_REQUEST_ENTITY_TOO_LARGE
    default_detail = "حجم الملف يتجاوز الحد المعتمد."
    default_code = "too_large"


def _messages(error):
    if hasattr(error, "error_dict"):
        return error.message_dict
    return {"detail": error.messages}


# --- ترجمة استثناءات الخدمات ---

class DuplicateConflict(APIException):
    status_code = status.HTTP_409_CONFLICT
    default_code = "duplicate_letter"


def translate(error):
    from ..services.chain import DuplicateLetter

    if isinstance(error, DuplicateLetter):
        return DuplicateConflict({**_messages(error), "code": "duplicate_letter", "matches": error.matches})
    if isinstance(error, DuplicateRegistryNumber):
        return RegistryNumberTaken({**_messages(error), "code": RegistryNumberTaken.default_code})
    if isinstance(error, PolicyNotConfigured):
        return PolicyMissing(_messages(error))
    if isinstance(error, NoPolicy):
        return PolicyMissing({"detail": "لا توجد سياسة ترقيم حالية لهذا الاتجاه."})
    if isinstance(error, DjangoValidationError):
        return ValidationError(_messages(error))
    if isinstance(error, ObjectDoesNotExist):
        return NotFound(NOT_FOUND)
    if isinstance(error, StoredFileMissing):
        return FileGone()
    return error
