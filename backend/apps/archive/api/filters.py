import datetime

from django.db.models import Count, F, Q
from rest_framework.exceptions import ValidationError

from ..models import ArchiveLetter, Direction

ORDERINGS = {
    "registered_at": (F("registered_at").asc(nulls_last=True),),
    "-registered_at": (F("registered_at").desc(nulls_last=True),),
    "letter_date": (F("letter_date").asc(nulls_last=True),),
    "-letter_date": (F("letter_date").desc(nulls_last=True),),
    "registry_number": (F("registry_number").asc(nulls_last=True),),
    "-registry_number": (F("registry_number").desc(nulls_last=True),),
    "created_at": (F("created_at").asc(),),
    "-created_at": (F("created_at").desc(),),
}
DEFAULT_ORDERING = "-registered_at"
RELATIONS = ("party", "letter_type", "category", "owning_unit")
MAX_SEARCH = 100


def _choice(params, name, allowed, errors):
    value = params.get(name)
    if value in (None, ""):
        return None
    if value not in allowed:
        errors[name] = f"قيمة غير مدعومة. المسموح: {', '.join(allowed)}."
    return value


def _identifier(params, name, errors):
    value = params.get(name)
    if value in (None, ""):
        return None
    if not value.isdigit() or int(value) < 1:
        errors[name] = "معرّف غير صالح."
        return None
    return int(value)


def _date(params, name, errors):
    value = params.get(name)
    if value in (None, ""):
        return None
    try:
        return datetime.date.fromisoformat(value)
    except ValueError:
        errors[name] = "تاريخ غير صالح؛ الصيغة YYYY-MM-DD."
        return None


# --- تطبيق الفلاتر على الكتب الظاهرة فقط ---

def filter_letters(visible, params):
    errors = {}
    direction = _choice(params, "direction", Direction.values, errors)
    state = _choice(params, "state", ArchiveLetter.State.values, errors)
    tracking = _choice(params, "tracking", ["NEW", "REFERRED", "IN_PROGRESS", "ANSWERED", "CLOSED", "OPEN"], errors)
    ordering = _choice(params, "ordering", list(ORDERINGS), errors) or DEFAULT_ORDERING
    related = {name: _identifier(params, name, errors) for name in RELATIONS}
    date_from, date_to = _date(params, "date_from", errors), _date(params, "date_to", errors)
    search = (params.get("search") or "").strip()
    if len(search) > MAX_SEARCH:
        errors["search"] = f"نص البحث حتى {MAX_SEARCH} حرف."
    if date_from and date_to and date_from > date_to:
        errors["date_to"] = "نهاية المدة قبل بدايتها."
    if errors:
        raise ValidationError(errors)

    queryset = visible
    if direction:
        queryset = queryset.filter(direction=direction)
    if state:
        queryset = queryset.filter(state=state)
    if params.get("overdue") in ("1", "true"):
        from django.utils import timezone

        queryset = queryset.filter(due_date__lt=timezone.localdate(),
                                   tracking__in=["NEW", "REFERRED", "IN_PROGRESS", "ANSWERED"])
    if params.get("urgent") in ("1", "true"):
        queryset = queryset.filter(urgent=True)
    if tracking == "OPEN":
        queryset = queryset.filter(tracking__in=["NEW", "REFERRED", "IN_PROGRESS", "ANSWERED"])
    elif tracking:
        queryset = queryset.filter(tracking=tracking)
    for name, value in related.items():
        if value is not None:
            queryset = queryset.filter(**{f"{name}_id": value})
    if date_from:
        queryset = queryset.filter(letter_date__gte=date_from)
    if date_to:
        queryset = queryset.filter(letter_date__lte=date_to)
    if search:
        # الرقم ورقم الجهة كما كُتبا، أو كل كلمات العبارة في نص البحث الموحَّد (البيانات والجهة ومحتوى المرفقات).
        from ..services.search import matches_q

        queryset = queryset.filter(Q(registry_number__icontains=search) | Q(external_reference__icontains=search)
                                   | matches_q(search))
    return (
        queryset.select_related("party", "owning_unit__structure_version", "confidentiality")
        .annotate(files_count=Count("files", filter=Q(files__is_current=True)))
        .order_by(*ORDERINGS[ordering], "-pk")
    )
