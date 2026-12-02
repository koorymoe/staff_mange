"""يذكّر أصحاب الحجوزات المؤكدة بمواعيدهم خلال الـ 24 ساعة القادمة (مرة واحدة لكل موعد). يُشغَّل كل ساعة مع المهام المجدولة."""

import datetime

from django.core.management.base import BaseCommand
from django.utils import timezone

from apps.halls import notify
from apps.halls.models import HallBooking, HallBookingSlot


class Command(BaseCommand):
    help = "تذكير أصحاب حجوزات القاعات المؤكدة بمواعيد الـ 24 ساعة القادمة."

    def handle(self, *args, **options):
        now = timezone.now()
        slots = HallBookingSlot.objects.filter(holds=True, booking__status=HallBooking.Status.APPROVED, starts_at__gt=now,
                                               starts_at__lte=now + datetime.timedelta(hours=24)).select_related("hall", "booking__requester")
        count = 0
        for slot in slots:
            # المرسل صاحب الحجز نفسه (مثل تذكيرات الإجازات)؛ المفتاح لكل موعد فلا يتكرر في الساعات التالية.
            notify.reminder(slot, slot.booking.requester.user)
            count += 1
        self.stdout.write(f"مواعيد خلال 24 ساعة: {count}")
