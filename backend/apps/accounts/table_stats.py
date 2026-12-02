from datetime import timedelta

from django.db.models import Count, Max, Q
from django.utils import timezone
from rest_framework.pagination import PageNumberPagination
from rest_framework.response import Response
from rest_framework.views import APIView

from .lookup_views import _require_manager
from .models import (
    EmailLoginCode, Extension, PhoneCountry, PhoneLoginCode, PhoneNumber, PhoneOperator, PhonePrefix, Policy, PolicyAcceptance, User,
    UserType,
)

WINDOW_DAYS = 30


def _share(rows, label, value):
    return [{"label": row[label] or "—", "value": row[value]} for row in rows]


def _codes(model, since, now):
    rows = model.objects.filter(created_at__gte=since)
    return {
        "sent": rows.count(),
        "used": rows.filter(used_at__isnull=False).count(),
        "expired": rows.filter(used_at__isnull=True, expires_at__lt=now).count(),
        "with_wrong_attempts": rows.filter(attempts__gt=0).count(),
    }


# --- إحصائيات كل تبويب من إعدادات الحسابات؛ أعداد مجمّعة فقط ---

def table_statistics():
    now = timezone.now()
    since = now - timedelta(days=WINDOW_DAYS)
    active_phones = PhoneNumber.objects.filter(is_active=True)
    accounts = User.objects.filter(is_active=True)
    return {
        "user-types": {
            "cards": {"total": UserType.objects.count(), "active": UserType.objects.filter(is_active=True).count(),
                      "accounts_without_type": accounts.filter(user_type_assignments__isnull=True).count()},
            "chart": _share(UserType.objects.annotate(n=Count("assignments", filter=Q(assignments__user__is_active=True)))
                            .order_by("-n").values("name", "n"), "name", "n"),
        },
        "phone-countries": {
            "cards": {"total": PhoneCountry.objects.count(), "active": PhoneCountry.objects.filter(is_active=True).count(),
                      "default": PhoneCountry.objects.filter(is_default=True).values_list("name", flat=True).first() or "—"},
            "chart": _share(PhoneCountry.objects.annotate(n=Count("phone_numbers", filter=Q(phone_numbers__is_active=True)))
                            .order_by("-n").values("name", "n"), "name", "n"),
        },
        "phone-operators": {
            "cards": {"total": PhoneOperator.objects.count(), "active": PhoneOperator.objects.filter(is_active=True).count(),
                      "unknown_operator": active_phones.filter(operator__isnull=True).count()},
            "chart": _share(PhoneOperator.objects.annotate(n=Count("phone_numbers", filter=Q(phone_numbers__is_active=True)))
                            .order_by("-n").values("name", "n"), "name", "n"),
        },
        "phone-prefixes": {
            "cards": {"total": PhonePrefix.objects.count(), "active": PhonePrefix.objects.filter(is_active=True).count(),
                      "operators_without_prefix": PhoneOperator.objects.filter(is_active=True, prefixes__isnull=True).count()},
            "chart": _share(PhoneOperator.objects.annotate(n=Count("prefixes")).order_by("-n").values("name", "n"), "name", "n"),
        },
        "extensions": {
            "cards": {"total": Extension.objects.count(), "active": Extension.objects.filter(is_active=True).count(),
                      "inactive": Extension.objects.filter(is_active=False).count()},
            "chart": [],
        },
        "user-phones": {
            "cards": {"total": active_phones.count(), "verified": active_phones.filter(is_verified=True).count(),
                      "accounts_without_phone": accounts.exclude(phone_numbers__is_active=True).count(),
                      "inactive": PhoneNumber.objects.filter(is_active=False).count()},
            "chart": _share(active_phones.values("operator__name").annotate(n=Count("id")).order_by("-n"), "operator__name", "n"),
        },
        "login-codes": {
            "cards": {"window_days": WINDOW_DAYS},
            "email": _codes(EmailLoginCode, since, now),
            "phone": _codes(PhoneLoginCode, since, now),
            "chart": [],
        },
        "policy-acceptances": {
            "cards": {"total": PolicyAcceptance.objects.count(),
                      "last_30_days": PolicyAcceptance.objects.filter(accepted_at__gte=since).count(),
                      "accounts": PolicyAcceptance.objects.values("user").distinct().count()},
            "chart": _share(PolicyAcceptance.objects.values("policy__title", "policy_version")
                            .annotate(n=Count("id")).order_by("-n")
                            .values("policy__title", "n"), "policy__title", "n"),
        },
    }


class TableStatisticsView(APIView):
    def get(self, request):
        _require_manager(request.user)
        return Response(table_statistics())


# --- سجل الموافقات على السياسات مجمّعاً لكل حساب: قراءة فقط ---

class AcceptancePagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


class PolicyAcceptanceListView(APIView):
    def get(self, request):
        _require_manager(request.user)
        accounts = (User.objects.filter(policy_acceptances__isnull=False).select_related("profile")
                    .annotate(accepted=Count("policy_acceptances"), last=Max("policy_acceptances__accepted_at"))
                    .order_by("-last"))
        search = request.query_params.get("search", "").strip()
        if search:
            accounts = accounts.filter(Q(username__icontains=search) | Q(profile__display_name__icontains=search)
                                       | Q(policy_acceptances__policy__title__icontains=search)).distinct()
        paginator = AcceptancePagination()
        page = paginator.paginate_queryset(accounts, request, view=self)
        rows = {}
        for item in PolicyAcceptance.objects.filter(user__in=page).select_related("policy").order_by("-accepted_at"):
            rows.setdefault(item.user_id, []).append({"id": item.pk, "policy_title": item.policy.title,
                                                      "policy_version": item.policy_version, "accepted_at": item.accepted_at})
        required = Policy.objects.filter(is_active=True, is_required=True, published_at__isnull=False).values("code").distinct().count()
        return paginator.get_paginated_response([{
            "id": user.pk, "username": user.username,
            "display_name": user.profile.name if hasattr(user, "profile") else user.username,
            "accepted": user.accepted, "last_accepted_at": user.last, "required": required,
            "policies": rows.get(user.pk, []),
        } for user in page])
