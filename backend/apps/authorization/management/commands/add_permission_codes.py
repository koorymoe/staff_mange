from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.authorization import services
from apps.authorization.codes import BUSINESS_CODES
from apps.authorization.models import Permission

CATALOGUE = {entry.code: entry for entry in BUSINESS_CODES}


class Command(BaseCommand):
    help = ("ينشئ رموز صلاحيات بعينها من الكتالوج المعتمد (codes.py) فقط، لا الكتالوج كله كما يفعل sync_catalog. "
            "ينشئ الرمز ولا يمنحه لأحد.")

    def add_arguments(self, parser):
        parser.add_argument("codes", nargs="+", help="رموز من الكتالوج، مثل organisation.view_unitmembership")
        parser.add_argument("--dry-run", action="store_true", help="اعرض ما سيُنشأ دون كتابة.")
        parser.add_argument("--actor", help="اسم مستخدم المدير العام المسجَّل في سجل التدقيق.")

    def handle(self, *args, codes, dry_run, actor, **options):
        unknown = [code for code in codes if code not in CATALOGUE]
        if unknown:
            raise CommandError(f"ليست في الكتالوج المعتمد: {', '.join(unknown)}")
        existing = set(Permission.objects.filter(code__in=codes).values_list("code", flat=True))
        missing = [code for code in dict.fromkeys(codes) if code not in existing]
        for code in codes:
            self.stdout.write(f"{'موجود' if code in existing else 'جديد'}: {code} — {CATALOGUE[code].name_ar}")
        if dry_run or not missing:
            self.stdout.write(self.style.WARNING("لم يُكتب شيء." if dry_run else "كل الرموز موجودة؛ لا شيء يتغير."))
            return
        superusers = get_user_model().objects.filter(is_superuser=True, is_active=True)
        user = superusers.filter(username=actor).first() if actor else (superusers.first() if superusers.count() == 1 else None)
        if user is None:
            raise CommandError("حدّد --actor (مدير عام فعّال).")
        with transaction.atomic():
            for code in missing:
                entry = CATALOGUE[code]
                services.create_permission(actor=user, code=entry.code, name_en=entry.name_en, name_ar=entry.name_ar,
                                           description=entry.description)
        self.stdout.write(self.style.SUCCESS(f"أُنشئ {len(missing)} رمز. لم يُمنح لأحد."))
