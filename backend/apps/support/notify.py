"""إشعارات الدعم التقني (بعد نجاح المعاملة): بلاغ جديد → فريق الدعم. رد أو تغيير حالة → الطرف الآخر."""

from django.db import transaction

SOURCE = "support"


def _send(user_ids, *, title, body, key, sender, link):
    ids = sorted({pk for pk in user_ids if pk})
    if not ids or sender is None:
        return

    def deliver():
        from apps.notifications.services import notify_system

        notify_system(recipients=ids, title=title, body=body, event_key=key, sender=sender, source=SOURCE, link=link)

    transaction.on_commit(deliver)


def _team(ticket, exclude):
    from apps.authorization import engine
    from apps.leaves.reach import candidates

    from .codes import MANAGE_TICKET

    return [user.pk for user in candidates(MANAGE_TICKET)
            if user.pk != exclude and engine.authorize(user, MANAGE_TICKET, ticket).allowed]


def submitted(ticket, actor):
    _send(_team(ticket, actor.pk), key=f"support:{ticket.pk}:new", sender=actor, link=f"/support/{ticket.pk}",
          title=f"بلاغ دعم جديد: {ticket.title}",
          body=f"{ticket.requester.name} — {ticket.get_kind_display()} ({ticket.get_section_display()}، "
               f"{ticket.get_priority_display()}).")


def replied(ticket, reply, actor, *, from_owner):
    link = f"/support/{ticket.pk}"
    if from_owner:
        _send(_team(ticket, actor.pk), key=f"support-reply:{reply.pk}", sender=actor, link=link,
              title=f"رد جديد على البلاغ #{ticket.pk}", body=f"{ticket.requester.name}: {reply.body[:200]}")
        return
    state = f" الحالة الآن: {ticket.get_status_display()}." if reply.status_to else ""
    _send([ticket.requester.user_id], key=f"support-reply:{reply.pk}", sender=actor, link=link,
          title=f"رد الدعم التقني على بلاغك #{ticket.pk}", body=(reply.body[:200] + state).strip())
