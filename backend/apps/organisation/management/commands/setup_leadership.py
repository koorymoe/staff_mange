from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.authorization import services as authorization
from apps.authorization.models import Permission, PositionRole, Role
from apps.organisation import services
from apps.organisation.models import OrganisationStructureVersion, OrganisationUnit, Position, PositionKind

# نوع الوحدة ← نوع منصبها القيادي (بالاسم العربي كما عرّفه مدير النظام). المعاونية تُميَّز باسمها.
KIND_BY_UNIT_TYPE = {
    "عمادة": "عميد الكلية",
    "قسم": "رئيس قسم",
    "شعبة": "رئيس شعبة",
    "مكتب": "مدير مكتب",
    "وحدة": "مسؤول وحدة",
}
ASSISTANT_TYPE = "معاون"
ASSISTANT_KINDS = {"العلمية": "معاون العميد للشؤون العلمية", "الإدارية": "معاون العميد للشؤون الإدارية"}
# الأصغر أعلى سلطة.
RANK = {"عميد الكلية": 1, "معاون العميد للشؤون العلمية": 2, "معاون العميد للشؤون الإدارية": 2,
        "رئيس قسم": 3, "رئيس شعبة": 3, "مدير مكتب": 4, "مسؤول وحدة": 4}

ROLE_CODE = "unit-head-view"
ROLE_NAMES = ("Unit head (view)", "اطلاع المسؤول")
ROLE_CODES = ("hr.view_personal_record", "organisation.view_unitmembership", "organisation.view_positionassignment")
ROLE_SCOPE = "SUBTREE"


def _kind_name(unit):
    type_name = unit.unit_type.name_ar or ""
    if type_name == ASSISTANT_TYPE:
        return next((kind for key, kind in ASSISTANT_KINDS.items() if key in (unit.name_ar or "")), None)
    return KIND_BY_UNIT_TYPE.get(type_name)


def _title(kind, unit, attr):
    """«مسؤول» + «وحدة الرواتب» = «مسؤول وحدة الرواتب»؛ وإلا «النوع — الوحدة». العميد والمعاون بأسمائهم كما هي."""
    kind_name, unit_name = getattr(kind, attr) or kind.name_en, getattr(unit, attr) or unit.name_en
    if RANK.get(kind.name_ar) in (1, 2):
        return kind_name
    head, _, tail = kind_name.partition(" ")
    if tail and unit_name.startswith(tail):
        return f"{head} {unit_name}"
    return f"{kind_name} — {unit_name}"


def plan(version):
    units = list(OrganisationUnit.objects.filter(structure_version=version).select_related("unit_type").order_by("sort_order", "pk"))
    # الآباء قبل الأبناء، حتى يُربط كل منصب بمنصب أقرب وحدة أعلى منه.
    by_id = {unit.pk: unit for unit in units}

    def depth(unit, seen=()):
        return 0 if unit.parent_id not in by_id or unit.pk in seen else 1 + depth(by_id[unit.parent_id], (*seen, unit.pk))

    units.sort(key=lambda unit: (depth(unit), unit.sort_order, unit.pk))
    kinds = {kind.name_ar: kind for kind in PositionKind.objects.filter(is_active=True)}
    have = set(Position.objects.filter(unit__structure_version=version, is_leadership=True).values_list("unit_id", flat=True))
    rows, skipped = [], []
    for unit in units:
        if unit.pk in have:
            continue
        kind = kinds.get(_kind_name(unit) or "")
        if kind is None:
            skipped.append(unit)
            continue
        rows.append((unit, kind))
    return rows, skipped, kinds


class Command(BaseCommand):
    help = ("ينشئ منصباً قيادياً شاغراً لكل وحدة بحسب نوعها، ودور «اطلاع المسؤول» ويربطه بأنواع المناصب القيادية بنطاق "
            "الوحدة وما تحتها. لا يكلّف أحداً، ولا يحذف أو يعدّل شيئاً، ويتخطى ما هو موجود.")

    def add_arguments(self, parser):
        parser.add_argument("--dry-run", action="store_true")
        parser.add_argument("--apply", action="store_true")
        parser.add_argument("--actor", help="اسم مستخدم المدير العام المسجَّل في سجل التدقيق.")

    def handle(self, *args, dry_run, apply, actor, **options):
        if dry_run == apply:
            raise CommandError("اختر --dry-run للعرض أو --apply للتطبيق.")
        version = OrganisationStructureVersion.objects.filter(is_active=True).first()
        if version is None:
            raise CommandError("لا توجد نسخة هيكل فعّالة.")
        rows, skipped, kinds = plan(version)
        out = self.stdout.write
        out(f"النسخة: {version.name} — مناصب جديدة: {len(rows)}")
        for unit, kind in rows:
            out(f"  + {_title(kind, unit, 'name_ar')}  [{kind.name_ar}]")
        for unit in skipped:
            out(self.style.WARNING(f"  تُخطّيت (لا نوع منصب لها): {unit.name_ar} [{unit.unit_type.name_ar}]"))
        missing_codes = [code for code in ROLE_CODES if not Permission.objects.filter(code=code, is_active=True).exists()]
        role_kinds = sorted({kind.name_ar for kind in kinds.values() if kind.name_ar in RANK})
        out(f"الدور «{ROLE_NAMES[1]}» ({ROLE_CODE}) برموز: {', '.join(ROLE_CODES)} — بنطاق الوحدة وما تحتها، لأنواع: {'، '.join(role_kinds)}")
        if missing_codes:
            raise CommandError(f"رموز غير موجودة في القاعدة: {', '.join(missing_codes)}. أضفها أولاً بـ add_permission_codes.")
        if dry_run:
            out(self.style.WARNING("dry-run: لم يُكتب شيء."))
            return
        superusers = get_user_model().objects.filter(is_superuser=True, is_active=True)
        user = superusers.filter(username=actor).first() if actor else (superusers.first() if superusers.count() == 1 else None)
        if user is None:
            raise CommandError("حدّد --actor (مدير عام فعّال).")
        made = {"positions": 0, "links": 0}
        with transaction.atomic():
            seats = {position.unit_id: position for position in Position.objects.filter(unit__structure_version=version, is_leadership=True)}
            parents = {unit.pk: unit.parent_id for unit in OrganisationUnit.objects.filter(structure_version=version)}
            for unit, kind in rows:
                above, ancestor = None, parents.get(unit.pk)
                while ancestor is not None and above is None:
                    above, ancestor = seats.get(ancestor), parents.get(ancestor)
                seats[unit.pk] = services.create_position(
                    code=f"head-{unit.pk}", name_ar=_title(kind, unit, "name_ar"), name_en=_title(kind, unit, "name_en"),
                    kind=kind, unit=unit, parent=above, authority_rank=RANK[kind.name_ar], is_leadership=True, actor=user,
                )
                made["positions"] += 1
            role = Role.objects.filter(code=ROLE_CODE).first()
            if role is None:
                role = authorization.create_role(actor=user, code=ROLE_CODE, name_en=ROLE_NAMES[0], name_ar=ROLE_NAMES[1],
                                                 description="View staff records, unit members and position holders in the head's unit and below.")
            granted = set(role.role_permissions.filter(is_active=True).values_list("permission__code", flat=True))
            for code in ROLE_CODES:
                if code not in granted:
                    authorization.grant_role_permission(actor=user, role=role, permission=Permission.objects.get(code=code))
            for name in role_kinds:
                kind = kinds[name]
                if not PositionRole.objects.filter(position_kind=kind, role=role, is_active=True).exists():
                    authorization.create_position_role(actor=user, role=role, scope_type=ROLE_SCOPE, position_kind=kind)
                    made["links"] += 1
        out(self.style.SUCCESS(f"تم: {made['positions']} منصب، و{made['links']} ربط دور بنوع منصب. لم يُكلَّف أحد."))
