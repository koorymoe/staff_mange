"""استيراد الحسابات من ملف CSV أو xlsx (نفس ما تفعله صفحة «الاستيراد» للمدير العام). الإلزامي الاسم فقط.
الافتراضي فحص فقط؛ الإنشاء بـ --confirm --actor <مدير عام>. النتائج (بكلمات المرور) في ملف CSV بجانب الأصل.
  python manage.py import_employees /app/media/employees.csv
  python manage.py import_employees /app/media/employees.csv --confirm --actor a
"""

import csv
from pathlib import Path

from django.contrib.auth import get_user_model
from django.core.exceptions import ValidationError
from django.core.management.base import BaseCommand, CommandError

from apps.accounts.services.importing import plan_import, public_rows, read_table, run_import

OUT_HEADERS = [("name", "الاسم"), ("login", "يدخل بـ"), ("password", "كلمة المرور"), ("username", "اسم المستخدم"),
               ("number", "الرقم الوظيفي"), ("email", "البريد"), ("types", "النوع"), ("unit", "الوحدة"),
               ("status_label", "النتيجة"), ("notes", "ملاحظات")]


class Command(BaseCommand):
    help = "يستورد الحسابات من CSV أو xlsx. افتراضياً فحص فقط."

    def add_arguments(self, parser):
        parser.add_argument("file")
        parser.add_argument("--confirm", action="store_true")
        parser.add_argument("--actor")

    def handle(self, *args, file, confirm, actor, **options):
        path = Path(file)
        try:
            plan = plan_import(read_table(path.name, path.read_bytes()))
        except ValidationError as error:
            raise CommandError(" ".join(error.messages)) from error
        if confirm:
            manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
            if manager is None:
                raise CommandError("حدّد --actor باسم مدير عام فعّال.")
            plan = run_import(actor=manager, plan=plan)
        rows = public_rows(plan, with_passwords=confirm)
        for row in rows:
            self.stdout.write(f"سطر {row['line']}: {row['name']} — {row['status_label']}" + (f" ({row['notes']})" if row["notes"] else ""))
        if not confirm:
            self.stdout.write(self.style.WARNING("فحص فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        out = path.with_name(path.stem + "-نتائج.csv")
        with out.open("w", encoding="utf-8-sig", newline="") as handle:
            writer = csv.writer(handle)
            writer.writerow([label for _key, label in OUT_HEADERS])
            for row in rows:
                writer.writerow([row.get(key, "") for key, _label in OUT_HEADERS])
        made = sum(1 for row in rows if row["status"] == "created")
        self.stdout.write(self.style.SUCCESS(f"أُنشئ {made} حساباً. النتائج وكلمات المرور: {out}"))
