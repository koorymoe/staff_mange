"""تحميل الجامعات العراقية (الحكومية والأهلية) وكلياتها وفروعها إلى سجل المؤسسات، كلٌّ بمحافظته.

المصدر: apps/institution/data/iraq_universities.csv — قائمة تحتاج مراجعة الإدارة قبل التحميل.
الأعمدة: name_ar, name_en, kind (government | private | college), governorate (رمز المحافظة؛ فارغ للكلية = محافظة جامعتها),
established_year, parent (الاسم العربي للجامعة الأم: للكليات والفروع).
الافتراضي «عرض فقط». التنفيذ يحتاج --confirm و --actor (مدير عام فعّال).
آمن للتكرار: المؤسسة تُعرف باسمها مع جامعتها الأم («كلية الطب» في جامعتين مؤسستان)؛ الموجود لا يُعدّل ولا يُحذف شيء.
"""

import csv
from pathlib import Path

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.geo.models import AdministrativeDivision, Country
from apps.institution import services
from apps.institution.models import Institution, InstitutionType

DATA = Path(__file__).resolve().parents[2] / "data" / "iraq_universities.csv"
TYPES = {
    "government": ("government_university", "جامعة حكومية", "Public university"),
    "private": ("private_university", "جامعة / كلية أهلية", "Private university or college"),
    "college": ("college", "كلية أو معهد تابع", "College or institute"),
}


def rows():
    with DATA.open(encoding="utf-8") as handle:
        for line, row in enumerate(csv.DictReader(handle), start=2):
            name = (row.get("name_ar") or "").strip()
            if not name:
                continue
            if row.get("kind") not in TYPES:
                raise CommandError(f"السطر {line}: نوع غير معروف «{row.get('kind')}».")
            year = (row.get("established_year") or "").strip()
            parent = (row.get("parent") or "").strip()
            if row["kind"] == "college" and not parent:
                raise CommandError(f"السطر {line}: الكلية «{name}» بلا جامعة أم.")
            yield line, {"name_ar": name, "name_en": (row.get("name_en") or "").strip() or name, "kind": row["kind"],
                         "governorate": (row.get("governorate") or "").strip(), "established_year": int(year) if year else None,
                         "parent": parent}


class Command(BaseCommand):
    help = "يحمّل الجامعات العراقية وكلياتها وفروعها مع محافظاتها. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="نفّذ الإضافة فعلاً (بدونه: عرض فقط)")
        parser.add_argument("--actor", help="اسم مستخدم المدير العام المسجَّل في التدقيق (مطلوب مع --confirm)")

    def handle(self, *args, confirm, actor, **options):
        iraq = Country.objects.filter(code="IQ").first()
        if iraq is None:
            raise CommandError("لا توجد دولة العراق (IQ) في بيانات الجغرافيا.")
        governorates = {row.code: row for row in AdministrativeDivision.objects.filter(country=iraq, parent__isnull=True)}
        # الموجود: (الاسم، اسم الأم)؛ والأمهات المعروفة: الاسم ← محافظتها
        existing = {(name, parent or "") for name, parent in Institution.objects.filter(country=iraq).values_list("name_ar", "parent__name_ar")}
        known_tops = {name: code for name, code in Institution.objects.filter(country=iraq, parent__isnull=True)
                      .values_list("name_ar", "administrative_division__code")}
        all_rows = list(rows())
        for _line, row in all_rows:
            if not row["parent"]:
                known_tops.setdefault(row["name_ar"], row["governorate"])
        plan, skipped = [], 0
        # الجامعات الأم أولاً ثم الفروع والكليات
        for line, row in sorted(all_rows, key=lambda pair: bool(pair[1]["parent"])):
            if row["parent"] and row["parent"] not in known_tops:
                raise CommandError(f"السطر {line}: الجامعة الأم «{row['parent']}» غير موجودة في القائمة ولا في السجل.")
            if not row["governorate"]:
                row["governorate"] = known_tops.get(row["parent"]) or ""
            if row["governorate"] not in governorates:
                raise CommandError(f"السطر {line}: محافظة غير معروفة «{row['governorate']}».")
            key = (row["name_ar"], row["parent"])
            if key in existing:
                skipped += 1
                continue
            existing.add(key)
            plan.append(row)
        counts = {kind: sum(1 for row in plan if row["kind"] == kind and not (kind != "college" and row["parent"])) for kind in TYPES}
        branches = sum(1 for row in plan if row["kind"] != "college" and row["parent"])
        for row in plan:
            where = governorates[row["governorate"]].name_ar
            self.stdout.write(f"سيُضاف: {row['name_ar']}{' ← ' + row['parent'] if row['parent'] else ''} — {where}")
        self.stdout.write(f"المجموع: {len(plan)} (جامعات حكومية {counts['government']}، أهلية {counts['private']}، "
                          f"فروع {branches}، كليات ومعاهد {counts['college']})؛ موجودة مسبقاً وتُترك: {skipped}.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك> للتنفيذ."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            types = {}
            for kind, (code, name_ar, name_en) in TYPES.items():
                kind_row = InstitutionType.objects.filter(code=code).first()
                if kind_row is None:
                    kind_row = InstitutionType(code=code, name_ar=name_ar, name_en=name_en)
                    kind_row.full_clean()
                    kind_row.save()
                    services.record_lookup_save(instance=kind_row, is_create=True, actor=manager)
                types[kind] = kind_row
            tops = {row.name_ar: row for row in Institution.objects.filter(country=iraq, parent__isnull=True)}
            for row in plan:
                parent = tops.get(row["parent"]) if row["parent"] else None
                made = services.create_institution(actor=manager, institution_type=types[row["kind"]], name_ar=row["name_ar"],
                                                   name_en=row["name_en"], established_year=row["established_year"], country=iraq,
                                                   administrative_division=governorates[row["governorate"]], parent=parent)
                if parent is None:
                    tops[made.name_ar] = made
        self.stdout.write(self.style.SUCCESS(f"أُضيفت {len(plan)} مؤسسة."))
