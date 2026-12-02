from contextlib import contextmanager

from django.db import transaction

from apps.authorization import engine


class Refusal(Exception):
    def __init__(self, decision, resource):
        super().__init__(decision.reason)
        self.decision, self.resource = decision, resource


def require(actor, code, resource):
    decision = engine.authorize(actor, code, resource, lock=True)
    if not decision:
        raise Refusal(decision, resource)
    return decision


def refuse(code, reason, resource):
    raise Refusal(engine.Decision(False, code, reason), resource)


@contextmanager
def atomic_deciding(actor, request):
    try:
        with transaction.atomic():
            yield
    except Refusal as refusal:
        engine.deny(actor, refusal.decision, resource=refusal.resource if getattr(refusal.resource, "pk", None) else None,
                    request=request)
