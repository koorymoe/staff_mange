"""ما يراه كل حساب من بيانات الأشخاص في الهيكل: التكليفات والانتماءات وشاغلو المناصب.

شجرة الوحدات والمناصب نفسها للقراءة لكل مستخدم مسجَّل دخوله. أما من يشغل المنصب ومن ينتمي إلى الوحدة فبنطاق
الصلاحية: المدير العام النشط يرى الكل، والشخص يرى ما يخصه، وغيرهما يرى ما يصل إليه نطاق إحدى الرموز أدناه.
"""

from django.contrib.auth import get_user_model
from django.db.models import Q

from apps.authorization import engine
from apps.authorization.codes import crud_code

from .models import PositionAssignment, UnitMembership

# من يملك أن يسند أو يعدّل أو ينهي أو يلغي تكليفاً في نطاق، يرى تكليفات ذلك النطاق.
ASSIGNMENT_CODES = (
    crud_code(PositionAssignment, "view"),
    "organisation.assign_position",
    "organisation.change_positionassignment",
    "organisation.end_positionassignment",
    "organisation.cancel_positionassignment",
)
# ومن يملك إدارة الانتماءات في نطاق يرى انتماءات ذلك النطاق.
MEMBERSHIP_CODES = (crud_code(UnitMembership, "view"), "organisation.manage_unitmembership")


def _active_superuser(actor):
    return bool(actor and actor.is_authenticated
                and get_user_model().objects.filter(pk=actor.pk, is_active=True, is_superuser=True).exists())


def visible_q(actor, model, codes):
    """شرط على صفوف model يحصرها فيما يحق للحساب رؤيته. Q() للمدير العام."""
    if _active_superuser(actor):
        return Q()
    allowed = Q(profile__user_id=getattr(actor, "pk", None))
    for code in codes:
        allowed |= Q(pk__in=engine.scope_queryset(actor, code, model.objects.all()).values("pk"))
    return allowed


def assignments_q(actor):
    return visible_q(actor, PositionAssignment, ASSIGNMENT_CODES)


def memberships_q(actor):
    return visible_q(actor, UnitMembership, MEMBERSHIP_CODES)
