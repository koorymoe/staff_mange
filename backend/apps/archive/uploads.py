from django.core.files.uploadhandler import FileUploadHandler, StopUpload

from .services.settings import effective_attachment_policy


class ArchiveUploadLimit(FileUploadHandler):

    def __init__(self, max_bytes, request=None):
        super().__init__(request)
        self.max_bytes = max_bytes
        self.received = 0
        self.exceeded = False

    def new_file(self, *args, **kwargs):
        self.received = 0
        super().new_file(*args, **kwargs)

    def receive_data_chunk(self, raw_data, start):
        self.received += len(raw_data)
        if self.received > self.max_bytes:
            self.exceeded = True
            raise StopUpload(connection_reset=True)
        return raw_data

    def file_complete(self, file_size):
        return None


# --- الربط بالطلب ---

def limit_archive_uploads(request):
    policy = effective_attachment_policy()
    handler = ArchiveUploadLimit(policy.max_file_bytes, request)
    request.upload_handlers.insert(0, handler)
    return handler
