"""إشعارات كتب الشكر والتقدير (إشعارات نظام بعد نجاح المعاملة، ولا تتكرر للحدث نفسه):
  الاعتماد → المكرَّمون. الرفض → المسجِّل. إلغاء كتاب معتمد → المكرَّمون."""

from django.contrib.auth import get_user_model
from django.db import transaction


def _sender(actor, item):
    User = get_user_model()
    if isinstance(actor, User):
        return actor
    return getattr(item.registrar, "user", None)


def _send(user_ids, *, title, body, key, sender):
    ids = sorted({pk for pk in user_ids if pk and pk != getattr(sender, "pk", None)})
    if not ids or sender is None:
        return

    def deliver():
        from apps.notifications.services import notify_system

        notify_system(recipients=ids, title=title, body=body, event_key=key, sender=sender)

    transaction.on_commit(deliver)


def outcome(item, actor):
    sender = _sender(actor, item)
    if item.state == item.State.APPROVED:
        _send(item.recipients.values_list("user_id", flat=True), key=f"commendation:{item.pk}:approved", sender=sender,
              title="صدر لك كتاب شكر وتقدير", body=f"صدر لك «{item.title}». تجده في صفحة «إنجازاتي» وفي ملفك الشخصي.")
    elif item.state == item.State.REJECTED:
        _send([getattr(item.registrar, "user_id", None)], key=f"commendation:{item.pk}:rejected", sender=sender,
              title="رُفض كتاب شكر وتقدير", body=f"رُفض الكتاب «{item.title}» في مسار التدقيق. راجعه وصحّحه أو ألغه.")


def cancelled(item, actor, was_approved):
    if not was_approved:
        return
    _send(item.recipients.values_list("user_id", flat=True), key=f"commendation:{item.pk}:cancelled", sender=_sender(actor, item),
          title="أُلغي كتاب شكر وتقدير", body=f"أُلغي الكتاب «{item.title}». السبب: {item.cancel_reason or '—'}")
