"""يحذف التحويلات التي بلا اسم جهة (أرقام غير مخصصة). الافتراضي «عرض فقط»؛ التنفيذ يحتاج --confirm و--actor.

المسمّاة لا تُمسّ. ما يمنع حذفه ارتباط في مكان آخر يُترك ويُذكر. الإضافة لاحقاً من «جداول الحسابات ← التحويلات».
"""

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandError
from django.db import transaction
from django.db.models import ProtectedError, RestrictedError

from apps.accounts.models import Extension
from apps.audit.models import AuditLog
from apps.audit.services import record_event


class Command(BaseCommand):
    help = "يحذف التحويلات غير المسمّاة. افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true")
        parser.add_argument("--actor")

    def handle(self, *args, confirm, actor, **options):
        rows = list(Extension.objects.filter(name="").order_by("extension_number"))
        self.stdout.write(f"تحويلات بلا اسم: {len(rows)} — {', '.join(row.extension_number for row in rows) or '—'}")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُحذف شيء. أعد الأمر مع --confirm --actor <مديرك>."))
            return
        manager = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if manager is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        removed, kept = 0, []
        for row in rows:
            try:
                with transaction.atomic():
                    number = row.extension_number
                    row.delete()
                    record_event(AuditLog.Action.DELETE, actor=manager, target=manager,
                                 changes={"event": "extension_removed", "extension_number": number})
                removed += 1
            except (ProtectedError, RestrictedError):
                kept.append(row.extension_number)
        self.stdout.write(self.style.SUCCESS(f"حُذف {removed}." + (f" تُرك لارتباطه: {', '.join(kept)}" if kept else "")))
