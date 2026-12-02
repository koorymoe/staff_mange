"""مؤشرات الأرشيف للعميد والإدارة: محسوبة من الكتب التي يراها صاحب الطلب فقط، وتحتاج archive.view_reports.

لا أسماء موظفين ولا ترتيب أشخاص: التجميع على الجهات الخارجية والوحدات.
"""

import datetime

from django.db.models import Count, Q
from django.utils import timezone

from .. import codes
from ..models import ArchiveLetter, ArchiveReferral
from ._refusal import deciding_block, require

OPEN = ["NEW", "REFERRED", "IN_PROGRESS", "ANSWERED"]


def _month_starts(today, months):
    first = today.replace(day=1)
    result = []
    for _ in range(months):
        result.append(first)
        first = (first - datetime.timedelta(days=1)).replace(day=1)
    return list(reversed(result))


def report(actor, *, date_from=None, date_to=None, request=None):
    with deciding_block(actor, request):
        require(actor, codes.VIEW_REPORTS)
    from . import letters

    today = timezone.localdate()
    date_to = date_to or today
    date_from = date_from or (date_to - datetime.timedelta(days=365))
    visible = letters.visible_letters(actor).exclude(state=ArchiveLetter.State.DRAFT)
    period = visible.filter(registered_at__date__gte=date_from, registered_at__date__lte=date_to)
    incoming = visible.filter(direction="IN")
    open_cases = incoming.filter(tracking__in=OPEN)
    overdue = open_cases.filter(due_date__lt=today)

    closed = list(period.filter(direction="IN", tracking="CLOSED", tracking_closed_at__isnull=False)
                  .values_list("registered_at", "tracking_closed_at"))
    durations = [max(0, (done - start).total_seconds() / 86400) for start, done in closed if start and done]
    on_time = period.filter(direction="IN", tracking="CLOSED", due_date__isnull=False)
    on_time_count = sum(1 for start, done, due in on_time.values_list("registered_at", "tracking_closed_at", "due_date")
                        if done and timezone.localtime(done).date() <= due)

    by_party = (open_cases.exclude(party__isnull=True).values("party_id", "party__name_ar")
                .annotate(open=Count("pk"), late=Count("pk", filter=Q(due_date__lt=today))).order_by("-open", "-late")[:8])
    referrals = ArchiveReferral.objects.filter(letter__in=open_cases, status__in=ArchiveReferral.OPEN)
    by_unit = (referrals.exclude(to_unit__isnull=True).values("to_unit_id", "to_unit__name_ar")
               .annotate(open=Count("pk"), late=Count("pk", filter=Q(due_date__lt=today))).order_by("-open", "-late")[:8])
    owners = (open_cases.exclude(owning_unit__isnull=True).values("owning_unit_id", "owning_unit__name_ar")
              .annotate(open=Count("pk"), late=Count("pk", filter=Q(due_date__lt=today))).order_by("-open", "-late")[:8])

    months = []
    for start in _month_starts(date_to, 12):
        end = (start + datetime.timedelta(days=32)).replace(day=1)
        rows = visible.filter(registered_at__date__gte=start, registered_at__date__lt=end)
        months.append({"month": start.isoformat()[:7], "IN": rows.filter(direction="IN").count(),
                       "OUT": rows.filter(direction="OUT").count()})

    stages = dict(open_cases.values_list("tracking").annotate(n=Count("pk")).values_list("tracking", "n"))
    return {
        "period": {"from": date_from, "to": date_to},
        "totals": {
            "incoming": period.filter(direction="IN").count(),
            "outgoing": period.filter(direction="OUT").count(),
            "open": open_cases.count(),
            "overdue": overdue.count(),
            "urgent_open": open_cases.filter(urgent=True).count(),
            "closed": len(closed),
            "avg_days": round(sum(durations) / len(durations), 1) if durations else None,
            "on_time_rate": round(100 * on_time_count / on_time.count()) if on_time.count() else None,
        },
        "stages": {key: stages.get(key, 0) for key in OPEN},
        "months": months,
        "parties": [{"id": row["party_id"], "name": row["party__name_ar"], "open": row["open"], "late": row["late"]} for row in by_party],
        "units": [{"id": row["to_unit_id"], "name": row["to_unit__name_ar"], "open": row["open"], "late": row["late"]} for row in by_unit],
        "owners": [{"id": row["owning_unit_id"], "name": row["owning_unit__name_ar"], "open": row["open"], "late": row["late"]} for row in owners],
    }
