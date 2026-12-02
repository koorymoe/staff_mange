"""الرقم الداخلي لكتب الشكر والتقدير: ش/YYYY/NNNN.

- يُمنح مرة واحدة، عند انتقال الكتاب فعلاً إلى «معتمد»، داخل معاملة الاعتماد نفسها.
- السنة سنة الاعتماد بتوقيت بغداد، لا سنة تاريخ الكتاب. التسلسل موحّد للجامعة ويبدأ من 1 كل سنة.
- لا يُعاد استخدام رقم أبداً: الكتاب الملغى يحتفظ برقمه، والبديل يأخذ رقماً جديداً عند اعتماده.
- التزامن: سطر عدّاد لكل سنة يُقفل بـ SELECT ... FOR UPDATE، فيأخذ الاعتمادان المتزامنان رقمين متتاليين.
  قيود القاعدة الفريدة حاجز ثانٍ إن تجاوز أحدٌ هذه الدالة.
"""

from zoneinfo import ZoneInfo

from django.db import transaction
from django.utils import timezone

from .models import CommendationSerialCounter

BAGHDAD = ZoneInfo("Asia/Baghdad")
PREFIX = "ش"


def format_serial(year, seq):
    return f"{PREFIX}/{year}/{seq:04d}"


def year_of(moment):
    return timezone.localtime(moment, BAGHDAD).year


def take(year):
    """يحجز التسلسل التالي للسنة. يجب أن يُستدعى داخل معاملة؛ القفل يبقى حتى نهايتها."""
    if not transaction.get_connection().in_atomic_block:
        raise RuntimeError("حجز الرقم الداخلي يكون داخل معاملة الاعتماد فقط.")
    # إنشاء سطر السنة إن لم يوجد، دون سباق: الإدراج المتزامن يُتجاهل بدل أن يفشل.
    CommendationSerialCounter.objects.bulk_create([CommendationSerialCounter(year=year, last=0)], ignore_conflicts=True)
    counter = CommendationSerialCounter.objects.select_for_update().get(year=year)
    counter.last += 1
    counter.save(update_fields=["last"])
    return counter.last


def assign(item, now=None):
    """يمنح الكتاب رقمه (إن لم يكن له رقم) ويعيد التغييرات للتدقيق. لا يحفظ الكتاب: يحفظه المستدعي."""
    if item.serial_seq is not None:
        return {}
    now = now or timezone.now()
    year = year_of(now)
    seq = take(year)
    item.serial_year, item.serial_seq, item.serial_number, item.serial_at = year, seq, format_serial(year, seq), now
    return {"serial_number": {"old": "", "new": item.serial_number}}


SERIAL_FIELDS = ["serial_year", "serial_seq", "serial_number", "serial_at"]
