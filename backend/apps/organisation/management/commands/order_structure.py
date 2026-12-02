from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.accounts.models import User
from apps.institution.normalize import normalize, similar
from apps.organisation.models import OrganisationStructureVersion, OrganisationUnit
from apps.organisation.services import reorder_unit
from apps.organisation.structure_data import asbat

DATASETS = {"asbat": asbat}


def _walk(node):
    yield node
    for child in node["children"]:
        yield from _walk(child)


def _match(name, nodes):
    """أقرب عنصر في ملف المخطط لاسم الوحدة: تطابق بعد التطبيع، ثم تشابه."""
    key = normalize(name or "")
    exact = [node for node in nodes if normalize(node["name_ar"]) == key]
    if exact:
        return exact[0]
    close = [node for node in nodes if similar(node["name_ar"], name or "")]
    return close[0] if len(close) == 1 else None


def plan(data, version):
    """لكل وحدة لها فروع: ترتيب أبنائها حسب ترتيبهم في المخطط الورقي. غير المطابَق يبقى بعدهم بترتيبه الحالي."""
    units = list(OrganisationUnit.objects.filter(structure_version=version).order_by("sort_order", "pk"))
    nodes = list(_walk(data.TREE))
    children = {}
    for unit in units:
        children.setdefault(unit.parent_id, []).append(unit)
    changes, unmatched = [], []
    for parent_id, siblings in children.items():
        parent = next((unit for unit in units if unit.pk == parent_id), None)
        reference = _match(parent.name_ar, nodes) if parent else data.TREE
        if reference is None or len(siblings) < 2:
            continue
        order = {}
        for unit in siblings:
            node = _match(unit.name_ar, reference["children"])
            if node is None:
                unmatched.append(unit)
            else:
                order[unit.pk] = reference["children"].index(node)
        target = sorted(siblings, key=lambda unit: (unit.pk not in order, order.get(unit.pk, 0), siblings.index(unit)))
        if target != siblings:
            changes.append((parent, siblings, target))
    return changes, unmatched


class Command(BaseCommand):
    help = "يرتّب الوحدات بين إخوتها كما في المخطط الورقي، بمطابقة الأسماء. لا يضيف ولا يحذف ولا ينقل بين الآباء."

    def add_arguments(self, parser):
        parser.add_argument("dataset", choices=sorted(DATASETS))
        parser.add_argument("--structure-version", type=int, help="رقم النسخة؛ الافتراضي النسخة الفعّالة.")
        parser.add_argument("--dry-run", action="store_true")
        parser.add_argument("--apply", action="store_true")
        parser.add_argument("--actor", help="اسم مستخدم المدير العام المسجَّل في سجل التدقيق.")

    def handle(self, *args, dataset, structure_version, dry_run, apply, actor, **options):
        if dry_run == apply:
            raise CommandError("اختر --dry-run للعرض أو --apply للتطبيق.")
        data = DATASETS[dataset]
        versions = OrganisationStructureVersion.objects.all()
        target = versions.filter(pk=structure_version).first() if structure_version else versions.filter(is_active=True).first()
        if target is None:
            raise CommandError("لا توجد نسخة بهذا الرقم أو لا توجد نسخة فعّالة؛ استعمل --structure-version.")
        changes, unmatched = plan(data, target)
        out = self.stdout.write
        out(f"النسخة: #{target.pk} {target.name}")
        for parent, before, after in changes:
            out(f"\n— تحت «{parent.name_ar if parent else 'الجذر'}»:")
            for position, unit in enumerate(after, start=1):
                moved = "" if before.index(unit) == position - 1 else f"  (كان {before.index(unit) + 1})"
                out(f"   {position}. {unit.name_ar}{moved}")
        if unmatched:
            out("\nلم تُطابَق مع المخطط (تبقى في آخر إخوتها بترتيبها الحالي):")
            for unit in unmatched:
                out(f"   - {unit.name_ar}")
        if not changes:
            out(self.style.SUCCESS("\nالترتيب مطابق للمخطط؛ لا شيء يتغير."))
            return
        if dry_run:
            out(self.style.WARNING("\ndry-run: لم يُكتب شيء."))
            return
        superusers = User.objects.filter(is_superuser=True, is_active=True)
        user = superusers.filter(username=actor).first() if actor else (superusers.first() if superusers.count() == 1 else None)
        if user is None:
            raise CommandError("حدّد --actor (مدير عام فعّال).")
        with transaction.atomic():
            for _, __, after in changes:
                for position, unit in enumerate(after):
                    reorder_unit(unit=unit, index=position, actor=user)
        out(self.style.SUCCESS(f"\nتم ترتيب {len(changes)} مجموعة إخوة."))
