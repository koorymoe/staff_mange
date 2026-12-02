import os

from django.conf import settings
from django.core.files.storage import FileSystemStorage

FOLDER = "archive-private"


class PrivateArchiveStorage(FileSystemStorage):

    def __init__(self):
        super().__init__(base_url=None, file_permissions_mode=0o640, directory_permissions_mode=0o750)

    @property
    def base_location(self):
        return os.path.join(settings.MEDIA_ROOT, FOLDER)

    @property
    def location(self):
        return os.path.abspath(self.base_location)

    def url(self, name):
        raise ValueError("ملفات الأرشيف لا تُفتح برابط؛ تُنزَّل عبر خدمة التنزيل بعد فحص الصلاحية.")


def private_storage():
    return PrivateArchiveStorage()
