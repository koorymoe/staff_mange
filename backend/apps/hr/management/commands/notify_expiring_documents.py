"""ينبّه أصحاب الوثائق التي انتهت أو تنتهي خلال 60 يوماً (غير المؤرشفة). الافتراضي عرض فقط؛ --confirm للإرسال.
آمن للتكرار: لكل وثيقة وتاريخ نفاذ وحالة إشعار واحد فقط، فيصلح لتشغيل يومي مجدول."""

import datetime

from django.core.management.base import BaseCommand
from django.db import transaction
from django.utils import timezone

from apps.hr import notify
from apps.hr.models import PersonalDocument


class Command(BaseCommand):
    help = "تنبيه أصحاب الوثائق المنتهية أو القريبة من النفاذ (60 يوماً). افتراضياً عرض فقط."

    def add_arguments(self, parser):
        parser.add_argument("--confirm", action="store_true", help="أرسل الإشعارات فعلاً")
        parser.add_argument("--days", type=int, default=60)
        parser.add_argument("--actor", help="اسم المدير العام الذي تصدر باسمه الإشعارات (مطلوب مع --confirm)")

    def handle(self, *args, confirm, days, actor, **options):
        today = timezone.localdate()
        rows = (PersonalDocument.objects.filter(expiry_date__isnull=False, expiry_date__lte=today + datetime.timedelta(days=days),
                                               user__is_active=True).exclude(verification_status=PersonalDocument.Verification.REJECTED)
                .select_related("user"))
        plan = [(row, "expired" if row.expiry_date < today else "soon") for row in rows]
        for row, state in plan:
            self.stdout.write(f"{'منتهية' if state == 'expired' else 'قريبة'}: {row.user.get_username()} — {row} — {row.expiry_date}")
        self.stdout.write(f"المجموع: {len(plan)}.")
        if not confirm:
            self.stdout.write(self.style.WARNING("عرض فقط — لم يُرسل شيء. أعد الأمر مع --confirm."))
            return
        from django.contrib.auth import get_user_model
        from django.core.management.base import CommandError

        sender = get_user_model().objects.filter(username=actor, is_active=True, is_superuser=True).first() if actor else None
        if sender is None:
            raise CommandError("حدّد --actor باسم مدير عام فعّال.")
        with transaction.atomic():
            for row, state in plan:
                notify.document_expiring(row, state, sender)
        self.stdout.write(self.style.SUCCESS("أُرسلت الإشعارات (المرسل سابقاً لا يتكرر)."))
