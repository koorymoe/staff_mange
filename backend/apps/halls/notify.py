"""إشعارات حجز القاعات (إشعارات نظام بعد نجاح المعاملة، ولا تتكرر للحدث نفسه)، مصدرها halls ورابطها صفحة الحجز:
  استلام الطلب → الحاجز. القرار (موافقة / رفض مع السبب) → الحاجز. إلغاء حجز مؤكد → الحاجز.
  تذكير قبل الموعد → الحاجز (أمر hall_reminders). إغلاق قاعة فيها حجوزات → مديرو القاعة."""

from django.db import transaction
from django.utils import timezone

SOURCE = "halls"


def _link(booking):
    return f"/halls/bookings/{booking.pk}"


def _when(booking):
    return f"{booking.date} من {booking.start_time:%H:%M} إلى {booking.end_time:%H:%M}" + (" (أسبوعياً)" if booking.repeat_weekly else "")


def _send(user_ids, *, title, body, key, sender, link):
    ids = sorted({pk for pk in user_ids if pk})
    if not ids or sender is None:
        return

    def deliver():
        from apps.notifications.services import notify_system

        notify_system(recipients=ids, title=title, body=body, event_key=key, sender=sender, source=SOURCE, link=link)

    transaction.on_commit(deliver)


def received(booking, actor):
    _send([booking.requester.user_id], key=f"hall-booking:{booking.pk}:received", sender=actor, link=_link(booking),
          title="استُلم طلب حجز القاعة",
          body=f"استُلم طلب حجز «{booking.hall.name_ar}» يوم {_when(booking)}، وهو بانتظار الموافقة.")


def decided(booking, actor):
    if booking.status == booking.Status.APPROVED:
        _send([booking.requester.user_id], key=f"hall-booking:{booking.pk}:approved", sender=actor, link=_link(booking),
              title="تمت الموافقة على حجز القاعة", body=f"حجزك «{booking.hall.name_ar}» يوم {_when(booking)} مؤكد.")
    elif booking.status == booking.Status.REJECTED:
        from .services import decision_note

        reason = decision_note(booking)
        _send([booking.requester.user_id], key=f"hall-booking:{booking.pk}:rejected", sender=actor, link=_link(booking),
              title="رُفض طلب حجز القاعة",
              body=f"رُفض طلب حجز «{booking.hall.name_ar}» يوم {_when(booking)}." + (f" السبب: {reason}" if reason else ""))


def cancelled(booking, actor):
    _send([booking.requester.user_id], key=f"hall-booking:{booking.pk}:cancelled", sender=actor, link=_link(booking),
          title="أُلغي حجز القاعة", body=f"أُلغي حجز «{booking.hall.name_ar}» يوم {_when(booking)}، وتحرّر موعده.")


def reminder(slot, sender):
    start = timezone.localtime(slot.starts_at)
    _send([slot.booking.requester.user_id], key=f"hall-slot:{slot.pk}:reminder", sender=sender, link=_link(slot.booking),
          title="تذكير بموعد حجز القاعة",
          body=f"موعدك في «{slot.hall.name_ar}» يوم {start:%Y-%m-%d} الساعة {start:%H:%M}: {slot.booking.purpose}.")


def closure_alert(hall, bookings, actor):
    """القاعة أُغلقت وفيها حجوزات: لا تُلغى تلقائياً؛ يُنبَّه من يدير القاعة ليقرر."""
    from apps.authorization import engine
    from apps.leaves.reach import candidates

    from .codes import MANAGE_HALL

    managers = [user.pk for user in candidates(MANAGE_HALL) if engine.authorize(user, MANAGE_HALL, hall).allowed]
    lines = "\n".join(f"- {row.requester.name}: {_when(row)} — {row.purpose}" for row in bookings[:20])
    more = f"\nو{len(bookings) - 20} حجزاً آخر." if len(bookings) > 20 else ""
    _send(managers, key=f"hall:{hall.pk}:closed:{timezone.now():%Y%m%d%H%M%S}", sender=actor, link=f"/halls/{hall.pk}",
          title=f"حجوزات داخل فترة إغلاق «{hall.name_ar}»",
          body=f"أصبحت القاعة «{hall.get_status_display()}» ({hall.status_reason}). فيها {len(bookings)} حجزاً لم تُلغَ؛ "
               f"راجعها وقرّر بشأنها:\n{lines}{more}")
