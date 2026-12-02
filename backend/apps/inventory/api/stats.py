"""إحصائيات صفحات المخزن والمشتريات: تُحسب على القائمة نفسها التي يراها المستخدم (الصلاحيات والفلاتر نفسها)،
عدا فلتر الحالة نفسه، حتى تبقى البطاقات كاملة وهو يتنقل بين الحالات."""

from django.db.models import Count
from rest_framework.decorators import action
from rest_framework.response import Response

# لون كل حالة في الواجهة: primary أخضر الأسباط، gold ذهبي، danger أحمر، muted رمادي، success أخضر فاتح.
TONES = {
    "DRAFT": "gold", "SUBMITTED": "gold", "IN_STOCK": "primary", "APPROVED": "primary",
    "POSTED": "primary", "WITH_HOLDER": "gold", "ORDERED": "success", "CLOSED": "success",
    "CANCELLED": "muted", "WITHDRAWN": "muted", "VOID": "muted", "CONSUMED": "muted",
    "REJECTED": "danger", "MISSING": "danger", "WRITTEN_OFF": "danger",
}


def card(key, label, value, tone=None):
    """شريحة في دائرة. بلا tone تأخذ لونها من ترتيبها في الدائرة."""
    return {"key": key, "label": label, "value": value, "tone": tone}


def chart(key, title, slices, total=None):
    """دائرة واحدة: عنوانها وشرائحها؛ total ما يُكتب تحت الرقم (افتراضيًا مجموع الشرائح)."""
    if total is None:
        total = sum(row["value"] for row in slices)
    return {"key": key, "title": title, "slices": slices, "total": total}


def by_choice(queryset, field, choices):
    """بطاقة لكل قيمة من الخيارات، بعددها في القائمة (الصفر يظهر أيضًا)."""
    counts = dict(queryset.order_by().values_list(field).annotate(n=Count("pk")))
    return [card(value, label, counts.get(value, 0), TONES.get(value)) for value, label in choices]


def nonzero(slices, keep=4):
    """الشرائح التي لها عدد؛ وإن لم يكن شيء بعد، أول keep منها بأصفار حتى لا تبقى الدائرة فارغة."""
    found = [row for row in slices if row["value"]]
    return found or slices[:keep]


def by_relation(queryset, field, label_field):
    """عدد لكل قيمة لعلاقة (مثل نوع الفئة)، الأكثر أولًا."""
    rows = queryset.order_by().values(field, label_field).annotate(n=Count("pk")).order_by("-n")
    return [card(f"{field}:{row[field]}", row[label_field] or "—", row["n"]) for row in rows if row[field] is not None]


class StatsMixin:
    """يضيف /stats/ إلى قائمة: build_stats(queryset) يبني البطاقات من القائمة بعد إسقاط stats_ignore من الفلاتر."""

    stats_ignore = ("state",)

    def stats_queryset(self):
        params = self.request._request.GET.copy()
        for name in self.stats_ignore:
            params.pop(name, None)
        self.request._request.GET = params
        return self.get_queryset()

    def build_stats(self, queryset):  # pragma: no cover - كل قائمة تعرّفها
        raise NotImplementedError

    @action(detail=False, methods=["get"])
    def stats(self, request):
        queryset = self.stats_queryset()
        return Response({"total": queryset.order_by().count(), "charts": self.build_stats(queryset)})
