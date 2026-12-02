from contextlib import contextmanager
from contextvars import ContextVar

from django.db import transaction

from apps.authorization import engine

_deciding = ContextVar("archive_deciding", default=False)


class Refusal(Exception):
    def __init__(self, decision, resource=None):
        super().__init__(decision.reason)
        self.decision = decision
        self.resource = resource


def require(actor, code, resource=None):
    decision = engine.authorize(actor, code, resource, lock=True)
    if not decision:
        raise Refusal(decision, resource)
    return decision


@contextmanager
def deciding_block(actor, request):
    if _deciding.get():
        with transaction.atomic():
            yield
        return
    token = _deciding.set(True)
    try:
        with transaction.atomic():
            yield
    except Refusal as refusal:
        resource = refusal.resource if getattr(refusal.resource, "pk", None) else None
        engine.deny(actor, refusal.decision, resource=resource, request=request)
    finally:
        _deciding.reset(token)
