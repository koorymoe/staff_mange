"""إشعارات النشاطات (إشعارات نظام بعد نجاح المعاملة، ولا تتكرر للحدث نفسه):
  إضافة مشارك → المشارك نفسه. إلغاء النشاط → كل المشاركين."""

from django.db import transaction


def _send(user_ids, *, title, body, key, sender):
    ids = sorted({pk for pk in user_ids if pk and pk != getattr(sender, "pk", None)})
    if not ids or sender is None:
        return

    def deliver():
        from apps.notifications.services import notify_system

        for pk in ids:  # مفتاح لكل مشارك: من يُضاف لاحقاً يصله إشعاره هو
            notify_system(recipients=[pk], title=title, body=body, event_key=f"{key}:{pk}", sender=sender)

    transaction.on_commit(deliver)


def added(item, user_ids, actor):
    _send(user_ids, key=f"activity:{item.pk}:added", sender=actor, title="سُجّلت مشاركتك في نشاط",
          body=f"سُجّلت مشاركتك في «{item.title}» بتاريخ {item.start_date:%Y-%m-%d}. تجده في صفحة «إنجازاتي» وفي ملفك الشخصي.")


def cancelled(item, actor):
    _send(item.participants.values_list("user_id", flat=True), key=f"activity:{item.pk}:cancelled", sender=actor,
          title="أُلغي نشاط", body=f"أُلغي النشاط «{item.title}». السبب: {item.cancel_reason or '—'}")
