import os

from django.conf import settings
from django.core.files.storage import FileSystemStorage

FOLDER = "halls-private"


class PrivateHallStorage(FileSystemStorage):
    """صور القاعات خارج أي رابط عام: تُعرض عبر خدمة تفحص الصلاحية."""

    def __init__(self):
        super().__init__(base_url=None, file_permissions_mode=0o640, directory_permissions_mode=0o750)

    @property
    def base_location(self):
        return os.path.join(settings.MEDIA_ROOT, FOLDER)

    @property
    def location(self):
        return os.path.abspath(self.base_location)

    def url(self, name):
        raise ValueError("صور القاعات لا تُفتح برابط مباشر.")


def private_storage():
    return PrivateHallStorage()
