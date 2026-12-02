from rest_framework.throttling import ScopedRateThrottle

from core.request_context import get_client_ip


class LoginRateThrottle(ScopedRateThrottle):
    scope = "login"

    def get_ident(self, request):
        return get_client_ip(request) or super().get_ident(request)
