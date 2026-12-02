"""تنبيهات التكليفات عبر إشعارات النظام (notifications.notify_system).

- كل تنبيه بعد نجاح معاملة الحدث (on_commit)، ولا يُرسل لصاحب الإجراء نفسه.
- مفتاح لكل حدث يمنع التكرار عند إعادة المحاولة أو تشغيل التذكير اليومي مرتين.
- التذكير اليومي (remind): قبل الموعد بيوم، ويوم التأخر الأول، ثم التصعيد إلى رئيس الوحدة بعد ESCALATE_AFTER أيام.
"""

import datetime

from django.db import transaction
from django.utils import timezone

from apps.notifications.models import Notification
from apps.notifications.services import notify_system

from .models import Assignment, AssignmentEvent, AssignmentMember

K = AssignmentEvent.Kind
P = Notification.Priority


def _people(item, *roles):
    return set(item.members.filter(role__in=roles).values_list("user_id", flat=True))


def _creator(item):
    return item.created_by.user_id


def _reviewer(item):
    """من ينتظر قراره: صاحب المستوى المنتظر في سلسلة الاعتماد، وإلا المراجع، وإلا المكلِّف."""
    step = item.approvals.filter(status="PENDING").order_by("-round", "level").first() if item.pk else None
    if step is not None:
        return step.user_id
    return item.reviewer_id or _creator(item)


def _send(item, recipients, key, title, body, sender, priority=P.NORMAL, scheduled=False):
    """يعيد 1 إن أُرسل إشعار، و0 إن لم يبقَ مستلم أو سبق الإرسال بالمفتاح نفسه.

    صاحب الإجراء لا يُبلَّغ عن إجرائه؛ أما التذكير المجدول (scheduled) فليس إجراءَ أحد، فيصل للمكلِّف أيضاً."""
    recipients = {pk for pk in recipients if pk and (scheduled or pk != getattr(sender, "pk", None))}
    if not recipients:
        return 0
    return int(notify_system(recipients=recipients, title=title, body=body, event_key=f"assignment:{item.pk}:{key}",
                             sender=sender, priority=priority) is not None)


def _link(item):
    return f"/assignments/{item.pk}"


# العنوان والمستلمون لكل حدث. الأحداث التي لا تُبلَّغ (تعليق، مرفق، تحديث إنجاز، تعديل) ليست هنا.
def _plan(item, kind, note):
    title = item.title
    assignees, watchers = _people(item, AssignmentMember.Role.ASSIGNEE), _people(item, AssignmentMember.Role.WATCHER)
    urgent = P.IMPORTANT if item.priority in ("HIGH", "URGENT") else P.NORMAL
    due = f" — الموعد {item.due_date:%Y-%m-%d}" if item.due_date else ""
    plans = {
        K.CREATED: (assignees, f"كُلّفت بمهمة: {title}", f"{item.description[:300]}{due}\n{_link(item)}", urgent),
        K.SUBMITTED: ({_reviewer(item)}, f"مهمة بانتظار مراجعتك: {title}", f"{note}\n{_link(item)}".strip(), P.NORMAL),
        K.RETURNED: (assignees, f"أُرجعت المهمة للتعديل: {title}", f"{note}\n{_link(item)}", P.IMPORTANT),
        K.APPROVED: (assignees | {_creator(item)} | watchers, f"اعتُمدت المهمة منجزة: {title}", _link(item), P.NORMAL),
        K.COMPLETED: ({_creator(item)} | watchers, f"أُنجزت المهمة: {title}", _link(item), P.NORMAL),
        K.CANCELLED: (assignees | watchers, f"أُلغيت المهمة: {title}", f"{note}\n{_link(item)}", P.NORMAL),
    }
    return plans.get(kind)


def event(item, kind, actor, note="", key=None):
    """يُستدعى داخل معاملة الحدث؛ الإرسال بعد نجاحها فقط."""
    plan = _plan(item, kind, note)
    if plan is None:
        return
    recipients, title, body, priority = plan
    stamp = key or f"{kind.lower()}:{timezone.now():%Y%m%d%H%M%S%f}"
    transaction.on_commit(lambda: _send(item, recipients, stamp, title, body, actor, priority))


# --- التذكير والتصعيد اليومي ---

def _head_users(unit, skip):
    """شاغلو منصب رئاسة الوحدة الآن؛ وإن كان الرئيس هو المعنيّ نفسه أو لا رئيس، فرئيس الوحدة الأعلى."""
    from apps.organisation.services import seat_holders
    from apps.workflow.seats import head_seat

    current = unit
    while current is not None:
        seat = head_seat(current)
        if seat.position is not None:
            users = {holder.profile.user_id for holder in seat_holders(seat.position, current)} - skip
            if users:
                return users
        current = current.parent
    return set()


PRIORITY_RANK = {"LOW": 0, "NORMAL": 1, "HIGH": 2, "URGENT": 3}


def remind(today=None, settings=None):
    """يرسل ما يستحق اليوم حسب الإعدادات. آمن للتكرار: المفاتيح تمنع الإرسال مرتين. يعيد عدد الإشعارات المرسلة.

    1) تذكير قبل الموعد بـ reminder_days_before. 2) يوم الموعد دون تسليم. 3) متأخرة: المسؤول، والمكلِّف إن فُعّل.
    4) تصعيد إلى رئيس الوحدة فقط إن فُعّل، وبلغ التأخر escalate_after_days، وكانت الأولوية ≥ الحد، وكان التكليف إدارياً.
    المهام «بانتظار المراجعة» لا تُذكَّر ولا تُصعَّد: التسليم تمّ والقرار عند المراجع. الموعد المحتسب يراعي سياسة التوقف."""
    from .models import AssignmentSettings

    settings = settings or AssignmentSettings.current()
    today = today or timezone.localdate()
    horizon = today + datetime.timedelta(days=max(settings.reminder_days_before, 0))
    sent = 0
    rows = (Assignment.objects.filter(status__in=Assignment.OPEN, effective_due__isnull=False, effective_due__lte=horizon)
            .exclude(status=Assignment.Status.IN_REVIEW).select_related("created_by", "unit", "unit__parent"))
    for item in rows.iterator(chunk_size=200):
        assignees = _people(item, AssignmentMember.Role.ASSIGNEE)
        sender = item.created_by.user
        due_date = item.effective_due
        late = (today - due_date).days
        due = f"{due_date:%Y-%m-%d}"
        personal = item.kind == Assignment.Kind.PERSONAL
        if late < 0 and settings.reminder_days_before and -late <= settings.reminder_days_before:
            sent += _send(item, assignees, f"due-soon:{due}", f"تذكير: موعد المهمة بعد {-late} يوم: {item.title}", _link(item), sender,
                          P.IMPORTANT, scheduled=True)
        elif late == 0 and settings.notify_on_due_day:
            sent += _send(item, assignees, f"due-today:{due}", f"اليوم موعد تسليم المهمة: {item.title}",
                          f"لم تُسلَّم بعد.\n{_link(item)}", sender, P.URGENT, scheduled=True)
        elif late >= 1:
            notify_creator = settings.notify_creator_when_late and not personal
            sent += _send(item, assignees | ({_creator(item)} if notify_creator else set()), f"overdue:{due}",
                          f"مهمة متأخرة: {item.title}", f"تجاوزت موعدها ({due}).\n{_link(item)}", sender, P.URGENT, scheduled=True)
            escalate = (settings.escalation_enabled and not personal and late >= settings.escalate_after_days
                        and PRIORITY_RANK.get(item.priority, 1) >= PRIORITY_RANK.get(settings.escalation_min_priority, 1))
            if escalate:
                # التصعيد لمن لم يصله تنبيه التأخر: رئيس الوحدة إن لم يكن المسؤول أو المكلِّف، وإلا الأعلى.
                heads = _head_users(item.unit, assignees | {_creator(item)})
                sent += _send(item, heads, f"escalated:{due}", f"تصعيد: مهمة متأخرة {late} أيام في وحدتك",
                              f"{item.title}\nالموعد {due}.\n{_link(item)}", sender, P.URGENT, scheduled=True)
    return sent


def reassigned(item, user_ids, actor, key):
    due = f" — الموعد {item.due_date:%Y-%m-%d}" if item.due_date else ""
    transaction.on_commit(lambda: _send(item, set(user_ids), key, f"أُسندت إليك مهمة: {item.title}",
                                        f"{item.description[:300]}{due}\n{_link(item)}", actor, P.IMPORTANT))


def extension(item, kind, actor, note, key):
    """طلب التمديد للمكلِّف (من يقرّر)؛ والقرار للمسؤولين عن التنفيذ."""
    if kind == K.EXT_REQUEST:
        recipients, title = {_creator(item)}, f"طلب تمديد لمهمة: {item.title}"
    else:
        recipients = _people(item, AssignmentMember.Role.ASSIGNEE)
        title = (f"قُبل تمديد المهمة حتى {item.due_date:%Y-%m-%d}: {item.title}" if kind == K.EXT_APPROVED
                 else f"رُفض طلب تمديد المهمة: {item.title}")
    transaction.on_commit(lambda: _send(item, recipients, key, title, f"{note}\n{_link(item)}".strip(), actor, P.IMPORTANT))


def clarification(item, kind, actor, text, key):
    """طلب التوضيح للمسؤولين؛ والجواب للمراجع."""
    if kind == K.CLARIFY_ASK:
        recipients, title = _people(item, AssignmentMember.Role.ASSIGNEE), f"مطلوب توضيح بشأن مهمتك: {item.title}"
    else:
        recipients, title = {_reviewer(item)}, f"وصل التوضيح المطلوب: {item.title}"
    transaction.on_commit(lambda: _send(item, recipients, key, title, f"{text}\n{_link(item)}", actor, P.IMPORTANT))


def next_approver(item, user_id, actor, key):
    transaction.on_commit(lambda: _send(item, {user_id}, key, f"مهمة بانتظار اعتمادك (المستوى التالي): {item.title}",
                                        _link(item), actor, P.IMPORTANT))


def edited(item, user_ids, actor, fields, key):
    """تعديل موعد المهمة أو مضمونها: المسؤولون يعرفون بالتغيير."""
    due = f"الموعد الجديد {item.due_date:%Y-%m-%d}. " if "due_date" in fields and item.due_date else ""
    title, body = f"عُدّلت المهمة: {item.title}", f"{due}{_link(item)}"
    transaction.on_commit(lambda: _send(item, set(user_ids), key, title, body, actor))
