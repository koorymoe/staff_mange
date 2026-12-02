"""إشعار الموظف لما ينفتحله دور أو ينسحب منه: شنو الأقسام اللي تغيّرت، ووين يروح يشتغل بيها.

الدور يُترجم لأقسام النظام من بادئات رموز صلاحياته (مثل halls. ← حجز القاعات).
الإشعار يوصل لحظة إعطاء الدور أو سحبه، حتى لو فترته تبدأ بعدين.
"""

from django.db import transaction

# (بادئات الرموز، اسم القسم كما يراه الموظف، رابط الصفحة)
AREAS = [
    (("archive.", "correspondence.", "document."), "الأرشيف والصادرة والواردة", "/archive"),
    (("inventory.", "procurement."), "المخزن والمشتريات", "/inventory"),
    (("halls.",), "حجز القاعات", "/halls"),
    (("leaves.",), "الإجازات", "/leaves"),
    (("hr.", "commendations.", "activities."), "الموارد البشرية", "/administration"),
    (("organisation.", "institution."), "الهيكل التنظيمي", "/organisation"),
    (("accounts.",), "إدارة المستخدمين", "/users"),
    (("contact_types.",), "وسائل التواصل", "/contact-methods"),
    (("assignments.", "workflow.", "requests."), "المهام والطلبات", "/tasks"),
    (("support.",), "الدعم التقني", "/support"),
    (("system.",), "إدارة النظام", "/administration"),
]


def areas_for(codes):
    """أقسام النظام اللي تفتحها هذي الرموز: [(الاسم، الرابط)] بلا تكرار."""
    return [(label, href) for prefixes, label, href in AREAS if any(code.startswith(prefixes) for code in codes)]


def areas_of(role):
    codes = list(role.role_permissions.filter(is_active=True).values_list("permission__code", flat=True))
    return areas_for(codes) or [("صلاحيات أخرى في النظام", "/")]


def _deliver(user_id, *, title, body, key, actor, link):
    from django.contrib.auth import get_user_model

    if not isinstance(actor, get_user_model()):
        return  # منح من سكربت الإعداد (مو من شخص): ما نبلّغ

    def deliver():
        from apps.notifications.services import notify_system

        notify_system(recipients=[user_id], title=title, body=body, event_key=key, sender=actor, link=link)

    transaction.on_commit(deliver)


def _role_name(role):
    return role.name_ar or role.name_en or role.code


def _send(assignment, *, opened, actor):
    from .direct import PREFIX

    user_id = assignment.profile.user_id
    if assignment.role.code.startswith(PREFIX):
        return  # الصلاحيات المباشرة لها إشعارها الخاص (direct_changed)
    if not user_id or user_id == getattr(actor, "pk", None):
        return
    areas = areas_of(assignment.role)
    lines = "\n".join(f"• {label}" for label, _ in areas)
    if opened:
        title = "انفتحتلك صلاحيات جديدة"
        body = f"انمنحت دور «{_role_name(assignment.role)}». صرت تگدر تدخل على:\n{lines}\nتلگاها بالقائمة الجانبية."
    else:
        title = "انسحبت منك صلاحيات"
        body = f"انسحب منك دور «{_role_name(assignment.role)}». هذي الأقسام ما تظهرلك بعد إلا إذا عندك دور ثاني يفتحها:\n{lines}"
    _deliver(user_id, title=title, body=body, key=f"role-assignment:{assignment.pk}:{'opened' if opened else 'closed'}",
             actor=actor, link=areas[0][1] if opened else "")


def role_opened(assignment, actor):
    _send(assignment, opened=True, actor=actor)


def role_closed(assignment, actor):
    _send(assignment, opened=False, actor=actor)


def direct_changed(user, before, after, actor, stamp):
    """الصلاحيات المباشرة: نبلّغ بالأقسام اللي انفتحت أو انسحبت فعلاً (مقارنة قبل وبعد)."""
    if user.pk == getattr(actor, "pk", None):
        return
    old, new = areas_for(before), areas_for(after)
    opened = [row for row in new if row not in old]
    closed = [row for row in old if row not in new]
    if opened:
        lines = "\n".join(f"• {label}" for label, _ in opened)
        _deliver(user.pk, title="انفتحتلك صلاحيات جديدة", actor=actor, link=opened[0][1], key=f"direct:{user.pk}:{stamp}:opened",
                 body=f"صرت تگدر تدخل على:\n{lines}\nتلگاها بالقائمة الجانبية.")
    if closed:
        lines = "\n".join(f"• {label}" for label, _ in closed)
        _deliver(user.pk, title="انسحبت منك صلاحيات", actor=actor, link="", key=f"direct:{user.pk}:{stamp}:closed",
                 body=f"هذي الأقسام ما تظهرلك بعد إلا إذا عندك دور ثاني يفتحها:\n{lines}")
