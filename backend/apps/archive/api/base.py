from .errors import translate
from .pagination import ArchivePagination


class ArchiveAPIMixin:
    pagination_class = ArchivePagination

    def handle_exception(self, exc):
        return super().handle_exception(translate(exc))
