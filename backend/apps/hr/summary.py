"""الملف الوظيفي الموحّد: ملخّص واحد يجمع ما يخص الموظف من كل التطبيقات (للعرض والتنقّل فقط؛ كل تطبيق يبقى صاحب بياناته).

يُقرأ بصلاحية من يرى الملف (صاحبه، أو من يصل إليه بصلاحية الموارد البشرية)، ولا يُرسل منه إلا الأعداد والعناوين."""

import datetime

from django.db.models import Q
from django.utils import timezone

from . import checklist, completeness


def _name(row):
    return (getattr(row, "name_ar", None) or getattr(row, "name_en", None) or getattr(row, "code", "")) if row else ""


def of(user, documents=True):
    """documents=False: لا عدّادات وثائق ولا بنود وثائق في النسبة (القسم مخفي عن صاحبه، أو الناظر لا يقرأ الوثائق)."""
    from apps.activities.models import ActivityParticipant
    from apps.commendations.models import Commendation, CommendationRecipient
    from apps.leaves.models import LeaveRequest
    from apps.organisation.models import PositionAssignment, UnitMembership

    today = timezone.localdate()
    current = Q(end_date__isnull=True) | Q(end_date__gte=today)
    positions = [{"position": _name(row.position), "unit": _name(row.organisation_unit), "type": row.assignment_type,
                  "since": row.start_date, "until": row.end_date}
                 for row in PositionAssignment.objects.filter(current, profile__user=user, is_active=True, start_date__lte=today)
                 .select_related("position", "organisation_unit")]
    memberships = [{"unit": _name(row.organisation_unit), "type": _name(row.membership_type),
                    "primary": row.membership_type.is_primary, "since": row.start_date}
                   for row in UnitMembership.objects.filter(current, profile__user=user, is_active=True, start_date__lte=today)
                   .select_related("organisation_unit", "membership_type")]
    year_start = datetime.date(today.year, 1, 1)
    leaves = LeaveRequest.objects.filter(requester__user=user)
    commendations = CommendationRecipient.objects.filter(user=user, commendation__state=Commendation.State.APPROVED)
    activities = ActivityParticipant.objects.filter(user=user)
    docs = checklist.of(user) if documents else None
    return {
        "completeness": completeness.of(user, documents=documents),
        "documents": {key: docs[key] for key in ("done", "total", "missing", "needs_update", "verified", "last_updated")} if docs else None,
        "positions": positions,
        "memberships": memberships,
        "leaves": {
            "approved_this_year": leaves.filter(status=LeaveRequest.Status.APPROVED, created_at__date__gte=year_start).count(),
            "pending": leaves.filter(status=LeaveRequest.Status.PENDING).count(),
            "on_leave_today": leaves.filter(status=LeaveRequest.Status.APPROVED, start_date__lte=today, end_date__gte=today).exists(),
        },
        "commendations": {"total": commendations.count(),
                          "latest": [{"title": row.commendation.title, "date": row.commendation.created_at}
                                     for row in commendations.select_related("commendation").order_by("-created_at")[:3]]},
        "activities": {"total": activities.count(),
                       "latest": [{"title": row.activity.title, "date": row.activity.start_date}
                                  for row in activities.select_related("activity").order_by("-activity__start_date")[:3]]},
    }
