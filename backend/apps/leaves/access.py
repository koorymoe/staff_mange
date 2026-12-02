"""من يرى طلب الإجازة وتفاصيله ومن يدير ماذا (تُفرض في الخادم؛ إخفاء الواجهة ليس حماية).

- صاحب الطلب: طلبه كاملاً.
- الموافق: الطلبات التي في معاملات سير العمل التي يراها — بلا التفاصيل الحساسة لنوع حساس إلا بـ leaves.view_sensitive.
- الموارد البشرية: leaves.view_request على موظفي نطاقها، والتفاصيل الحساسة بـ leaves.view_sensitive.
- أسماء الأنواع الحساسة في الفهرس: لأصحاب صلاحيات القواعد (manage_rules / approve_rules) فقط، ولا تكشف بيانات موظف.

superuser موحَّد مع قاعدة المحرك: لا تجاوز برمز غير موجود أو غير فعّال في الفهرس (superuser_for). كل استدعاء
لـ hr_access.people_q / may برمز إجازات يمر من هنا، لأن hr_access يتجاوز للمدير دون فحص الفهرس.
"""

from django.contrib.auth import get_user_model
from django.core.exceptions import PermissionDenied
from django.db.models import Q

from apps.authorization import engine
from apps.authorization.models import Permission
from apps.hr import access as hr_access

from . import codes
from .models import LeaveRequest


def code_available(code):
    return Permission.objects.filter(code=code, is_active=True).exists()


def missing_codes():
    present = set(Permission.objects.filter(code__in=codes.LEAVE_CODES, is_active=True).values_list("code", flat=True))
    return [code for code in codes.LEAVE_CODES if code not in present]


def active_superuser(actor):
    return hr_access._active_superuser(actor)


def superuser_for(actor, code):
    """تجاوز superuser لرمز موجود وفعّال في الفهرس فقط (كما في engine._decide)."""
    return active_superuser(actor) and code_available(code)


def authenticated(actor):
    return actor is not None and getattr(actor, "is_authenticated", False)


def people_q(actor, code):
    if not authenticated(actor) or not code_available(code):
        return Q(pk__in=[])
    return hr_access.people_q(actor, code)


def may(actor, code, user):
    return authenticated(actor) and code_available(code) and hr_access.may(actor, code, user)


def _workflow_ids(actor):
    from apps.workflow.services.queries import visible_instances

    from .workflow_subject import LEAVE

    return visible_instances(actor).filter(subject_type=LEAVE.key).values("subject_id")


def visible(actor):
    rows = LeaveRequest.objects.all()
    if not authenticated(actor):
        return rows.none()
    if superuser_for(actor, codes.VIEW_REQUEST):
        return rows
    people = get_user_model().objects.filter(people_q(actor, codes.VIEW_REQUEST)).values("pk")
    return rows.filter(Q(requester__user=actor) | Q(requester__user__in=people) | Q(pk__in=_workflow_ids(actor))).distinct()


def get_visible(actor, pk):
    row = visible(actor).select_related("leave_type", "requester__user", "organisation_unit").filter(pk=pk).first()
    if row is None:
        raise LeaveRequest.DoesNotExist(pk)
    return row


def is_owner(actor, row):
    return row.requester.user_id == getattr(actor, "pk", None)


def can_see_sensitive(actor, user):
    """المرجع الوحيد: هل يرى actor التفاصيل الحساسة (الاسم، الرصيد، الحركات، السبب، المرفقات، التعليقات) لهذا الموظف؟"""
    if user is not None and getattr(actor, "pk", None) == user.pk:
        return True
    return superuser_for(actor, codes.VIEW_SENSITIVE) or may(actor, codes.VIEW_SENSITIVE, user)


def sees_sensitive(actor, row):
    return not row.leave_type.sensitive or can_see_sensitive(actor, row.requester.user)


def sensitive_people_q(actor):
    """شرط على المستخدمين الذين يرى actor تفاصيلهم الحساسة."""
    if superuser_for(actor, codes.VIEW_SENSITIVE):
        return Q()
    return people_q(actor, codes.VIEW_SENSITIVE) | Q(pk=getattr(actor, "pk", None))


def require_code(actor, code, request=None):
    """رمز بنطاق عام (إعدادات النظام): أنواع الإجازات، القواعد، التقويم. المحرك يرفض الرمز غير الموجود."""
    if superuser_for(actor, code):
        return
    if not authenticated(actor):
        raise PermissionDenied(engine.DENIED_MESSAGE)
    engine.require(actor, code, request=request)


def require_on_user(actor, code, user, request=None):
    """رمز على موظف بعينه بالنطاق (الأرصدة، الملف الوظيفي)."""
    if superuser_for(actor, code):
        return
    if not may(actor, code, user):
        engine.deny(actor, engine.Decision(False, code, "OUT_OF_SCOPE"), resource=None, request=request)


def holds(actor, code):
    """يملك الرمز بأي نطاق (لإظهار أقسام الواجهة؛ القرار الفعلي في كل خدمة)."""
    if not authenticated(actor) or not code_available(code):
        return False
    return superuser_for(actor, code) or engine.authorize(actor, code).allowed or hr_access._units(actor, code).exists()


def sees_type_catalog(actor):
    """أسماء الأنواع الحساسة في الفهرس والقواعد: لأصحاب صلاحيات القواعد فقط (لا مدير الأنواع وحده)."""
    return holds(actor, codes.MANAGE_RULES) or holds(actor, codes.APPROVE_RULES)
