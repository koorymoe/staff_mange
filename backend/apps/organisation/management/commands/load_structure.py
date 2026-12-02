from collections import Counter

from django.core.exceptions import ValidationError
from django.core.management.base import BaseCommand, CommandError
from django.core.validators import validate_slug
from django.db import transaction
from django.utils import timezone

from apps.accounts.models import User
from apps.institution.normalize import normalize
from apps.organisation.models import (
    Organisation,
    OrganisationStructureVersion,
    OrganisationUnit,
    OrganisationUnitType,
    Position,
    PositionKind,
)
from apps.organisation.services import create_position, create_unit, record_lookup_save, save_structure_version
from apps.organisation.structure_data import asbat

DATASETS = {"asbat": asbat}
ORGANISATION_CODE = {"asbat": "ASBAT"}


def walk(node, parent=None, depth=0, order=1):
    yield node, parent, depth, order
    for index, child in enumerate(node["children"], start=1):
        yield from walk(child, node, depth + 1, index)


def plan(data):
    """يبني الخطة ويتحقق منها دون أي كتابة: يعيد الصفوف والأخطاء والمسائل المعلّقة."""
    rows, errors = [], []
    types = {row.code: row for row in OrganisationUnitType.objects.all()}
    organisation = Organisation.objects.filter(code=ORGANISATION_CODE[data.__name__.rsplit(".", 1)[-1]]).first()
    if organisation is None:
        errors.append("المؤسسة غير موجودة.")
    version = (
        OrganisationStructureVersion.objects.filter(organisation=organisation, name_ar=data.VERSION["name_ar"]).first()
        if organisation else None
    )
    existing = (
        {unit.code: unit for unit in OrganisationUnit.objects.filter(structure_version=version)} if version else {}
    )
    draft_version = OrganisationStructureVersion(organisation=organisation, **data.VERSION)

    nodes = list(walk(data.TREE))
    codes = Counter(node["code"] for node, *_ in nodes)
    errors += [f"رمز مكرر: {code}" for code, count in codes.items() if count > 1]
    siblings = Counter((parent and parent["code"], normalize(node["name_ar"])) for node, parent, *_ in nodes)
    errors += [f"اسم مكرر تحت الأب نفسه: {name}" for (_, name), count in siblings.items() if count > 1]
    roots = [node for node, parent, *_ in nodes if parent is None]
    if len(roots) != 1:
        errors.append("يجب أن يكون للنسخة جذر واحد.")

    instances = {}
    for node, parent, depth, order in nodes:
        type_code = node["type"]
        unit_type = types.get(type_code) or OrganisationUnitType(code=type_code, name_en=data.NEW_TYPES.get(type_code, {}).get("name_en", type_code))
        instance = OrganisationUnit(
            structure_version=draft_version, parent=parent and instances[parent["code"]], unit_type=unit_type,
            code=node["code"], name_ar=node["name_ar"], name_en=node["name_en"],
        )
        instances[node["code"]] = instance
        try:
            validate_slug(node["code"])
            # الحقول الأجنبية تشير إلى كائنات لم تُحفظ بعد، فتُستثنى من فحص الحقول؛ clean() تعمل كاملة.
            instance.full_clean(exclude=["structure_version", "parent", "unit_type", "predecessor"], validate_unique=False)
        except ValidationError as error:
            errors.append(f"{node['code']}: {'; '.join(error.messages)}")
        rows.append({
            "node": node, "parent": parent, "depth": depth, "order": order,
            "type_label": (types[type_code].name_ar if type_code in types else f"جديد مقترح: {data.NEW_TYPES[type_code]['name_ar']}"),
            "type_exists": type_code in types,
            "state": "موجودة" if node["code"] in existing else "جديدة",
        })

    # حلقات: المسار من كل عقدة إلى الجذر يجب أن ينتهي دون تكرار.
    parents = {node["code"]: parent and parent["code"] for node, parent, *_ in nodes}
    for code in parents:
        seen, current = set(), code
        while current is not None:
            if current in seen:
                errors.append(f"حلقة عند {code}")
                break
            seen.add(current)
            current = parents[current]
    return {"organisation": organisation, "version": version, "rows": rows, "errors": errors, "types": types}


def positions(data, rows):
    kinds = set(PositionKind.objects.values_list("code", flat=True))
    out = []
    for row in rows:
        code, type_code = row["node"]["code"], row["node"]["type"]
        if code in data.CHART_POSITIONS:
            kind, basis = data.CHART_POSITIONS[code], "مذكور في المخطط"
        elif code in data.NEEDS_CONFIRMATION:
            kind, basis = data.NEEDS_CONFIRMATION[code], "يحتاج تأكيد وجوده في التشكيل المعتمد"
        elif code in data.OFFICE_CODES:
            kind, basis = "OFFICE_MANAGER", "بالقاعدة — يحتاج تأكيد"
        elif type_code in data.RULE_POSITIONS:
            kind, basis = data.RULE_POSITIONS[type_code], "بالقاعدة — يحتاج تأكيد"
        else:
            continue
        out.append((row["node"]["name_ar"], data.POSITION_KINDS[kind], "موجود" if kind in kinds else "جديد مقترح", basis))
    return out


class Command(BaseCommand):
    help = "يعرض خطة إدخال هيكل تنظيمي من ملف بيانات معتمد. حالياً بوضع --dry-run فقط؛ لا يكتب أي بيانات."

    def add_arguments(self, parser):
        parser.add_argument("dataset", choices=sorted(DATASETS))
        parser.add_argument("--dry-run", action="store_true", help="اعرض الخطة وتحقق منها دون كتابة.")
        parser.add_argument("--apply", action="store_true", help="أدخل ما ينقص فقط، دون تعديل أو حذف الموجود.")
        parser.add_argument("--actor", help="اسم مستخدم المدير العام المسجَّل في سجل التدقيق.")

    def handle(self, *args, dataset, dry_run, apply, actor, **options):
        if dry_run == apply:
            raise CommandError("اختر --dry-run للعرض أو --apply للإدخال.")
        data = DATASETS[dataset]
        if apply:
            return self.apply(data, actor)
        result = plan(data)
        rows = result["rows"]
        out = self.stdout.write

        out("=== تقرير تجريبي (dry-run) — لم يُكتب أي شيء ===")
        out(f"المؤسسة: {result['organisation'] or '—'}")
        version = result["version"]
        out(f"النسخة الهدف: {data.VERSION['name_ar']} — " + (f"موجودة (#{version.pk})" if version else "غير موجودة، ستُنشأ مسودة غير فعّالة"))
        out("الأسماء الإنجليزية كلها مقترحة وليست رسمية. الترتيب = ترتيب الإدخال حسب الورقة.\n")

        out("--- الوحدات ---")
        out("الترتيب | الاسم العربي | الاسم الإنجليزي (مقترح) | النوع | الأب | الرمز | الحالة | مسائل")
        for row in rows:
            node, parent = row["node"], row["parent"]
            number = ".".join(str(r["order"]) for r in _chain(rows, row))
            out(" | ".join([
                ("  " * row["depth"]) + (number or "0"), node["name_ar"], node["name_en"], row["type_label"],
                parent["name_ar"] if parent else "— (جذر)", node["code"], row["state"], ", ".join(node["issues"]) or "",
            ]))

        out("\n--- الأعداد ---")
        for label, count in Counter(row["type_label"] for row in rows).items():
            out(f"{label}: {count}")
        out(f"المجموع: {len(rows)} — جديدة: {sum(r['state'] == 'جديدة' for r in rows)} — موجودة: {sum(r['state'] == 'موجودة' for r in rows)}")

        out("\n--- أنواع وحدات غير موجودة في النظام (لن تُنشأ دون موافقة) ---")
        for code in sorted({row["node"]["type"] for row in rows if not row["type_exists"]}):
            out(f"{code}: {data.NEW_TYPES[code]['name_ar']} / {data.NEW_TYPES[code]['name_en']}")

        out("\n--- المناصب المقترحة (لا أشخاص ولا تكليفات) ---")
        for name, kind, state, basis in positions(data, rows):
            out(f"{name} ← {kind} [{state}] — {basis}")

        issues = Counter(code for row in rows for code in row["node"]["issues"])
        out("\n--- مسائل تحتاج قرارك ---")
        for code, count in issues.items():
            out(f"[{code}] ({count}) {data.ISSUES[code]}")

        out("\n--- التحقق ---")
        if result["errors"]:
            for error in result["errors"]:
                out(self.style.ERROR(f"✗ {error}"))
        else:
            out(self.style.SUCCESS("✓ جذر واحد، لا حلقات، لا رموز مكررة، لا أسماء مكررة تحت الأب نفسه، والتحقق الرسمي للنموذج سليم."))

    def apply(self, data, username):
        result = plan(data)
        if result["errors"]:
            raise CommandError("الخطة فيها أخطاء؛ شغّل --dry-run.")
        superusers = User.objects.filter(is_superuser=True, is_active=True)
        actor = superusers.filter(username=username).first() if username else (superusers.first() if superusers.count() == 1 else None)
        if actor is None:
            raise CommandError("حدّد --actor (مدير عام فعّال).")
        made = Counter()
        with transaction.atomic():
            types = result["types"]
            for code, names in data.NEW_TYPES.items():
                if code not in types and any(row["node"]["type"] == code for row in result["rows"]):
                    unit_type = OrganisationUnitType(code=code, **names)
                    unit_type.full_clean()
                    unit_type.save()
                    record_lookup_save(instance=unit_type, is_create=True, actor=actor)
                    types[code] = unit_type
                    made["نوع وحدة"] += 1
            version = result["version"]
            if version is None:
                version = save_structure_version(
                    version=OrganisationStructureVersion(
                        organisation=result["organisation"], effective_from=timezone.now().date(), **data.VERSION
                    ),
                    actor=actor,
                )
                made["نسخة"] += 1
            units = {unit.code: unit for unit in OrganisationUnit.objects.filter(structure_version=version)}
            for node, parent, *_ in walk(data.TREE):
                if node["code"] in units:
                    continue
                units[node["code"]] = create_unit(
                    structure_version=version, unit_type=types[node["type"]], name_en=node["name_en"],
                    name_ar=node["name_ar"], code=node["code"], parent=parent and units[parent["code"]], actor=actor,
                )
                made["وحدة"] += 1
            kinds = {kind.code: kind for kind in PositionKind.objects.all()}
            seated = {}
            for rank, (unit_code, kind_code) in enumerate(data.CHART_POSITIONS.items(), start=1):
                if kind_code not in kinds:
                    kind = PositionKind(code=kind_code, name_ar=data.POSITION_KINDS[kind_code],
                                        name_en=data.POSITION_KIND_EN[kind_code], is_leadership=True)
                    kind.full_clean()
                    kind.save()
                    record_lookup_save(instance=kind, is_create=True, actor=actor)
                    kinds[kind_code] = kind
                    made["نوع منصب"] += 1
                code = f"{unit_code}-POS"
                position = Position.objects.filter(code=code).first()
                if position is None:
                    kind = kinds[kind_code]
                    position = create_position(
                        code=code, name_ar=kind.name_ar, name_en=kind.name_en, kind=kind, unit=units[unit_code],
                        parent=seated.get(data.POSITION_PARENT.get(unit_code)), authority_rank=rank,
                        is_leadership=True, actor=actor,
                    )
                    made["منصب"] += 1
                seated[unit_code] = position
        self.stdout.write(self.style.SUCCESS(
            f"تم. النسخة #{version.pk} (مسودة غير فعّالة). أُنشئ: {dict(made) or 'لا شيء — كل شيء موجود'}"
        ))


def _chain(rows, row):
    by_code = {r["node"]["code"]: r for r in rows}
    chain = []
    while row["parent"] is not None:
        chain.append(row)
        row = by_code[row["parent"]["code"]]
    return chain[::-1]
