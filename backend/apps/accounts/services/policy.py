from django.core.exceptions import ValidationError
from django.db import transaction
from django.db.models import OuterRef, Subquery
from django.utils import timezone

from ..models import Policy, PolicyAcceptance


def get_current_policies():
    published = Policy.objects.filter(is_active=True, published_at__lte=timezone.now())
    latest = published.filter(code=OuterRef("code")).order_by("-version").values("pk")[:1]
    return published.filter(pk=Subquery(latest))


def get_pending_policies(user):
    return get_current_policies().filter(is_required=True).exclude(acceptances__user=user)


def has_pending_policies(user):
    return get_pending_policies(user).exists()


def accept_policy(user, policy):
    if not get_current_policies().filter(pk=policy.pk).exists():
        raise ValidationError("هذه السياسة غير متاحة للموافقة.", code="policy_not_current")

    acceptance, _ = PolicyAcceptance.objects.get_or_create(
        user=user, policy=policy, defaults={"policy_version": policy.version}
    )
    return acceptance


def policy_gate_applies(user):
    return not user.is_superuser


@transaction.atomic
def accept_policies(user, policies):
    return [accept_policy(user, policy) for policy in policies]


def _latest_version(code):
    return Policy.objects.select_for_update().filter(code=code).order_by("-version").first()


@transaction.atomic
def publish_policy_version(*, code, title, content, is_required=True):
    latest = _latest_version(code)
    return Policy.objects.create(
        code=code,
        title=title,
        content=content,
        version=latest.version + 1 if latest else 1,
        is_required=is_required,
        published_at=timezone.now(),
    )


@transaction.atomic
def create_policy_draft(*, code, title, content, is_required=True):
    if _latest_version(code):
        raise ValidationError("توجد سياسة بهذا الرمز؛ استخدم «إنشاء نسخة جديدة».", code="policy_code_exists")
    return Policy.objects.create(code=code, title=title, content=content, version=1, is_required=is_required)


@transaction.atomic
def create_next_draft(code):
    latest = _latest_version(code)
    if latest is None:
        raise ValidationError("لا توجد سياسة بهذا الرمز.", code="policy_code_missing")
    if latest.published_at is None:
        raise ValidationError("توجد مسودة غير منشورة لهذه السياسة بالفعل.", code="policy_draft_exists")
    return Policy.objects.create(
        code=code,
        title=latest.title,
        content=latest.content,
        version=latest.version + 1,
        is_required=latest.is_required,
    )


@transaction.atomic
def publish_draft(policy):
    latest = _latest_version(policy.code)
    policy.refresh_from_db()
    if policy.published_at is not None:
        raise ValidationError("هذه النسخة منشورة بالفعل.", code="policy_already_published")
    if latest.pk != policy.pk:
        raise ValidationError("توجد نسخة أحدث من هذه السياسة.", code="policy_not_latest")
    if not policy.is_active:
        raise ValidationError("السياسة موقوفة؛ أعد تفعيلها قبل النشر.", code="policy_inactive")
    policy.published_at = timezone.now()
    policy.save(update_fields=["published_at", "updated_at"])
    return policy


@transaction.atomic
def set_policy_active(code, active):
    _latest_version(code)
    return Policy.objects.filter(code=code).update(is_active=active, updated_at=timezone.now())
