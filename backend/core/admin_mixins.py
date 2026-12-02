from django.contrib import messages
from django.core.exceptions import ValidationError
from django.http import HttpResponseRedirect


class ServiceRefusal(Exception):
    def __init__(self, error):
        super().__init__(error)
        self.error = error


class ServiceErrorsAdminMixin:
    def call_service(self, service, **kwargs):
        try:
            return service(**kwargs)
        except ValidationError as error:
            raise ServiceRefusal(error) from error

    def changeform_view(self, request, object_id=None, form_url="", extra_context=None):
        try:
            return super().changeform_view(request, object_id, form_url, extra_context)
        except ServiceRefusal as refusal:
            for message in refusal.error.messages:
                self.message_user(request, message, messages.ERROR)
            return HttpResponseRedirect(request.get_full_path())
