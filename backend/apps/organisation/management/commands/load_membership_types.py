from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction

from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.organisation.models import MembershipType

# --- أنواع الانتماء إلى الوحدات بعد «أساسي». افتراضياً عرض فقط؛ لا يغيّر نوعاً موجوداً بنفس الرمز ---
# (الرمز، الإنكليزي، العربي، أساسي، يسمح بالتكرار). لا يمنح الانتماء أي صلاحية.

TYPES = (
    ("additional", "Additional", "إضافي", False, True),      # يعمل في وحدة ثانية بجانب وحدته الأساسية
    ("secondment", "Secondment", "تنسيب", False, False),     # منسَّب إلى وحدة أخرى مدة محددة
    ("temporary", "Temporary", "مؤقت", False, True),          # انتماء لمدة قصيرة (لجنة، مشروع)
)


class Command(BaseCommand):
    help = "يُدخل أنواع الانتماء الإضافية. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true")
        parser.add_argument("--actor")

    def handle(self, *args, confirm, actor, **options):
        existing = set(MembershipType.objects.values_list("code", flat=True))
        add = [row for row in TYPES if row[0] not in existing]
        for code, _, name_ar, primary, multiple in add:
            self.stdout.write(f"{code}: {name_ar} — {'أساسي' if primary else 'غير أساسي'}، {'يسمح بالتكرار' if multiple else 'واحد فقط'}")
        self.stdout.write(f"المجموع: {len(add)} جديد.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُكتب شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for code, name_en, name_ar, primary, multiple in add:
                row = MembershipType(code=code, name_en=name_en, name_ar=name_ar, is_primary=primary, allows_multiple=multiple)
                row.full_clean()
                row.save()
                record_event(AuditLog.Action.CREATE, actor=manager, target=row, changes={"event": "membership_type", "source": "load_membership_types"})
        self.stdout.write(self.style.SUCCESS(f"تمت إضافة {len(add)} نوع."))
